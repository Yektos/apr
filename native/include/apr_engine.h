#pragma once
/* APR Engine - C uyumlu arayüz. Derlenmedi / test edilmedi. */
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

#ifdef APR_BUILD_DLL
#define APR_API __declspec(dllexport)
#else
#define APR_API __declspec(dllimport)
#endif

/* Tüm alanlar 4 bayt. Boyut: 48 */
typedef struct AprBenchConfig {
    uint32_t structSize;
    uint32_t width, height;
    uint32_t blockSize;      /* 8, 16 veya 32 */
    uint32_t frames;         /* ölçülen kare sayısı */
    uint32_t warmupFrames;
    int32_t  camVx, camVy;   /* kare başına tamsayı kamera kayması (hareket vektörü) */
    uint32_t refreshPeriod;  /* her blok en geç bu kadar karede bir yenilenir (>=1) */
    float    threshold;      /* proxy farkı eşiği 0..1 */
    uint32_t heavyIterations;
    uint32_t useWarp;        /* 1: WARP yazılım adaptörü (süreler anlamsız) */
} AprBenchConfig;

/* Boyut: 520. Çift duyarlıklı alanlar 416. ofsetten başlar. */
typedef struct AprBenchResult {
    uint32_t structSize;
    uint32_t ok;
    uint32_t isSoftware;
    uint32_t timestampsValid;      /* geçerli (disjoint olmayan) ölçülen kare sayısı */
    uint32_t framesMeasured;
    uint32_t governorDisabledFrames;
    int32_t  governorFirstDisable; /* -1: hiç kapanmadı */
    uint32_t reserved;
    char     adapterName[128];     /* UTF-8 */
    char     errorText[256];       /* UTF-8 */
    double   stdAvgMs, stdP95Ms;
    double   aprAvgMs, aprP95Ms;   /* proxy + yeniden kullanım + ağır geçiş */
    double   aprProxyMs, aprReuseMs, aprHeavyMs;
    double   speedup;              /* stdAvg / aprAvg */
    double   dirtyPercent;         /* yeniden çizilen blok yüzdesi (ortalama) */
    double   rmse;                 /* 0..1 ölçeğinde */
    double   psnrDb;               /* 100 = özdeş */
    double   maxAbsErr;            /* 0..255 düzeyi, kare maksimumlarının maksimumu */
    double   badPixelPercent;      /* kanal farkı > 2/255 olan piksel yüzdesi */
} AprBenchResult;

APR_API int  apr_get_version(char* buf, uint32_t bufSize);
APR_API void apr_default_config(AprBenchConfig* cfg);
APR_API int  apr_run_benchmark(const AprBenchConfig* cfg, AprBenchResult* res); /* 1: başarılı */
APR_API int  apr_query_adapters(char* buf, uint32_t bufSize);                  /* adaptör sayısı */

#ifdef __cplusplus
}
#endif
