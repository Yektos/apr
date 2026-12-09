#include "scene.hlsli"

RWTexture2D<uint>   ProxyCur  : register(u0);
RWByteAddressBuffer Blocks    : register(u1);
Texture2D<uint>     ProxyPrev : register(t0);

groupshared uint gDirty;

[numthreads(BLOCK, BLOCK, 1)]
void main(uint3 gid : SV_GroupID, uint3 gtid : SV_GroupThreadID, uint gi : SV_GroupIndex)
{
    if (gi == 0) gDirty = 0;
    GroupMemoryBarrierWithGroupSync();

    uint2 p = gid.xy * BLOCK + gtid.xy;
    if (all(p < res))
    {
        uint cur = PackProxy(SceneProxy(p));
        ProxyCur[p] = cur;

        int2 s = int2(p) + camDelta;
        bool dirty = false;
        if (any(s < 0) || any(s >= int2(res)))
        {
            dirty = true;
        }
        else
        {
            float3 a = UnpackProxy(cur);
            float3 b = UnpackProxy(ProxyPrev.Load(int3(s, 0)));
            float3 d = abs(a - b);
            dirty = max(d.x, max(d.y, d.z)) > threshold;
        }
        if (dirty) InterlockedOr(gDirty, 1u);
    }
    GroupMemoryBarrierWithGroupSync();

    if (gi == 0)
    {
        uint blockIdx = gid.y * blocksX + gid.x;
        bool refresh = ((blockIdx + frameIndex) % refreshPeriod) == 0;
        if (gDirty != 0 || forceAll != 0 || refresh)
        {
            uint slot;
            Blocks.InterlockedAdd(0, 1, slot);
            Blocks.Store((1 + slot) * 4, blockIdx);
        }
    }
}
