#include "scene.hlsli"

float4 main(float4 pos : SV_Position) : SV_Target
{
    return float4(SceneHeavy(uint2(pos.xy)), 1.0);
}
