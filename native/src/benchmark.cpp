// APR Engine - D3D11 benchmark. Derlenmedi / test edilmedi.
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d3d11.h>
#include <dxgi.h>
#include <d3dcompiler.h>
#include <wrl/client.h>
#include <algorithm>
#include <array>
#include <cmath>
#include <cstdio>
#include <cstring>
#include <stdexcept>
#include <string>
#include <vector>
#include "apr_engine.h"
#include "governor.h"

using Microsoft::WRL::ComPtr;

static_assert(sizeof(AprBenchConfig) == 48, "AprBenchConfig boyutu beklenenden farklı");
static_assert(sizeof(AprBenchResult) == 520, "AprBenchResult boyutu beklenenden farklı");

namespace {

// HLSL 'Params' cbuffer ile birebir aynı düzen (80 bayt).
struct GpuParams {
    int32_t  cam[2];
    int32_t  camDelta[2];
    uint32_t res[2];
    uint32_t blockSize, blocksX;
    uint32_t blocksY, frameIndex, refreshPeriod, forceAll;
    float    time, threshold;
    uint32_t heavyIter, statSlot;
    float    spriteCenter[2];
    float    spriteRadius, pad1;
};
static_assert(sizeof(GpuParams) == 80, "GpuParams boyutu 80 olmalı");

[[noreturn]] void Fail(const std::string& m) { throw std::runtime_error(m); }

void Check(HRESULT hr, const char* what) {
    if (FAILED(hr)) {
        char b[256];
        snprintf(b, sizeof b, "%s başarısız (HRESULT 0x%08X)", what, static_cast<unsigned>(hr));
        Fail(b);
    }
}

std::wstring ModuleDir() {
    HMODULE h = nullptr;
    GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                       reinterpret_cast<LPCWSTR>(&ModuleDir), &h);
    wchar_t p[MAX_PATH * 2] = {};
    GetModuleFileNameW(h, p, static_cast<DWORD>(sizeof(p) / sizeof(p[0])));
    std::wstring s(p);
    size_t k = s.find_last_of(L"\\/");
    return k == std::wstring::npos ? L"." : s.substr(0, k);
}

std::string ToUtf8(const wchar_t* w) {
    int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, nullptr, 0, nullptr, nullptr);
    if (n <= 1) return std::string();
    std::string s(static_cast<size_t>(n), '\0');
    WideCharToMultiByte(CP_UTF8, 0, w, -1, &s[0], n, nullptr, nullptr);
    s.resize(static_cast<size_t>(n - 1));
    return s;
}

void CopyStr(char* dst, size_t n, const std::string& s) {
    size_t k = std::min(n - 1, s.size());
    memcpy(dst, s.data(), k);
    dst[k] = 0;
}

double Percentile95(std::vector<double> v) {
    if (v.empty()) return 0.0;
    std::sort(v.begin(), v.end());
    size_t idx = static_cast<size_t>(std::ceil(0.95 * static_cast<double>(v.size()))) - 1;
    return v[std::min(idx, v.size() - 1)];
}

double Mean(const std::vector<double>& v) {
    if (v.empty()) return 0.0;
    double s = 0; for (double x : v) s += x;
    return s / static_cast<double>(v.size());
}

ComPtr<ID3DBlob> Compile(const std::wstring& dir, const wchar_t* file, const char* target,
                         const std::string& blockMacro) {
    std::wstring path = dir + L"\\shaders\\" + file;
    D3D_SHADER_MACRO macros[] = { { "BLOCK", blockMacro.c_str() }, { nullptr, nullptr } };
    ComPtr<ID3DBlob> code, errs;
    HRESULT hr = D3DCompileFromFile(path.c_str(), macros, D3D_COMPILE_STANDARD_FILE_INCLUDE, "main",
                                    target, D3DCOMPILE_ENABLE_STRICTNESS | D3DCOMPILE_OPTIMIZATION_LEVEL3,
                                    0, &code, &errs);
    if (FAILED(hr)) {
        std::string m = "Gölgelendirici derlenemedi: " + ToUtf8(file);
        if (errs) m += "\n" + std::string(static_cast<const char*>(errs->GetBufferPointer()), errs->GetBufferSize());
        else m += " (dosya bulunamadı mı? shaders klasörü DLL ile yan yana olmalı)";
        Fail(m);
    }
    return code;
}

