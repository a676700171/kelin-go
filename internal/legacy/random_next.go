package legacy

// NextInt32 is System.Random.Next(), which returns InternalSample directly.
// NextRange(0, Int32.MaxValue) takes a floating-point scaling path instead.
func (r *FrameworkRandom) NextInt32() int32 { return r.internalSample() }
