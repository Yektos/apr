#include "scene.hlsli"

// Blocks[0] = sayac, Blocks[1..] = blok indeksleri
ByteAddressBuffer Blocks : register(t0);

float4 main(uint vid : SV_VertexID, uint iid : SV_InstanceID) : SV_Position
{
    uint b = Blocks.Load((1 + iid) * 4);
    uint2 bc = uint2(b % blocksX, b / blocksX);
    float2 corner = float2(vid & 1, vid >> 1);
    float2 px = (float2(bc) + corner) * float(blockSize);
    float2 ndc = float2(px.x / float(res.x) * 2.0 - 1.0, 1.0 - px.y / float(res.y) * 2.0);
    return float4(ndc, 0.0, 1.0);
}
