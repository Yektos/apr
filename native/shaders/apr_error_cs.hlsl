#include "scene.hlsli"

Texture2D<float4>   RefTex  : register(t0);   // standart cikti
Texture2D<float4>   TestTex : register(t1);   // APR cikti
ByteAddressBuffer   Args    : register(t2);   // [1] = cizilen blok sayisi
RWByteAddressBuffer Stats   : register(u0);   // kare basina 8 uint: sumLo,sumHi,max,bad,dirty

groupshared uint gSum;
groupshared uint gMax;
groupshared uint gBad;

[numthreads(16, 16, 1)]
void main(uint3 id : SV_DispatchThreadID, uint3 gid : SV_GroupID, uint gi : SV_GroupIndex)
{
    if (gi == 0) { gSum = 0; gMax = 0; gBad = 0; }
    GroupMemoryBarrierWithGroupSync();

    if (all(id.xy < res))
    {
        float3 a = RefTex.Load(int3(id.xy, 0)).rgb;
        float3 b = TestTex.Load(int3(id.xy, 0)).rgb;
        float3 d = abs(a - b);
        float m = max(d.x, max(d.y, d.z));
        uint sq = (uint)((dot(d, d) / 3.0) * 1048576.0 + 0.5);
        InterlockedAdd(gSum, sq);
        InterlockedMax(gMax, (uint)(m * 255.0 + 0.5));
        if (m * 255.0 > 2.0) InterlockedAdd(gBad, 1u);
    }
    GroupMemoryBarrierWithGroupSync();

    if (gi == 0)
    {
        uint slot = statSlot * 32;
        uint old;
        Stats.InterlockedAdd(slot + 0, gSum, old);
        if (old + gSum < old) Stats.InterlockedAdd(slot + 4, 1u, old);   // tasima
        Stats.InterlockedMax(slot + 8, gMax, old);
        Stats.InterlockedAdd(slot + 12, gBad, old);
        if (gid.x == 0 && gid.y == 0) Stats.Store(slot + 16, Args.Load(4));
    }
}
