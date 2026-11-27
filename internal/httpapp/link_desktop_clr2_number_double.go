package httpapp

import (
	"encoding/binary"
	"math"
	"math/bits"
)

const (
	linkDesktopCLR2NumberSignMask = uint64(0x8000000000000000)
	linkDesktopCLR2NumberInfinity = uint64(0x7ff0000000000000)
	linkDesktopCLR2NumberFraction = uint64(0x000fffffffffffff)
)

// Actual CLR2 PE data: RVA14820..14910 and RVA14910..1491F.
var linkDesktopCLR2NumberLowPower = [...]uint64{
	0xa000000000000000, 0xc800000000000000, 0xfa00000000000000,
	0x9c40000000000000, 0xc350000000000000, 0xf424000000000000,
	0x9896800000000000, 0xbebc200000000000, 0xee6b280000000000,
	0x9502f90000000000, 0xba43b74000000000, 0xe8d4a51000000000,
	0x9184e72a00000000, 0xb5e620f480000000, 0xe35fa931a0000000,
	0xcccccccccccccccd, 0xa3d70a3d70a3d70b, 0x83126e978d4fdf3c,
	0xd1b71758e219652e, 0xa7c5ac471b478425, 0x8637bd05af6c69b7,
	0xd6bf94d5e57a42be, 0xabcc77118461ceff, 0x89705f4136b4a599,
	0xdbe6fecebdedd5c2, 0xafebff0bcb24ab02, 0x8cbccc096f5088cf,
	0xe12e13424bb40e18, 0xb424dc35095cd813, 0x901d7cf73ab0acdc,
}

var linkDesktopCLR2NumberLowExponent = [...]int8{
	4, 7, 10, 14, 17, 20, 24, 27, 30, 34, 37, 40, 44, 47, 50,
}

// Actual CLR2 PE data: RVA14920..14A70 and RVA14A70..14A9A.
var linkDesktopCLR2NumberHighPower = [...]uint64{
	0x8e1bc9bf04000000, 0x9dc5ada82b70b59e, 0xaf298d050e4395d6,
	0xc2781f49ffcfa6d4, 0xd7e77a8f87daf7fa, 0xefb3ab16c59b14a0,
	0x850fadc09923329c, 0x93ba47c980e98cde, 0xa402b9c5a8d3a6e6,
	0xb616a12b7fe617a8, 0xca28a291859bbf90, 0xe070f78d39275566,
	0xf92e0c3537826140, 0x8a5296ffe33cc92c, 0x9991a6f3d6bf1762,
	0xaa7eebfb9df9de8a, 0xbd49d14aa79dbc7e, 0xd226fc195c6a2f88,
	0xe950df20247c83f8, 0x81842f29f2cce373, 0x8fcac257558ee4e2,
	0xe69594bec44de160, 0xcfb11ead453994c3, 0xbb127c53b17ec165,
	0xa87fea27a539e9b3, 0x97c560ba6b0919b5, 0x88b402f7fd7553ab,
	0xf64335bcf065d3a0, 0xddd0467c64bce4c4, 0xc7caba6e7c5382ed,
	0xb3f4e093db73a0b7, 0xa21727db38cb0053, 0x91ff83775423cc29,
	0x8380dea93da4bc82, 0xece53cec4a314f00, 0xd5605fcdcf32e217,
	0xc0314325637a1978, 0xad1c8eab5ee43ba2, 0x9becce62836ac5b0,
	0x8c71dcd9ba0b495c, 0xfd00b89747823938, 0xe3e27a444d8d991a,
}

var linkDesktopCLR2NumberHighExponent = [...]int16{
	54, 107, 160, 213, 266, 319, 373, 426, 479, 532, 585,
	638, 691, 745, 798, 851, 904, 957, 1010, 1064, 1117,
}

// Leaf2EF254 truncates each cross-product before addition; Mul64's high
// limb would incorrectly carry discarded terms into this approximate product.
func linkDesktopCLR2NumberLossyMultiply(x, y uint64, exponent *int32) uint64 {
	xhi, yhi := x>>32, y>>32
	xlo, ylo := uint64(uint32(x)), uint64(uint32(y))
	product := (xlo * yhi) >> 32
	product += (ylo * xhi) >> 32
	product += xhi * yhi
	if product&linkDesktopCLR2NumberSignMask == 0 {
		product <<= 1
		*exponent -= 1
	}
	return product
}

