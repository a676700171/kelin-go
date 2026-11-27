package httpapp

import (
	"encoding/binary"
	"math"
	"slices"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

// This is the exact Float (167), parseDecimal=false path reached by
// SingleConverter.FromString(String,NumberFormatInfo), not a general parser.
type linkDesktopSingleNumberBuffer struct {
	Precision int32
	Scale     int32
	Negative  bool
	Digits    [51]uint16
}

func (b *linkDesktopSingleNumberBuffer) packForNative() [114]byte {
	var raw [114]byte
	binary.LittleEndian.PutUint32(raw[0:4], uint32(b.Precision))
	binary.LittleEndian.PutUint32(raw[4:8], uint32(b.Scale))
	if b.Negative {
		binary.LittleEndian.PutUint32(raw[8:12], 1)
	}
	for i, char := range b.Digits {
		binary.LittleEndian.PutUint16(raw[12+i*2:14+i*2], char)
	}
	return raw
}

// Callbacks read the same resolved NumberFormatInfo object. They are not
// culture constants; getters and repeated direct field reads remain distinct.
type linkDesktopSingleNumberFormat struct {
	NumberDecimalSeparator func() (legacy.Text, error)
	NumberGroupSeparator   func() (legacy.Text, error)
	ReadTextField          func(string) (legacy.Text, error)
	ReadInt32Field         func(string) (int32, error)
	PositiveInfinitySymbol func() (legacy.Text, error)
	NegativeInfinitySymbol func() (legacy.Text, error)
	NaNSymbol              func() (legacy.Text, error)
}

func (n *linkDesktopSingleNumberFormat) textField(name string) (legacy.Text, error) {
	if n == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "NumberFormatInfo."+name)
	}
	if n.ReadTextField == nil {
		return nil, linkDesktopStateObjectPending("NumberFormatInfo field " + name)
	}
	return n.ReadTextField(name)
}

func linkDesktopSingleNumberChar(text legacy.Text, index int) uint16 {
	if index >= len(text) {
		return 0
	}
	return text[index]
}

func linkDesktopSingleNumberWhite(char uint16) bool {
	return char == 0x20 || (char >= 9 && char <= 13)
}

// Pointer MatchChars stops at the pattern's first NUL. Only an expected NBSP
// accepts input SPACE; the reverse match is not accepted.
func linkDesktopSingleNumberMatch(text legacy.Text, index int, pattern legacy.Text) (int, bool, error) {
	if pattern == nil {
		return index, false, linkDesktopStateFailure("NullReferenceException", "Number.MatchChars pattern pointer")
	}
	if len(pattern) == 0 || pattern[0] == 0 {
		return index, false, nil
	}
	for _, expected := range pattern {
		if expected == 0 {
			break
		}
		actual := linkDesktopSingleNumberChar(text, index)
		if actual != expected && !(expected == 0xa0 && actual == 0x20) {
			return index, false, nil
		}
		index++
	}
	return index, true, nil
}

func linkDesktopSingleNumberSign(text legacy.Text, index int, n *linkDesktopSingleNumberFormat, name string) (int, bool, error) {
	pattern, err := n.textField(name)
	if err != nil {
		return index, false, err
	}
	return linkDesktopSingleNumberMatch(text, index, pattern)
}

