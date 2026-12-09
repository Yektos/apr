RWByteAddressBuffer Blocks : register(u0);
RWByteAddressBuffer Args   : register(u1);

[numthreads(1, 1, 1)]
void main()
{
    uint n = Blocks.Load(0);
    // DrawInstancedIndirect: VertexCountPerInstance, InstanceCount, StartVertex, StartInstance
    // NOT: Store4 / uint4 yazimi Shader Model 6 gerektirir. Hedef SM 5.0 oldugu icin
    // dort ayri Store cagrisi kullanilir (ByteAddressBuffer'da SM 5.0 destekli tek yol).
    Args.Store(0,  4u);   // VertexCountPerInstance (triangle strip: 2 ucgen)
    Args.Store(4,  n);    // InstanceCount
    Args.Store(8,  0u);   // StartVertexLocation
    Args.Store(12, 0u);   // StartInstanceLocation
    Blocks.Store(0, 0);   // sayaci sifirla
}
