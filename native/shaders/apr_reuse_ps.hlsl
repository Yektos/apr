#include "scene.hlsli"

Texture2D<float4> Prev : register(t0);

float4 main(float4 pos : SV_Position) : SV_Target
{
    int2 s = int2(pos.xy) + camDelta;
    if (any(s < 0) || any(s >= int2(res)))
        return float4(0, 0, 0, 1);   // bu bloklar zaten kirli isaretlenir
    return Prev.Load(int3(s, 0));
}
