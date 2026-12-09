// Ortak sahne tanimi (ASCII). Hem standart hem APR yolu ayni fonksiyonlari kullanir.
#ifndef BLOCK
#define BLOCK 16
#endif

cbuffer Params : register(b0)
{
    int2   cam;           // bu karenin kamera kaymasi (piksel)
    int2   camDelta;      // cam(t) - cam(t-1)
    uint2  res;
    uint   blockSize;
    uint   blocksX;
    uint   blocksY;
    uint   frameIndex;
    uint   refreshPeriod;
    uint   forceAll;
    float  time;
    float  threshold;
    uint   heavyIter;
    uint   statSlot;
    float2 spriteCenter;
    float  spriteRadius;
    float  pad1;
};

float Hash21(float2 p)
{
    p = frac(p * float2(123.34, 456.21));
    p += dot(p, p + 45.32);
    return frac(p.x * p.y);
}

float VNoise(float2 p)
{
    float2 i = floor(p);
    float2 f = frac(p);
    f = f * f * (3.0 - 2.0 * f);
    float a = Hash21(i);
    float b = Hash21(i + float2(1, 0));
    float c = Hash21(i + float2(0, 1));
    float d = Hash21(i + float2(1, 1));
    return lerp(lerp(a, b, f.x), lerp(c, d, f.x), f.y);
}

float Fbm(float2 p, uint oct)
{
    float v = 0.0;
    float a = 0.5;
    [loop] for (uint i = 0; i < oct; i++)
    {
        v += a * VNoise(p);
        p = p * 2.03 + float2(17.1, 9.2);
        a *= 0.5;
    }
    return v;
}

bool InPanel(float2 sp)
{
    float2 uv = sp / float2(res);
    return uv.x > 0.05 && uv.x < 0.32 && uv.y > 0.62 && uv.y < 0.95;
}

float SpriteCoverage(float2 sp)
{
    float d = distance(sp + 0.5, spriteCenter);
    return 1.0 - smoothstep(spriteRadius - 1.5, spriteRadius + 0.5, d);
}

// Ucuz imza: x = dunya-uzayi arka plan, y = panel animasyonu, z = kure ortusu
float3 SceneProxy(uint2 p)
{
    float2 w = float2(int2(p) + cam);
    float bg = 0.5 + 0.5 * sin(w.x * 0.011) * sin(w.y * 0.017);
    float panel = InPanel(float2(p)) ? (0.5 + 0.5 * sin(time * 6.0 + float(p.x) * 0.03 + float(p.y) * 0.02)) : 0.0;
    float spr = SpriteCoverage(float2(p));
    return float3(bg, panel, spr);
}

uint PackProxy(float3 v)
{
    uint3 q = (uint3)(saturate(v) * 1023.0 + 0.5);
    return q.x | (q.y << 10) | (q.z << 20);
}

float3 UnpackProxy(uint u)
{
    return float3(float(u & 1023u), float((u >> 10) & 1023u), float((u >> 20) & 1023u)) / 1023.0;
}

// Pahali gercek golgelendirici
float3 BackgroundHeavy(float2 w)
{
    float2 p = w * 0.004;
    float q = Fbm(p, heavyIter);
    float r = Fbm(p + q * 2.0 + 3.7, heavyIter);
    float3 col = lerp(float3(0.10, 0.25, 0.35), float3(0.85, 0.70, 0.40), r);
    return col * (0.6 + 0.8 * q);
}

float3 SceneHeavy(uint2 p)
{
    float2 sp = float2(p);
    float2 w = float2(int2(p) + cam);
    float3 col = BackgroundHeavy(w);

    if (InPanel(sp))
    {
        float n = Fbm(sp * 0.02 + float2(time * 0.8, time * 0.5), heavyIter);
        float3 pc = lerp(float3(0.05, 0.20, 0.50), float3(0.60, 0.90, 1.00), n);
        col = lerp(col, pc, 0.85);
    }

    float cov = SpriteCoverage(sp);
    if (cov > 0.0)
    {
        float2 q = (sp + 0.5 - spriteCenter) / spriteRadius;
        float z = sqrt(saturate(1.0 - dot(q, q)));
        float3 nrm = normalize(float3(q, z));
        float3 baseCol = float3(0.9, 0.3, 0.2) * (0.6 + 0.8 * Fbm(q * 3.0 + time, heavyIter));
        float diff = saturate(dot(nrm, normalize(float3(-0.4, -0.6, 0.7))));
        col = lerp(col, baseCol * (0.25 + 0.75 * diff), cov);
    }
    return saturate(col);
}