void RunImpl(const AprBenchConfig& c, AprBenchResult& r) {
    // ---- Doğrulama ----
    if (c.width < 320 || c.width > 3840 || c.height < 240 || c.height > 2160) Fail("Çözünürlük 320x240 ile 3840x2160 arasında olmalı.");
    if (c.blockSize != 8 && c.blockSize != 16 && c.blockSize != 32) Fail("Blok boyutu 8, 16 veya 32 olmalı.");
    if (c.frames < 30 || c.frames > 4000) Fail("Kare sayısı 30 ile 4000 arasında olmalı.");
    if (c.warmupFrames > 500) Fail("Isınma kare sayısı en çok 500 olabilir.");
    if (c.refreshPeriod < 1 || c.refreshPeriod > 600) Fail("Yenileme periyodu 1 ile 600 arasında olmalı.");
    if (!(c.threshold >= 0.0f && c.threshold <= 1.0f)) Fail("Eşik 0 ile 1 arasında olmalı.");
    if (c.heavyIterations < 1 || c.heavyIterations > 64) Fail("Ağır döngü sayısı 1 ile 64 arasında olmalı.");

    const UINT W = c.width, H = c.height, B = c.blockSize;
    const UINT bx = (W + B - 1) / B, by = (H + B - 1) / B;
    const UINT measured = c.frames, warm = c.warmupFrames, total = warm + measured;

    // ---- Aygıt ----
    ComPtr<ID3D11Device> dev;
    ComPtr<ID3D11DeviceContext> ctx;
    const D3D_FEATURE_LEVEL want = D3D_FEATURE_LEVEL_11_0;
    D3D_FEATURE_LEVEL got{};
    Check(D3D11CreateDevice(nullptr, c.useWarp ? D3D_DRIVER_TYPE_WARP : D3D_DRIVER_TYPE_HARDWARE,
                            nullptr, 0, &want, 1, D3D11_SDK_VERSION, &dev, &got, &ctx),
          "D3D11 aygıtı oluşturma (donanım FL11_0 gerekli, sessiz geri dönüş yok)");
    {
        ComPtr<IDXGIDevice> dxd; ComPtr<IDXGIAdapter> ad;
        if (SUCCEEDED(dev.As(&dxd)) && SUCCEEDED(dxd->GetAdapter(&ad))) {
            DXGI_ADAPTER_DESC d{};
            ad->GetDesc(&d);
            CopyStr(r.adapterName, sizeof r.adapterName, ToUtf8(d.Description));
            r.isSoftware = (c.useWarp || d.VendorId == 0x1414) ? 1u : 0u;
        }
    }

    // ---- Gölgelendiriciler ----
    const std::wstring dir = ModuleDir();
    const std::string bm = std::to_string(B);
    ComPtr<ID3DBlob> bFsVs   = Compile(dir, L"fullscreen_vs.hlsl", "vs_5_0", bm);
    ComPtr<ID3DBlob> bBlkVs  = Compile(dir, L"apr_block_vs.hlsl", "vs_5_0", bm);
    ComPtr<ID3DBlob> bHeavy  = Compile(dir, L"heavy_ps.hlsl", "ps_5_0", bm);
    ComPtr<ID3DBlob> bReuse  = Compile(dir, L"apr_reuse_ps.hlsl", "ps_5_0", bm);
    ComPtr<ID3DBlob> bProxy  = Compile(dir, L"apr_proxy_cs.hlsl", "cs_5_0", bm);
    ComPtr<ID3DBlob> bArgs   = Compile(dir, L"apr_args_cs.hlsl", "cs_5_0", bm);
    ComPtr<ID3DBlob> bErr    = Compile(dir, L"apr_error_cs.hlsl", "cs_5_0", bm);

    ComPtr<ID3D11VertexShader> vsFs, vsBlk;
    ComPtr<ID3D11PixelShader> psHeavy, psReuse;
    ComPtr<ID3D11ComputeShader> csProxy, csArgs, csErr;
    Check(dev->CreateVertexShader(bFsVs->GetBufferPointer(), bFsVs->GetBufferSize(), nullptr, &vsFs), "VS oluşturma");
    Check(dev->CreateVertexShader(bBlkVs->GetBufferPointer(), bBlkVs->GetBufferSize(), nullptr, &vsBlk), "blok VS oluşturma");
    Check(dev->CreatePixelShader(bHeavy->GetBufferPointer(), bHeavy->GetBufferSize(), nullptr, &psHeavy), "ağır PS oluşturma");
    Check(dev->CreatePixelShader(bReuse->GetBufferPointer(), bReuse->GetBufferSize(), nullptr, &psReuse), "yeniden kullanım PS oluşturma");
    Check(dev->CreateComputeShader(bProxy->GetBufferPointer(), bProxy->GetBufferSize(), nullptr, &csProxy), "proxy CS oluşturma");
    Check(dev->CreateComputeShader(bArgs->GetBufferPointer(), bArgs->GetBufferSize(), nullptr, &csArgs), "args CS oluşturma");
    Check(dev->CreateComputeShader(bErr->GetBufferPointer(), bErr->GetBufferSize(), nullptr, &csErr), "hata CS oluşturma");

    // ---- Dokular ----
    auto makeTex = [&](DXGI_FORMAT f, UINT bind) {
        D3D11_TEXTURE2D_DESC d{};
        d.Width = W; d.Height = H; d.MipLevels = 1; d.ArraySize = 1; d.Format = f;
        d.SampleDesc.Count = 1; d.Usage = D3D11_USAGE_DEFAULT; d.BindFlags = bind;
        ComPtr<ID3D11Texture2D> t;
        Check(dev->CreateTexture2D(&d, nullptr, &t), "doku oluşturma");
        return t;
    };
    ComPtr<ID3D11Texture2D> stdTex = makeTex(DXGI_FORMAT_R8G8B8A8_UNORM, D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE);
    ComPtr<ID3D11Texture2D> histTex[2], proxyTex[2];
    ComPtr<ID3D11RenderTargetView> stdRtv, histRtv[2];
    ComPtr<ID3D11ShaderResourceView> stdSrv, histSrv[2], proxySrv[2];
    ComPtr<ID3D11UnorderedAccessView> proxyUav[2];
    Check(dev->CreateRenderTargetView(stdTex.Get(), nullptr, &stdRtv), "RTV");
    Check(dev->CreateShaderResourceView(stdTex.Get(), nullptr, &stdSrv), "SRV");
    for (int i = 0; i < 2; ++i) {
        histTex[i] = makeTex(DXGI_FORMAT_R8G8B8A8_UNORM, D3D11_BIND_RENDER_TARGET | D3D11_BIND_SHADER_RESOURCE);
        proxyTex[i] = makeTex(DXGI_FORMAT_R32_UINT, D3D11_BIND_UNORDERED_ACCESS | D3D11_BIND_SHADER_RESOURCE);
        Check(dev->CreateRenderTargetView(histTex[i].Get(), nullptr, &histRtv[i]), "RTV");
        Check(dev->CreateShaderResourceView(histTex[i].Get(), nullptr, &histSrv[i]), "SRV");
        Check(dev->CreateShaderResourceView(proxyTex[i].Get(), nullptr, &proxySrv[i]), "SRV");
        Check(dev->CreateUnorderedAccessView(proxyTex[i].Get(), nullptr, &proxyUav[i]), "UAV");
    }

    // ---- Tamponlar (ham / ByteAddressBuffer) ----
    auto makeRaw = [&](UINT bytes, UINT misc, ComPtr<ID3D11Buffer>& buf,
                       ComPtr<ID3D11UnorderedAccessView>& uav, ComPtr<ID3D11ShaderResourceView>& srv) {
        D3D11_BUFFER_DESC d{};
        d.ByteWidth = bytes; d.Usage = D3D11_USAGE_DEFAULT;
        d.BindFlags = D3D11_BIND_UNORDERED_ACCESS | D3D11_BIND_SHADER_RESOURCE;
        d.MiscFlags = misc | D3D11_RESOURCE_MISC_BUFFER_ALLOW_RAW_VIEWS;
        Check(dev->CreateBuffer(&d, nullptr, &buf), "tampon oluşturma");
        D3D11_UNORDERED_ACCESS_VIEW_DESC u{};
        u.Format = DXGI_FORMAT_R32_TYPELESS; u.ViewDimension = D3D11_UAV_DIMENSION_BUFFER;
        u.Buffer.NumElements = bytes / 4; u.Buffer.Flags = D3D11_BUFFER_UAV_FLAG_RAW;
        Check(dev->CreateUnorderedAccessView(buf.Get(), &u, &uav), "tampon UAV");
        D3D11_SHADER_RESOURCE_VIEW_DESC s{};
        s.Format = DXGI_FORMAT_R32_TYPELESS; s.ViewDimension = D3D11_SRV_DIMENSION_BUFFEREX;
        s.BufferEx.NumElements = bytes / 4; s.BufferEx.Flags = D3D11_BUFFEREX_SRV_FLAG_RAW;
        Check(dev->CreateShaderResourceView(buf.Get(), &s, &srv), "tampon SRV");
    };
    ComPtr<ID3D11Buffer> blocksBuf, argsBuf, statsBuf;
    ComPtr<ID3D11UnorderedAccessView> blocksUav, argsUav, statsUav;
    ComPtr<ID3D11ShaderResourceView> blocksSrv, argsSrv, statsSrv;
    const UINT statStride = 32;                       // bayt / kare
    const UINT statBytes = (measured + 1) * statStride; // +1: ısınma için çöp yuva
    makeRaw((1 + bx * by) * 4, 0, blocksBuf, blocksUav, blocksSrv);
    makeRaw(16, D3D11_RESOURCE_MISC_DRAWINDIRECT_ARGS, argsBuf, argsUav, argsSrv);
    makeRaw(statBytes, 0, statsBuf, statsUav, statsSrv);

    ComPtr<ID3D11Buffer> statsStage;
    {
        D3D11_BUFFER_DESC d{};
        d.ByteWidth = statBytes; d.Usage = D3D11_USAGE_STAGING; d.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
        Check(dev->CreateBuffer(&d, nullptr, &statsStage), "hazırlık (staging) tamponu");
    }
    ComPtr<ID3D11Buffer> cb;
    {
        D3D11_BUFFER_DESC d{};
        d.ByteWidth = sizeof(GpuParams); d.Usage = D3D11_USAGE_DYNAMIC;
        d.BindFlags = D3D11_BIND_CONSTANT_BUFFER; d.CPUAccessFlags = D3D11_CPU_ACCESS_WRITE;
        Check(dev->CreateBuffer(&d, nullptr, &cb), "sabit tampon");
    }
    ComPtr<ID3D11RasterizerState> rs;
    {
        D3D11_RASTERIZER_DESC d{};
        d.FillMode = D3D11_FILL_SOLID; d.CullMode = D3D11_CULL_NONE; d.DepthClipEnable = TRUE;
        Check(dev->CreateRasterizerState(&d, &rs), "rasterizer durumu");
    }

    // ---- Sorgular (tümü önceden, döngüde okuma yok) ----
    std::vector<ComPtr<ID3D11Query>> disj(measured);
    std::vector<std::array<ComPtr<ID3D11Query>, 5>> ts(measured);
    {
        D3D11_QUERY_DESC qd{}; 
        for (UINT i = 0; i < measured; ++i) {
            qd.Query = D3D11_QUERY_TIMESTAMP_DISJOINT;
            Check(dev->CreateQuery(&qd, &disj[i]), "disjoint sorgusu");
            qd.Query = D3D11_QUERY_TIMESTAMP;
            for (int k = 0; k < 5; ++k) Check(dev->CreateQuery(&qd, &ts[i][k]), "zaman damgası sorgusu");
        }
    }

    // ---- Sabit durum ----
    const UINT clr[4] = { 0, 0, 0, 0 };
    ctx->ClearUnorderedAccessViewUint(blocksUav.Get(), clr);
    ctx->ClearUnorderedAccessViewUint(argsUav.Get(), clr);
    ctx->ClearUnorderedAccessViewUint(statsUav.Get(), clr);
    D3D11_VIEWPORT vp{ 0.f, 0.f, static_cast<float>(W), static_cast<float>(H), 0.f, 1.f };
    ctx->RSSetViewports(1, &vp);
    ctx->RSSetState(rs.Get());
    ID3D11Buffer* cbp = cb.Get();
    ctx->VSSetConstantBuffers(0, 1, &cbp);
    ctx->PSSetConstantBuffers(0, 1, &cbp);
    ctx->CSSetConstantBuffers(0, 1, &cbp);
    ctx->IASetInputLayout(nullptr);

    ID3D11ShaderResourceView* nullSrv[3] = {};
    ID3D11UnorderedAccessView* nullUav[2] = {};
    ID3D11RenderTargetView* nullRtv[1] = {};
    const UINT keep[2] = { 0xFFFFFFFFu, 0xFFFFFFFFu };

    // ---- Kare döngüsü ----
    for (UINT f = 0; f < total; ++f) {
        const bool meas = f >= warm;
        const UINT m = meas ? f - warm : 0;
        const UINT cur = f & 1, prev = cur ^ 1;

        GpuParams p{};
        p.cam[0] = static_cast<int32_t>(f) * c.camVx;
        p.cam[1] = static_cast<int32_t>(f) * c.camVy;
        p.camDelta[0] = c.camVx; p.camDelta[1] = c.camVy;
        p.res[0] = W; p.res[1] = H;
        p.blockSize = B; p.blocksX = bx; p.blocksY = by;
        p.frameIndex = f; p.refreshPeriod = c.refreshPeriod;
        p.forceAll = (f == 0) ? 1u : 0u;
        const float t = static_cast<float>(f) / 60.0f;
        p.time = t; p.threshold = c.threshold; p.heavyIter = c.heavyIterations;
        p.statSlot = meas ? m : measured;
        p.spriteCenter[0] = 0.5f * W + std::cos(t * 1.3f) * 0.30f * W;
        p.spriteCenter[1] = 0.5f * H + std::sin(t * 1.9f) * 0.30f * H;
        p.spriteRadius = 0.12f * H;
        {
            D3D11_MAPPED_SUBRESOURCE ms{};
            Check(ctx->Map(cb.Get(), 0, D3D11_MAP_WRITE_DISCARD, 0, &ms), "sabit tampon Map");
            memcpy(ms.pData, &p, sizeof p);
            ctx->Unmap(cb.Get(), 0);
        }

        auto stamp = [&](int k) { if (meas) ctx->End(ts[m][k].Get()); };
        if (meas) { ctx->Begin(disj[m].Get()); }
        stamp(0);

        // 1) Standart: tam ekran ağır geçiş
        ctx->OMSetRenderTargets(1, stdRtv.GetAddressOf(), nullptr);
        ctx->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLELIST);
        ctx->VSSetShader(vsFs.Get(), nullptr, 0);
        ctx->PSSetShader(psHeavy.Get(), nullptr, 0);
        ctx->Draw(3, 0);
        stamp(1);

        // 2) APR: proxy + karşılaştırma + blok listesi
        {
            ID3D11UnorderedAccessView* u[2] = { proxyUav[cur].Get(), blocksUav.Get() };
            ctx->CSSetShader(csProxy.Get(), nullptr, 0);
            ctx->CSSetShaderResources(0, 1, proxySrv[prev].GetAddressOf());
            ctx->CSSetUnorderedAccessViews(0, 2, u, keep);
            ctx->Dispatch(bx, by, 1);
            ctx->CSSetUnorderedAccessViews(0, 2, nullUav, keep);
            ctx->CSSetShaderResources(0, 1, nullSrv);

            // 3) Indirect argümanları (GPU'da, CPU okuması yok)
            ID3D11UnorderedAccessView* u2[2] = { blocksUav.Get(), argsUav.Get() };
            ctx->CSSetShader(csArgs.Get(), nullptr, 0);
            ctx->CSSetUnorderedAccessViews(0, 2, u2, keep);
            ctx->Dispatch(1, 1, 1);
            ctx->CSSetUnorderedAccessViews(0, 2, nullUav, keep);
        }
        stamp(2);

        // 4) Önceki kareyi (kaydırarak) yeniden kullan
        ctx->OMSetRenderTargets(1, histRtv[cur].GetAddressOf(), nullptr);
        ctx->VSSetShader(vsFs.Get(), nullptr, 0);
        ctx->PSSetShader(psReuse.Get(), nullptr, 0);
        ctx->PSSetShaderResources(0, 1, histSrv[prev].GetAddressOf());
        ctx->Draw(3, 0);
        ctx->PSSetShaderResources(0, 1, nullSrv);
        stamp(3);

        // 5) Yalnızca değişen bloklar için ağır gölgelendirici
        ctx->IASetPrimitiveTopology(D3D11_PRIMITIVE_TOPOLOGY_TRIANGLESTRIP);
        ctx->VSSetShader(vsBlk.Get(), nullptr, 0);
        ctx->VSSetShaderResources(0, 1, blocksSrv.GetAddressOf());
        ctx->PSSetShader(psHeavy.Get(), nullptr, 0);
        ctx->DrawInstancedIndirect(argsBuf.Get(), 0);
        ctx->VSSetShaderResources(0, 1, nullSrv);
        stamp(4);

        // 6) Hata ölçümü (zamanlanmaz)
        ctx->OMSetRenderTargets(1, nullRtv, nullptr);
        {
            ID3D11ShaderResourceView* s[3] = { stdSrv.Get(), histSrv[cur].Get(), argsSrv.Get() };
            ctx->CSSetShader(csErr.Get(), nullptr, 0);
            ctx->CSSetShaderResources(0, 3, s);
            ctx->CSSetUnorderedAccessViews(0, 1, statsUav.GetAddressOf(), keep);
            ctx->Dispatch((W + 15) / 16, (H + 15) / 16, 1);
            ctx->CSSetUnorderedAccessViews(0, 1, nullUav, keep);
            ctx->CSSetShaderResources(0, 3, nullSrv);
        }
        if (meas) ctx->End(disj[m].Get());
        if ((f & 15) == 15) ctx->Flush();
    }
    ctx->CopyResource(statsStage.Get(), statsBuf.Get());
    ctx->Flush();

    // ---- Sonuçları topla (yalnızca bu noktada CPU, GPU'yu bekler) ----
    auto waitData = [&](ID3D11Query* q, void* data, UINT size) {
        const ULONGLONG t0 = GetTickCount64();
        for (;;) {
            HRESULT hr = ctx->GetData(q, data, size, 0);
            if (hr == S_OK) return;
            if (FAILED(hr)) Fail("Sorgu verisi okunamadı.");
            if (GetTickCount64() - t0 > 30000) Fail("Sorgu verisi 30 sn içinde hazır olmadı.");
            Sleep(1);
        }
    };

    std::vector<double> vStd, vProxy, vReuse, vHeavy, vApr;
    for (UINT i = 0; i < measured; ++i) {
        D3D11_QUERY_DATA_TIMESTAMP_DISJOINT dj{};
        waitData(disj[i].Get(), &dj, sizeof dj);
        UINT64 v[5] = {};
        for (int k = 0; k < 5; ++k) waitData(ts[i][k].Get(), &v[k], sizeof(UINT64));
        if (dj.Disjoint || dj.Frequency == 0) continue;
        const double toMs = 1000.0 / static_cast<double>(dj.Frequency);
        const double s  = static_cast<double>(v[1] - v[0]) * toMs;
        const double pr = static_cast<double>(v[2] - v[1]) * toMs;
        const double ru = static_cast<double>(v[3] - v[2]) * toMs;
        const double hv = static_cast<double>(v[4] - v[3]) * toMs;
        vStd.push_back(s); vProxy.push_back(pr); vReuse.push_back(ru); vHeavy.push_back(hv);
        vApr.push_back(pr + ru + hv);
    }
    r.framesMeasured = measured;
    r.timestampsValid = static_cast<uint32_t>(vStd.size());
    if (vStd.empty()) Fail("Hiçbir karede geçerli zaman damgası alınamadı (disjoint).");

    r.stdAvgMs = Mean(vStd);   r.stdP95Ms = Percentile95(vStd);
    r.aprAvgMs = Mean(vApr);   r.aprP95Ms = Percentile95(vApr);
    r.aprProxyMs = Mean(vProxy); r.aprReuseMs = Mean(vReuse); r.aprHeavyMs = Mean(vHeavy);
    r.speedup = r.aprAvgMs > 0.0 ? r.stdAvgMs / r.aprAvgMs : 0.0;

    // Otomatik kapatma: çevrimdışı simülasyon (ölçülmüş sürelerle)
    {
        AprGovernor g;
        r.governorFirstDisable = -1;
        for (size_t i = 0; i < vStd.size(); ++i) {
            bool wasOn = g.Update(vStd[i], vApr[i]);
            if (!g.enabled() && wasOn && r.governorFirstDisable < 0) r.governorFirstDisable = static_cast<int32_t>(i);
            if (!g.enabled()) ++r.governorDisabledFrames;
        }
    }

    D3D11_MAPPED_SUBRESOURCE ms{};
    Check(ctx->Map(statsStage.Get(), 0, D3D11_MAP_READ, 0, &ms), "istatistik Map");
    const uint32_t* st = static_cast<const uint32_t*>(ms.pData);
    const double px = static_cast<double>(W) * static_cast<double>(H);
    double sumMse = 0, sumBad = 0, sumDirty = 0, maxErr = 0;
    for (UINT i = 0; i < measured; ++i) {
        const uint32_t* s = st + static_cast<size_t>(i) * (statStride / 4);
        const uint64_t sq = (static_cast<uint64_t>(s[1]) << 32) | s[0];
        sumMse += (static_cast<double>(sq) / 1048576.0) / px;
        maxErr = std::max(maxErr, static_cast<double>(s[2]));
        sumBad += static_cast<double>(s[3]) / px * 100.0;
        sumDirty += static_cast<double>(s[4]) / static_cast<double>(bx * by) * 100.0;
    }
    ctx->Unmap(statsStage.Get(), 0);
    const double mse = sumMse / measured;
    r.rmse = std::sqrt(mse);
    r.psnrDb = mse <= 1e-12 ? 100.0 : std::min(100.0, -10.0 * std::log10(mse));
    r.maxAbsErr = maxErr;
    r.badPixelPercent = sumBad / measured;
    r.dirtyPercent = sumDirty / measured;
}

} // namespace

extern "C" int apr_run_benchmark(const AprBenchConfig* cfg, AprBenchResult* res) {
    if (!cfg || !res) return 0;
    const uint32_t resSize = res->structSize;
    if (resSize != sizeof(AprBenchResult)) return 0; // çağıran taraf uyumsuz; yazamayız
    memset(res, 0, sizeof(*res));
    res->structSize = sizeof(AprBenchResult);
    res->governorFirstDisable = -1;
    if (cfg->structSize != sizeof(AprBenchConfig)) {
        CopyStr(res->errorText, sizeof res->errorText, "AprBenchConfig yapı boyutu uyuşmuyor (ABI hatası).");
        return 0;
    }
    try {
        RunImpl(*cfg, *res);
        res->ok = 1;
        return 1;
    } catch (const std::exception& e) {
        CopyStr(res->errorText, sizeof res->errorText, e.what());
        res->ok = 0;
        return 0;
    }
}
