package auth

import "kelin-go/internal/legacy"

type WAPReferenceCodeRandom interface{ NextInt32() (int32, error) }

type WAPReferenceCodeSteps struct {
	Ticks     func() (int64, error)
	Rep       func() (int32, error)
	SetRep    func(int32) error
	NewRandom func(int32) (WAPReferenceCodeRandom, error)
}

type referenceCodeRandom struct{ random *legacy.FrameworkRandom }

func (r referenceCodeRandom) NextInt32() (int32, error) {
	if r.random == nil {
		return 0, legacy.ErrCLRNullString
	}
	return r.random.NextInt32(), nil
}

// GenerateCheckCodeNum has three separate rep reads. Preserve its unchecked
// increment, Int64 shift mask and Next()%10; do not reuse the account captcha.
func GenerateWAPReferenceIncludeCode(count int32, p WAPReferenceCodeSteps) (result legacy.Text, err error) {
	defer referencePageModeRecover(&err)
	referencePageModeNeed(p.Ticks != nil, "DateTime.Now.Ticks")
	ticks := referencePageModeMust(p.Ticks())
	referencePageModeNeed(p.Rep != nil, "WapTool.rep")
	number := ticks + int64(referencePageModeMust(p.Rep()))
	previous := referencePageModeMust(p.Rep())
	referencePageModeNeed(p.SetRep != nil, "WapTool.rep assignment")
	referencePageModeMust(true, p.SetRep(previous+1))
	shift := uint32(referencePageModeMust(p.Rep())) & 63
	seed := int32(number) | int32(number>>shift)
	var random WAPReferenceCodeRandom
	if p.NewRandom != nil {
		random = referencePageModeMust(p.NewRandom(seed))
	} else {
		random = referenceCodeRandom{legacy.NewFrameworkRandom(seed)}
	}
	result = legacy.Text{}
	for i := int32(0); i < count; i++ {
		if wapNullModelReference(random) {
			return nil, legacy.ErrCLRNullString
		}
		n := referencePageModeMust(random.NextInt32())
		result = append(result, uint16(48+uint16(n%10)))
	}
	return result, nil
}
