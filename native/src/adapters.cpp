// Adaptör listesi ve sürüm. Derlenmedi / test edilmedi.
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <d3d11.h>
#include <dxgi.h>
#include <wrl/client.h>
#include <string>
#include <cstring>
#include <algorithm>
#include "apr_engine.h"

using Microsoft::WRL::ComPtr;

static std::string ToUtf8(const wchar_t* w) {
    int n = WideCharToMultiByte(CP_UTF8, 0, w, -1, nullptr, 0, nullptr, nullptr);
    if (n <= 1) return std::string();
    std::string s(static_cast<size_t>(n), '\0');
    WideCharToMultiByte(CP_UTF8, 0, w, -1, &s[0], n, nullptr, nullptr);
    s.resize(static_cast<size_t>(n - 1));
    return s;
}

static void CopyOut(char* buf, uint32_t size, const std::string& s) {
    if (!buf || size == 0) return;
    size_t k = std::min<size_t>(size - 1, s.size());
    memcpy(buf, s.data(), k);
    buf[k] = 0;
}

extern "C" int apr_get_version(char* buf, uint32_t bufSize) {
    CopyOut(buf, bufSize, "APR Engine 0.1.0-taslak (ABI 1) - derlenmedi/test edilmedi");
    return 1;
}

extern "C" void apr_default_config(AprBenchConfig* c) {
    if (!c) return;
    memset(c, 0, sizeof(*c));
    c->structSize = sizeof(AprBenchConfig);
    c->width = 1280; c->height = 720;
    c->blockSize = 16;
    c->frames = 600; c->warmupFrames = 60;
    c->camVx = 2; c->camVy = 0;
    c->refreshPeriod = 30;
    c->threshold = 0.02f;
    c->heavyIterations = 12;
    c->useWarp = 0;
}

extern "C" int apr_query_adapters(char* buf, uint32_t bufSize) {
    ComPtr<IDXGIFactory1> f;
    if (FAILED(CreateDXGIFactory1(__uuidof(IDXGIFactory1), reinterpret_cast<void**>(f.GetAddressOf())))) {
        CopyOut(buf, bufSize, "DXGI fabrikası oluşturulamadı.");
        return 0;
    }
    std::string out;
    int count = 0;
    ComPtr<IDXGIAdapter1> a;
    for (UINT i = 0; f->EnumAdapters1(i, a.ReleaseAndGetAddressOf()) != DXGI_ERROR_NOT_FOUND; ++i) {
        DXGI_ADAPTER_DESC1 d{};
        a->GetDesc1(&d);
        const D3D_FEATURE_LEVEL want[] = { D3D_FEATURE_LEVEL_11_1, D3D_FEATURE_LEVEL_11_0,
                                           D3D_FEATURE_LEVEL_10_1, D3D_FEATURE_LEVEL_10_0 };
        D3D_FEATURE_LEVEL got = static_cast<D3D_FEATURE_LEVEL>(0);
        ComPtr<ID3D11Device> dev;
        HRESULT hr = D3D11CreateDevice(a.Get(), D3D_DRIVER_TYPE_UNKNOWN, nullptr, 0, want, 4,
                                       D3D11_SDK_VERSION, &dev, &got, nullptr);
        const char* fl = "D3D11 yok";
        if (SUCCEEDED(hr)) {
            switch (got) {
            case D3D_FEATURE_LEVEL_11_1: fl = "FL 11_1"; break;
            case D3D_FEATURE_LEVEL_11_0: fl = "FL 11_0"; break;
            case D3D_FEATURE_LEVEL_10_1: fl = "FL 10_1 (yetersiz)"; break;
            default: fl = "FL 10_0 (yetersiz)"; break;
            }
        }
        char line[512];
        snprintf(line, sizeof line, "%d: %s | ayrılmış %llu MB | paylaşılan %llu MB | %s%s\r\n",
                 static_cast<int>(i), ToUtf8(d.Description).c_str(),
                 static_cast<unsigned long long>(d.DedicatedVideoMemory >> 20),
                 static_cast<unsigned long long>(d.SharedSystemMemory >> 20), fl,
                 (d.Flags & DXGI_ADAPTER_FLAG_SOFTWARE) ? " | YAZILIM" : "");
        out += line;
        ++count;
    }
    if (count == 0) out = "Adaptör bulunamadı.\r\n";
    CopyOut(buf, bufSize, out);
    return count;
}
