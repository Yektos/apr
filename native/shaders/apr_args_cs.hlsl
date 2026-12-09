RWByteAddressBuffer Blocks : register(u0);
RWByteAddressBuffer Args   : register(u1);

[numthreads(1, 1, 1)]
void main()
{
    uint n = Blocks.Load(0);
    // DrawInstancedIndirect: VertexCountPerInstance, InstanceCount, StartVertex, StartInstance
    Args.Store4(0, uint4(4, n, 0, 0));
    Blocks.Store(0, 0);   // sonraki kare icin sayaci sifirla
}