func linkDesktopCLR2NumberDoubleBits(raw [114]byte) (uint64, error) {
	var digits [51]uint16
	length := -1
	for i := range digits {
		char := binary.LittleEndian.Uint16(raw[12+i*2 : 14+i*2])
		if char == 0 {
			length = i
			break
		}
		if char < '0' || char > '9' {
			return 0, linkDesktopStateObjectPending("CLR2 NumberToDouble requires a validated digit buffer")
		}
		digits[i] = char
	}
	if length < 0 {
		return 0, linkDesktopStateObjectPending("CLR2 NumberToDouble requires a terminated managed NUMBER buffer")
	}
	negative := binary.LittleEndian.Uint32(raw[8:12]) != 0
	withSign := func(value uint64) uint64 {
		if negative {
			value |= linkDesktopCLR2NumberSignMask
		}
		return value
	}
	start := 0
	for start < length && digits[start] == '0' {
		start++
	}
	if start == length {
		return withSign(0), nil
	}
	remaining := length - start
	firstCount := min(remaining, 9)
	first := uint32(0)
	for _, digit := range digits[start : start+firstCount] {
		first = first*10 + uint32(digit-'0')
	}
	remaining -= firstCount
	mantissa := uint64(first)
	if remaining > 0 {
		secondCount := min(remaining, 9)
		second := uint32(0)
		for _, digit := range digits[start+firstCount : start+firstCount+secondCount] {
			second = second*10 + uint32(digit-'0')
		}
		remaining -= secondCount
		// MOV AL retains upper EAX bits, but SHR masks its count to six bits.
		shift := uint32(64-int32(linkDesktopCLR2NumberLowExponent[secondCount-1])) & 63
		power := uint32(linkDesktopCLR2NumberLowPower[secondCount-1] >> shift)
		mantissa = uint64(power)*mantissa + uint64(second)
	}
	// Precision is not read. Keep the original length across leading-zero
	// skipping and the native wrapping Int32 scale arithmetic across truncation.
	scale := int32(binary.LittleEndian.Uint32(raw[4:8]))
	scale -= int32(length)
	scale += int32(remaining)
	if scale == -2147483648 {
		return 0, linkDesktopStateObjectPending("CLR2 NumberToDouble unsafe wrapped absolute scale")
	}
	absScale := scale
	if absScale < 0 {
		absScale = -absScale
	}
	if absScale >= 352 {
		if scale > 0 {
			return withSign(linkDesktopCLR2NumberInfinity), nil
		}
		return withSign(0), nil
	}
	// The original conditional shifts32/16/8/4/2/1 produce this same
	// bit-length and normalized UInt64 for the nonzero validated mantissa.
	exponent := int32(bits.Len64(mantissa))
	mantissa <<= uint(64 - exponent)
	if low := int(absScale & 15); low != 0 {
		adjustment := int32(linkDesktopCLR2NumberLowExponent[low-1])
		index := low - 1
		if scale < 0 {
			adjustment = 1 - adjustment
			index += 15
		}
		exponent += adjustment
		mantissa = linkDesktopCLR2NumberLossyMultiply(mantissa, linkDesktopCLR2NumberLowPower[index], &exponent)
	}
	if high := int(absScale >> 4); high != 0 {
		adjustment := int32(linkDesktopCLR2NumberHighExponent[high-1])
		index := high - 1
		if scale < 0 {
			adjustment = 1 - adjustment
			index += 21
		}
		exponent += adjustment
		mantissa = linkDesktopCLR2NumberLossyMultiply(mantissa, linkDesktopCLR2NumberHighPower[index], &exponent)
	}
	if mantissa&(1<<10) != 0 {
		rounded := mantissa + 0x3ff + ((mantissa >> 11) & 1)
		if rounded < mantissa {
			rounded = (rounded >> 1) | linkDesktopCLR2NumberSignMask
			exponent++
		}
		mantissa = rounded
	}
	exponent += 1022
	mantissa >>= 11
	switch {
	case exponent <= -52:
		mantissa = 0
	case exponent <= 0:
		// The cold path truncates after the earlier53-bit rounding; it
		// does not round the remaining subnormal bits a second time.
		mantissa >>= uint(1 - exponent)
	case exponent >= 2047:
		mantissa = linkDesktopCLR2NumberInfinity
	default:
		mantissa = (mantissa & linkDesktopCLR2NumberFraction) + (uint64(exponent) << 52)
	}
	return withSign(mantissa), nil
}

func linkDesktopCLR2NumberBufferToDouble(raw [114]byte, output *float64) (bool, error) {
	value, err := linkDesktopCLR2NumberDoubleBits(raw)
	if err != nil {
		return false, err
	}
	if (value>>52)&0x7ff == 0x7ff {
		return false, nil
	}
	if value&^linkDesktopCLR2NumberSignMask == 0 {
		value = 0
	}
	if output == nil {
		return false, linkDesktopStateFailure("NullReferenceException", "NumberBufferToDouble output address")
	}
	*output = math.Float64frombits(value)
	return true, nil
}

func linkDesktopCLR2NumberDoubleValue(raw [114]byte) (float64, bool, error) {
	var value float64
	converted, err := linkDesktopCLR2NumberBufferToDouble(raw, &value)
	return value, converted, err
}
