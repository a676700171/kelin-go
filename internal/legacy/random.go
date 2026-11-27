package legacy

import "errors"

var ErrLegacyRandomRange = errors.New("legacy Random minimum exceeds maximum")
var ErrLegacyTickCountPending = errors.New("legacy Environment.TickCount source is unavailable")

// FrameworkRandom reproduces the seeded .NET Framework System.Random used by
// the reference CLR. It is not cryptographic and is not safe for concurrent use.
// Explicit seeds never read time, uptime or an OS random source.
type FrameworkRandom struct {
	seed        [56]int32
	next, nextP int
}

func NewFrameworkRandom(seed int32) *FrameworkRandom {
	const max int32 = 2147483647
	subtraction := seed
	if seed == -2147483648 {
		subtraction = max
	} else if seed < 0 {
		subtraction = -seed
	}
	r := &FrameworkRandom{nextP: 21}
	mj, mk := int32(161803398)-subtraction, int32(1)
	r.seed[55] = mj
	for i := 1; i < 55; i++ {
		ii := (21 * i) % 55
		r.seed[ii] = mk
		mk = mj - mk
		if mk < 0 {
			mk += max
		}
		mj = r.seed[ii]
	}
	for k := 1; k < 5; k++ {
		for i := 1; i < 56; i++ {
			r.seed[i] -= r.seed[1+(i+30)%55]
			if r.seed[i] < 0 {
				r.seed[i] += max
			}
		}
	}
	return r
}

// The original parameterless constructor reads TickCount exactly once and
// delegates to the same seeded constructor, including negative wrapped ticks.
func NewDefaultFrameworkRandom(tickCount func() (int32, error)) (*FrameworkRandom, error) {
	if tickCount == nil {
		return nil, ErrLegacyTickCountPending
	}
	seed, err := tickCount()
	if err != nil {
		return nil, err
	}
	return NewFrameworkRandom(seed), nil
}

func (r *FrameworkRandom) internalSample() int32 {
	const max int32 = 2147483647
	r.next++
	if r.next >= 56 {
		r.next = 1
	}
	r.nextP++
	if r.nextP >= 56 {
		r.nextP = 1
	}
	value := r.seed[r.next] - r.seed[r.nextP]
	if value == max {
		value--
	}
	if value < 0 {
		value += max
	}
	r.seed[r.next] = value
	return value
}

func (r *FrameworkRandom) sample() float64 {
	return float64(r.internalSample()) * (1.0 / 2147483647.0)
}

// NextRange reproduces Random.Next(minValue, maxValue) for the whole Int32
// domain. The CLR's large-width branch consumes two InternalSample values.
func (r *FrameworkRandom) NextRange(minValue, maxValue int) (int, error) {
	if minValue > maxValue {
		return 0, ErrLegacyRandomRange
	}
	if int64(minValue) < -2147483648 || int64(maxValue) > 2147483647 {
		return 0, ErrLegacyRandomRange
	}
	width := int64(maxValue) - int64(minValue)
	if width <= 2147483647 {
		return int(r.sample()*float64(width)) + minValue, nil
	}
	// Preserve the CLR's separate signed normalization for large ranges.
	value := r.internalSample()
	if r.internalSample()%2 == 0 {
		value = -value
	}
	sample := (float64(value) + 2147483646.0) / 4294967293.0
	return int(int64(sample*float64(width)) + int64(minValue)), nil
}

// LoginNonce is exactly Random.Next(5000, 99999), with an exclusive upper bound.
func (r *FrameworkRandom) LoginNonce() int {
	value, _ := r.NextRange(5000, 99999)
	return value
}
