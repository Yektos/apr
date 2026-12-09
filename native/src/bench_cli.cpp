// Konsol benchmark. Derlenmedi / test edilmedi.
#define NOMINMAX
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include "apr_engine.h"

int main(int argc, char** argv) {
    SetConsoleOutputCP(CP_UTF8);
    AprBenchConfig c;
    apr_default_config(&c);
    for (int i = 1; i < argc; ++i) {
        auto is = [&](const char* n) { return std::strcmp(argv[i], n) == 0; };
        auto next = [&]() -> const char* { return (i + 1 < argc) ? argv[++i] : "0"; };
        if (is("--width")) c.width = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--height")) c.height = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--block")) c.blockSize = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--frames")) c.frames = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--warmup")) c.warmupFrames = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--cam-x")) c.camVx = std::atoi(next());
        else if (is("--cam-y")) c.camVy = std::atoi(next());
        else if (is("--refresh")) c.refreshPeriod = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--threshold")) c.threshold = static_cast<float>(std::atof(next()));
        else if (is("--iter")) c.heavyIterations = static_cast<uint32_t>(std::atoi(next()));
        else if (is("--warp")) c.useWarp = 1;
        else if (is("--adapters")) {
            char buf[4096];
            apr_query_adapters(buf, sizeof buf);
            std::printf("%s", buf);
            return 0;
        } else {
            std::printf("Kullanım: apr_bench [--width N --height N --block 8|16|32 --frames N --warmup N\n"
                        "  --cam-x N --cam-y N --refresh N --threshold F --iter N --warp --adapters]\n");
            return 2;
        }
    }
    AprBenchResult r;
    std::memset(&r, 0, sizeof r);
    r.structSize = sizeof r;
    if (!apr_run_benchmark(&c, &r)) {
        std::printf("HATA: %s\n", r.errorText[0] ? r.errorText : "bilinmeyen hata");
        return 1;
    }
    std::printf("Adaptör: %s%s\n", r.adapterName, r.isSoftware ? "  [YAZILIM - süreler anlamsız]" : "");
    std::printf("Geçerli ölçülen kare: %u / %u\n", r.timestampsValid, r.framesMeasured);
    std::printf("Standart  : ort %.3f ms, p95 %.3f ms\n", r.stdAvgMs, r.stdP95Ms);
    std::printf("APR       : ort %.3f ms, p95 %.3f ms (proxy %.3f + yeniden kullanım %.3f + ağır %.3f)\n",
                r.aprAvgMs, r.aprP95Ms, r.aprProxyMs, r.aprReuseMs, r.aprHeavyMs);
    std::printf("Hız oranı (standart/APR): %.3fx\n", r.speedup);
    std::printf("Yeniden çizilen blok: %%%.2f\n", r.dirtyPercent);
    std::printf("Hata: RMSE %.5f, PSNR %.2f dB, maks %.0f/255, kötü piksel %%%.4f\n",
                r.rmse, r.psnrDb, r.maxAbsErr, r.badPixelPercent);
    std::printf("Otomatik kapatma (simülasyon): kapalı kare %u, ilk kapanma karesi %d\n",
                r.governorDisabledFrames, r.governorFirstDisable);
    std::printf("Not: süreler GPU süresidir; sunum yok, 60 FPS sınırı uygulanmadı.\n");
    return 0;
}