func linkDesktopSingleParseFloat167Number(b *linkDesktopSingleNumberBuffer, text legacy.Text, n *linkDesktopSingleNumberFormat) (int, bool, error) {
	if b == nil {
		return 0, false, linkDesktopStateFailure("NullReferenceException", "NumberBuffer address")
	}
	b.Scale, b.Negative = 0, false
	if n == nil {
		return 0, false, linkDesktopStateFailure("NullReferenceException", "NumberFormatInfo.get_NumberDecimalSeparator")
	}
	if n.NumberDecimalSeparator == nil {
		return 0, false, linkDesktopStateObjectPending("NumberFormatInfo.get_NumberDecimalSeparator")
	}
	decimal, err := n.NumberDecimalSeparator()
	if err != nil {
		return 0, false, err
	}
	// The group getter still executes, even though 167 has no AllowThousands.
	if n.NumberGroupSeparator == nil {
		return 0, false, linkDesktopStateObjectPending("NumberFormatInfo.get_NumberGroupSeparator")
	}
	if _, err = n.NumberGroupSeparator(); err != nil {
		return 0, false, err
	}
	index, state := 0, uint32(0)
	for {
		char := linkDesktopSingleNumberChar(text, index)
		white := linkDesktopSingleNumberWhite(char)
		if white && state&1 != 0 {
			if n.ReadInt32Field == nil {
				return 0, false, linkDesktopStateObjectPending("NumberFormatInfo.numberNegativePattern")
			}
			pattern, err := n.ReadInt32Field("numberNegativePattern")
			if err != nil {
				return 0, false, err
			}
			white = pattern == 2
		}
		if white {
			index++
			continue
		}
		if state&1 == 0 {
			end, matched, err := linkDesktopSingleNumberSign(text, index, n, "positiveSign")
			if err != nil {
				return 0, false, err
			}
			if matched {
				index, state = end, state|1
				continue
			}
			end, matched, err = linkDesktopSingleNumberSign(text, index, n, "negativeSign")
			if err != nil {
				return 0, false, err
			}
			if matched {
				index, state, b.Negative = end, state|1, true
				continue
			}
		}
		break
	}
	stored, lastNonzero := 0, 0
	for {
		char := linkDesktopSingleNumberChar(text, index)
		if char >= '0' && char <= '9' {
			state |= 4
			if char != '0' || state&8 != 0 {
				if stored < 50 {
					b.Digits[stored] = char
					stored++
					if char != '0' {
						lastNonzero = stored
					}
				}
				if state&16 == 0 {
					b.Scale++
				}
				state |= 8
			} else if state&16 != 0 {
				b.Scale--
			}
			index++
			continue
		}
		if state&16 == 0 {
			end, matched, err := linkDesktopSingleNumberMatch(text, index, decimal)
			if err != nil {
				return 0, false, err
			}
			if matched {
				index, state = end, state|16
				continue
			}
		}
		break
	}
	b.Precision = int32(lastNonzero)
	b.Digits[lastNonzero] = 0
	if state&4 == 0 {
		return index, false, nil
	}
	if char := linkDesktopSingleNumberChar(text, index); char == 'E' || char == 'e' {
		start := index
		index++
		negative := false
		end, matched, err := linkDesktopSingleNumberSign(text, index, n, "positiveSign")
		if err != nil {
			return 0, false, err
		}
		if matched {
			index = end
		} else {
			end, matched, err = linkDesktopSingleNumberSign(text, index, n, "negativeSign")
			if err != nil {
				return 0, false, err
			}
			if matched {
				index, negative = end, true
			}
		}
		char := linkDesktopSingleNumberChar(text, index)
		if char < '0' || char > '9' {
			index = start
		} else {
			exponent := int32(0)
			for char >= '0' && char <= '9' {
				exponent = exponent*10 + int32(char-'0')
				index++
				char = linkDesktopSingleNumberChar(text, index)
				if exponent > 1000 {
					exponent = 9999
					for char >= '0' && char <= '9' {
						index++
						char = linkDesktopSingleNumberChar(text, index)
					}
					break
				}
			}
			if negative {
				exponent = -exponent
			}
			b.Scale += exponent
		}
	}
	for linkDesktopSingleNumberWhite(linkDesktopSingleNumberChar(text, index)) {
		index++
	}
	if state&8 == 0 {
		b.Scale = 0
		if state&16 == 0 {
			b.Negative = false
		}
	}
	return index, true, nil
}

// Number.StringToNumber's TrailingZeros means UTF16 NULs, not digit '0'.
func linkDesktopSingleNumberTrailingZeros(text legacy.Text, index int) bool {
	for ; index < len(text); index++ {
		if text[index] != 0 {
			return false
		}
	}
	return true
}

type linkDesktopSingleFloat167Runtime struct {
	NumberBufferToDouble func([114]byte) (float64, bool, error)
	NewArgumentNull      func(legacy.Text) error
	ResourceString       func(string) (legacy.Text, error)
	NewFormatException   func(legacy.Text) error
	NewOverflowException func(legacy.Text) error
	IsFormatException    func(error) (bool, error)
}

func (p linkDesktopSingleFloat167Runtime) failure(key string, constructor func(legacy.Text) error) error {
	if p.ResourceString == nil {
		return linkDesktopStateObjectPending("Environment.GetResourceString: " + key)
	}
	message, err := p.ResourceString(key)
	if err != nil {
		return err
	}
	if constructor == nil {
		return linkDesktopStateObjectPending("Single numeric exception constructor: " + key)
	}
	if err := constructor(message); err != nil {
		return err
	}
	return linkDesktopStateObjectPending("Single numeric exception constructor returned null")
}

// System.Number.ParseSingle converts its native NUMBER to DOUBLE, then
// conv.r4. Direct correctly-rounded decimal->float32 is a different pipeline.
func (p linkDesktopSingleFloat167Runtime) number(text legacy.Text, n *linkDesktopSingleNumberFormat) (float32, error) {
	if text == nil {
		if p.NewArgumentNull == nil {
			return 0, linkDesktopStateObjectPending("ArgumentNullException(String)")
		}
		if err := p.NewArgumentNull(legacy.TextFromString("String")); err != nil {
			return 0, err
		}
		return 0, linkDesktopStateObjectPending("ArgumentNullException constructor returned null")
	}
	var buffer linkDesktopSingleNumberBuffer
	index, parsed, err := linkDesktopSingleParseFloat167Number(&buffer, text, n)
	if err != nil {
		return 0, err
	}
	if !parsed || (index < len(text) && !linkDesktopSingleNumberTrailingZeros(text, index)) {
		return 0, p.failure("Format_InvalidString", p.NewFormatException)
	}
	if p.NumberBufferToDouble == nil {
		return 0, linkDesktopStateObjectPending("CLR2 NumberBufferToDouble InternalCall")
	}
	double, converted, err := p.NumberBufferToDouble(buffer.packForNative())
	if err != nil {
		return 0, err
	}
	if !converted {
		return 0, p.failure("Overflow_Single", p.NewOverflowException)
	}
	single := float32(double)
	if math.Float32bits(single)&0x7fffffff == 0x7f800000 {
		return 0, p.failure("Overflow_Single", p.NewOverflowException)
	}
	return single, nil
}

// Private Single.Parse catches FormatException from Number.ParseSingle only.
// Symbol fallback trims with CLR2's table and rethrows the original error if
// no ordinal symbol matches; overflow and missing runtime providers bypass it.
func (p linkDesktopSingleFloat167Runtime) parse(text legacy.Text, n *linkDesktopSingleNumberFormat) (float32, error) {
	single, original := p.number(text, n)
	if original == nil || !linkDesktopUnitInputCatchObject(original) {
		return single, original
	}
	if p.IsFormatException == nil {
		return 0, linkDesktopStateObjectPending("Single.Parse FormatException type predicate")
	}
	isFormat, err := p.IsFormatException(original)
	if err != nil {
		return 0, err
	}
	if !isFormat {
		return 0, original
	}
	trimmed, err := render.LinkDesktopRendererCLR2Trim(text)
	if err != nil {
		return 0, err
	}
	if n == nil {
		return 0, linkDesktopStateFailure("NullReferenceException", "NumberFormatInfo.get_PositiveInfinitySymbol")
	}
	for _, symbol := range []struct {
		Name string
		Read func() (legacy.Text, error)
		Bits uint32
	}{
		{"PositiveInfinitySymbol", n.PositiveInfinitySymbol, 0x7f800000},
		{"NegativeInfinitySymbol", n.NegativeInfinitySymbol, 0xff800000},
		{"NaNSymbol", n.NaNSymbol, 0xffc00000},
	} {
		if symbol.Read == nil {
			return 0, linkDesktopStateObjectPending("NumberFormatInfo.get_" + symbol.Name)
		}
		value, err := symbol.Read()
		if err != nil {
			return 0, err
		}
		if trimmed == nil {
			return 0, linkDesktopStateFailure("NullReferenceException", "Single symbol String.Equals receiver")
		}
		if value != nil && slices.Equal(trimmed, value) {
			return math.Float32frombits(symbol.Bits), nil
		}
	}
	return 0, original
}
