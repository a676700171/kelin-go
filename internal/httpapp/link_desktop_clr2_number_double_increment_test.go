package httpapp

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"os"
	"strconv"
	"strings"
	"testing"
)

const clr2NumberDoubleNewNativePath = `D:\kelin-go-runtime\link-desktop-single-float167-native-2d9efa483f244a41adbf068c0ef460e6\native.json`
const clr2NumberDoubleNewMetadataPath = `D:\kelin-go-runtime\link-desktop-number-callee-targets-9479e39515f24a448900c73268ac2156\result.json`
const clr2NumberDoubleNewHighPath = `D:\kelin-go-runtime\link-desktop-number-high-power-79462eaaa7cd4749b6397fb1673ab198\result.json`
const clr2NumberDoubleNewHighAuditPath = `D:\kelin-go-runtime\link-desktop-number-high-power-79462eaaa7cd4749b6397fb1673ab198\root-saved-current-audit.json`

// Saved native outputs are evidence only. This new test calls the concrete
// provider; no callback performs a fixture lookup and no old Test is replayed.
type clr2NumberDoubleNewNativeObservation struct {
	Status     string  `json:"status"`
	Precision  *int32  `json:"precision"`
	Scale      *int32  `json:"scale"`
	Sign       *bool   `json:"sign"`
	Digits     *string `json:"digits_utf16_hex"`
	Terminator *int    `json:"terminator"`
	Converted  *bool   `json:"converted"`
	DoubleBits string  `json:"double_bits_hex"`
	Reason     string  `json:"reason"`
}

type clr2NumberDoubleNewNativeDocument struct {
	Source         string `json:"source_kind"`
	Runtime        string `json:"runtime"`
	PointerBytes   int    `json:"pointer_bytes"`
	Style          int    `json:"style"`
	ParseDecimal   bool   `json:"parse_decimal"`
	StorageBytes   int    `json:"scratch_storage_bytes"`
	Count          int    `json:"vector_count"`
	BoundaryFailed bool   `json:"reflection_boundary_failed"`
	Vectors        []struct {
		Name       string                               `json:"name"`
		BufferNode string                               `json:"buffer_node"`
		NativeNode string                               `json:"native_node"`
		Buffer     clr2NumberDoubleNewNativeObservation `json:"buffer"`
		Native     clr2NumberDoubleNewNativeObservation `json:"native_double"`
	} `json:"vectors"`
}

func clr2NumberDoubleNewPinnedJSON(t *testing.T, path, expected string, output any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != expected {
		t.Fatalf("sealed new numeric evidence changed: %s, SHA %s", path, got)
	}
	if err := json.Unmarshal(raw, output); err != nil {
		t.Fatal(err)
	}
}

func clr2NumberDoubleNewHex(t *testing.T, value string, width int) uint64 {
	t.Helper()
	if len(value) != width || strings.ToUpper(value) != value {
		t.Fatalf("noncanonical numeric hex %q", value)
	}
	n, err := strconv.ParseUint(value, 16, width*4)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func clr2NumberDoubleNewRaw(t *testing.T, digits string, scale, sign, precision int32) [114]byte {
	t.Helper()
	if len(digits) > 50 {
		t.Fatal("handcrafted valid NUMBER exceeds fifty digits")
	}
	var raw [114]byte
	binary.LittleEndian.PutUint32(raw[:4], uint32(precision))
	binary.LittleEndian.PutUint32(raw[4:8], uint32(scale))
	binary.LittleEndian.PutUint32(raw[8:12], uint32(sign))
	for index, digit := range []byte(digits) {
		if digit < '0' || digit > '9' {
			t.Fatal("invalid handcrafted digit")
		}
		binary.LittleEndian.PutUint16(raw[12+index*2:14+index*2], uint16(digit))
	}
	return raw
}

func TestLinkDesktopCLR2NumberDoubleNewSavedBuffers(t *testing.T) {
	var doc clr2NumberDoubleNewNativeDocument
	clr2NumberDoubleNewPinnedJSON(t, clr2NumberDoubleNewNativePath, "D33BB965B8F4CF2141253B40CAA493DAD981DDDC71E978CA5EA63B54C9EFB70C", &doc)
	if doc.Source != "new CLR2 Float167 numeric vectors only; no old Page/Unit/Main replay" ||
		doc.Runtime != "2.0.50727.9179" || doc.PointerBytes != 8 || doc.Style != 167 ||
		doc.ParseDecimal || doc.StorageBytes != 114 || doc.Count != 24 || len(doc.Vectors) != 24 || doc.BoundaryFailed {
		t.Fatal("sealed native vector scope differs")
	}
	converted, observed, rejected := 0, 0, 0
	for _, vector := range doc.Vectors {
		if vector.BufferNode != vector.Name+":string_to_number" || vector.NativeNode != vector.Name+":number_buffer_to_double" {
			t.Fatal("native node identity differs")
		}
		if vector.Buffer.Status != "ok" {
			if vector.Buffer.Status != "error" || vector.Native.Status != "skipped" || vector.Native.Reason != "no_successful_number_buffer" {
				t.Fatal("unobserved buffer incorrectly claimed as a native result")
			}
			continue
		}
		observed++
		t.Run(vector.Name, func(t *testing.T) {
			b, n := vector.Buffer, vector.Native
			if b.Precision == nil || b.Scale == nil || b.Sign == nil || b.Digits == nil || b.Terminator == nil || *b.Terminator != 0 ||
				*b.Precision < 0 || *b.Precision > 50 || len(*b.Digits) != int(*b.Precision)*4 ||
				n.Status != "ok" || n.Converted == nil {
				t.Fatal("native buffer/conversion incomplete")
			}
			var raw [114]byte
			binary.LittleEndian.PutUint32(raw[:4], uint32(*b.Precision))
			binary.LittleEndian.PutUint32(raw[4:8], uint32(*b.Scale))
			if *b.Sign {
				binary.LittleEndian.PutUint32(raw[8:12], 1)
			}
			for index := 0; index < int(*b.Precision); index++ {
				unit := clr2NumberDoubleNewHex(t, (*b.Digits)[index*4:index*4+4], 4)
				binary.LittleEndian.PutUint16(raw[12+index*2:14+index*2], uint16(unit))
			}
			const sentinel = uint64(0x40123456789ABCDE)
			output := math.Float64frombits(sentinel)
			ok, err := linkDesktopCLR2NumberBufferToDouble(raw, &output)
			if err != nil || ok != *n.Converted {
				t.Fatalf("conversion status %v/%v, expected %v", ok, err, *n.Converted)
			}
			want := clr2NumberDoubleNewHex(t, n.DoubleBits, 16)
			if ok {
				converted++
				if math.Float64bits(output) != want {
					t.Fatalf("native DOUBLE %016X, want %016X", math.Float64bits(output), want)
				}
			} else {
				rejected++
				if math.Float64bits(output) != sentinel {
					t.Fatal("failed wrapper wrote its caller's output")
				}
			}
			value, valueOK, valueErr := linkDesktopCLR2NumberDoubleValue(raw)
			if valueErr != nil || valueOK != ok || (ok && math.Float64bits(value) != want) || (!ok && math.Float64bits(value) != 0) {
				t.Fatalf("concrete Float167-compatible callback differs: %016X/%v/%v", math.Float64bits(value), valueOK, valueErr)
			}
		})
	}
	if observed != 14 || converted != 13 || rejected != 1 {
		t.Fatalf("observed native membership %d/%d/%d", observed, converted, rejected)
	}
}

func TestLinkDesktopCLR2NumberDoubleNewDigitSemantics(t *testing.T) {
	// These are handcrafted CFG cases, not additional original runtime captures.
	for _, pair := range []struct {
		name, left, right     string
		leftScale, rightScale int32
	}{
		{"leading_zero_keeps_original_length", "00012345", "12345", 8, 5},
		{"later_digits_have_no_sticky_bit", "123456789123456789999999999999", "123456789123456789", 18, 18},
		{"tail_changes_ignored", "123456789123456789000000000001", "123456789123456789999999999999", 18, 18},
	} {
		t.Run(pair.name, func(t *testing.T) {
			left := clr2NumberDoubleNewRaw(t, pair.left, pair.leftScale, 0, -2147483648)
			right := clr2NumberDoubleNewRaw(t, pair.right, pair.rightScale, 0, 0)
			a, aOK, aErr := linkDesktopCLR2NumberDoubleValue(left)
			b, bOK, bErr := linkDesktopCLR2NumberDoubleValue(right)
			if aErr != nil || bErr != nil || !aOK || !bOK || math.Float64bits(a) != math.Float64bits(b) {
				t.Fatalf("exact digit/precision relation differs: %016X/%v/%v versus %016X/%v/%v", math.Float64bits(a), aOK, aErr, math.Float64bits(b), bOK, bErr)
			}
		})
	}
	for _, digits := range []string{"", "0", "00000000000000000000000000000000000000000000000000"} {
		raw := clr2NumberDoubleNewRaw(t, digits, -2147483648, 7, -99)
		internal, err := linkDesktopCLR2NumberDoubleBits(raw)
		if err != nil || internal != 0x8000000000000000 {
			t.Fatalf("all-zero internal sign/scale ordering %016X/%v", internal, err)
		}
		value, ok, err := linkDesktopCLR2NumberDoubleValue(raw)
		if err != nil || !ok || math.Float64bits(value) != 0 {
			t.Fatal("wrapper must canonicalize exact negative zero")
		}
	}
	raw := clr2NumberDoubleNewRaw(t, "125", 2, -7, 99)
	value, ok, err := linkDesktopCLR2NumberDoubleValue(raw)
	if err != nil || !ok || math.Float64bits(value) != 0xC029000000000000 {
		t.Fatalf("sign is Int32 nonzero, not Boolean one: %016X/%v/%v", math.Float64bits(value), ok, err)
	}
	// The original scan stops at its first NUL and ignores the unused tail.
	binary.LittleEndian.PutUint16(raw[112:114], uint16('!'))
	value, ok, err = linkDesktopCLR2NumberDoubleValue(raw)
	if err != nil || !ok || math.Float64bits(value) != 0xC029000000000000 {
		t.Fatal("unused buffer tail must not become a digit validation error")
	}
}

type clr2NumberDoubleNewTables struct {
	Low          [30]uint64
	LowExponent  [15]int32
	High         [42]uint64
	HighExponent [21]int32
}

func clr2NumberDoubleNewTablesLoad(t *testing.T) clr2NumberDoubleNewTables {
	t.Helper()
	var low struct {
		Complete bool `json:"complete"`
		Failure  any  `json:"failure"`
		Identity struct {
			Tables struct {
				Power struct {
					Hex    string   `json:"raw_hex"`
					SHA    string   `json:"sha256"`
					Values []string `json:"values_u64_hex"`
				} `json:"power30"`
				Exponent struct {
					Hex    string  `json:"raw_hex"`
					SHA    string  `json:"sha256"`
					Values []int32 `json:"values_u8"`
				} `json:"exponent15"`
			} `json:"primary_tables"`
		} `json:"identity"`
	}
	var high struct {
		Complete bool `json:"complete"`
		Failure  any  `json:"failure"`
		Identity struct {
			Bytes  int `json:"new_data_bytes"`
			Bodies int `json:"new_code_bodies_read"`
			Tables []struct {
				Name      string        `json:"name"`
				RVA       int           `json:"rva"`
				End       int           `json:"end_rva"`
				Hex       string        `json:"raw_hex"`
				SHA       string        `json:"sha256"`
				Values    []json.Number `json:"values"`
				HexValues []string      `json:"values_u64_hex"`
			} `json:"tables"`
		} `json:"identity"`
	}
	var audit struct {
		Verified  bool `json:"saved_current_verified"`
		Success   bool `json:"successful_scope"`
		Failure   any  `json:"failure"`
		Inputs    int  `json:"input_count"`
		Artifacts int  `json:"artifact_count"`
	}
	clr2NumberDoubleNewPinnedJSON(t, clr2NumberDoubleNewMetadataPath, "DE427EE1290552D55EA3079ACB524350CF4CFD2F5E59F8A21D3A4CD24D3F590B", &low)
	clr2NumberDoubleNewPinnedJSON(t, clr2NumberDoubleNewHighPath, "9CE33D7C8E4FABD8EE7272B82B427F93867C42745E591F5B00DB481658D1A015", &high)
	clr2NumberDoubleNewPinnedJSON(t, clr2NumberDoubleNewHighAuditPath, "EE61B152D0608BF65A85E077B901A92A188EB5C43791861DCD2E693C14E58BBD", &audit)
	if !low.Complete || low.Failure != nil || !high.Complete || high.Failure != nil || high.Identity.Bytes != 378 || high.Identity.Bodies != 0 ||
		!audit.Verified || !audit.Success || audit.Failure != nil || audit.Inputs != 82 || audit.Artifacts != 1 || len(high.Identity.Tables) != 2 {
		t.Fatal("closed table evidence frontier differs")
	}
	decode := func(value, expected string, count int) []byte {
		raw, err := hex.DecodeString(value)
		if err != nil || len(raw) != count || fmt.Sprintf("%X", sha256.Sum256(raw)) != expected {
			t.Fatal("actual table byte identity differs")
		}
		return raw
	}
	var result clr2NumberDoubleNewTables
	lp := low.Identity.Tables.Power
	if lp.SHA != "F0CF66F9B123DCEBB39C38C5D8E4821D4E94DB593889C506BCA0827036F1B7EB" || len(lp.Values) != 30 {
		t.Fatal("low power membership differs")
	}
	raw := decode(lp.Hex, lp.SHA, 240)
	for i := range result.Low {
		result.Low[i] = binary.LittleEndian.Uint64(raw[i*8 : i*8+8])
		if result.Low[i] != clr2NumberDoubleNewHex(t, lp.Values[i], 16) {
			t.Fatal("low power bytes/value differ")
		}
	}
	le := low.Identity.Tables.Exponent
	if le.SHA != "96E3FDE919EC36694EFBEC22FEF80F84EE640CC5E46CED07C3E65AC04607C7D6" || len(le.Values) != 15 {
		t.Fatal("low exponent membership differs")
	}
	raw = decode(le.Hex, le.SHA, 15)
	for i := range result.LowExponent {
		result.LowExponent[i] = int32(int8(raw[i]))
		if result.LowExponent[i] != le.Values[i] {
			t.Fatal("low signed exponent bytes/value differ")
		}
	}
	hp, he := high.Identity.Tables[0], high.Identity.Tables[1]
	if hp.Name != "high_power42" || hp.RVA != 0x14920 || hp.End != 0x14A70 || hp.SHA != "93B42898102ACB2421875C45676880B8A07390D8DF0E1EE85C5D1AA26964B0C6" || len(hp.HexValues) != 42 || len(hp.Values) != 42 ||
		he.Name != "high_exponent21" || he.RVA != 0x14A70 || he.End != 0x14A9A || he.SHA != "5292FD0A8E62FCCBE41F34EFE7575D097990A66FE23B3507971C5BF272A4362E" || len(he.Values) != 21 {
		t.Fatal("high table membership/range differs")
	}
	raw = decode(hp.Hex, hp.SHA, 336)
	for i := range result.High {
		result.High[i] = binary.LittleEndian.Uint64(raw[i*8 : i*8+8])
		decimal, err := strconv.ParseUint(string(hp.Values[i]), 10, 64)
		if err != nil || result.High[i] != decimal || result.High[i] != clr2NumberDoubleNewHex(t, hp.HexValues[i], 16) {
			t.Fatal("high power bytes/value differ")
		}
	}
	raw = decode(he.Hex, he.SHA, 42)
	for i := range result.HighExponent {
		result.HighExponent[i] = int32(int16(binary.LittleEndian.Uint16(raw[i*2 : i*2+2])))
		decimal, err := he.Values[i].Int64()
		if err != nil || int64(result.HighExponent[i]) != decimal {
			t.Fatal("high signed exponent bytes/value differ")
		}
	}
	return result
}

// Handcrafted cases use an independently structured integer CFG specification
// and the sealed actual tables. They are not new native oracle observations.
func clr2NumberDoubleNewSpecMultiply(x, y uint64, exponent *int32) uint64 {
	a := (uint64(uint32(x)) * (y >> 32)) >> 32
	b := (uint64(uint32(y)) * (x >> 32)) >> 32
	result := a + b + (x>>32)*(y>>32)
	if result>>63 == 0 {
		result <<= 1
		*exponent = *exponent - 1
	}
	return result
}

func clr2NumberDoubleNewSpecBits(mantissa uint64, decimalExponent int32, negative bool, tables clr2NumberDoubleNewTables) uint64 {
	const sign = uint64(0x8000000000000000)
	const infinity = uint64(0x7FF0000000000000)
	var packed uint64
	if mantissa != 0 {
		absolute := decimalExponent
		if absolute < 0 {
			absolute = -absolute
		}
		if absolute >= 352 {
			if decimalExponent > 0 {
				packed = infinity
			}
		} else {
			exponent := int32(64)
			for mantissa&sign == 0 {
				mantissa <<= 1
				exponent--
			}
			low, high := absolute%16, absolute/16
			if low != 0 {
				e := tables.LowExponent[low-1]
				index := low - 1
				if decimalExponent < 0 {
					e = 1 - e
					index += 15
				}
				exponent += e
				mantissa = clr2NumberDoubleNewSpecMultiply(mantissa, tables.Low[index], &exponent)
			}
			if high != 0 {
				e := tables.HighExponent[high-1]
				index := high - 1
				if decimalExponent < 0 {
					e = 1 - e
					index += 21
				}
				exponent += e
				mantissa = clr2NumberDoubleNewSpecMultiply(mantissa, tables.High[index], &exponent)
			}
			if mantissa&(1<<10) != 0 {
				rounded := mantissa + 1023 + ((mantissa >> 11) & 1)
				if rounded < mantissa {
					rounded = rounded>>1 | sign
					exponent++
				}
				mantissa = rounded
			}
			biased, significand := exponent+1022, mantissa>>11
			switch {
			case biased <= -52:
				packed = 0
			case biased <= 0:
				packed = significand >> uint32(1-biased)
			case biased >= 2047:
				packed = infinity
			default:
				packed = (uint64(biased) << 52) | (significand & 0x000FFFFFFFFFFFFF)
			}
		}
	}
	if negative {
		packed |= sign
	}
	return packed
}

func TestLinkDesktopCLR2NumberDoubleNewLossyProducts(t *testing.T) {
	// The separately truncated cross limbs deliberately differ from Mul64high.
	cases := []struct {
		x, y, want uint64
		decrement  int32
	}{
		{0x8000000000000000, 0x8000000000000000, 0x8000000000000000, 1},
		{0xFFFFFFFFFFFFFFFF, 0xFFFFFFFFFFFFFFFF, 0xFFFFFFFFFFFFFFFD, 0},
		{0x80000000FFFFFFFF, 0x80000000FFFFFFFF, 0x80000001FFFFFFFC, 1},
	}
	for _, spec := range cases {
		exponent := int32(17)
		got := linkDesktopCLR2NumberLossyMultiply(spec.x, spec.y, &exponent)
		if got != spec.want || exponent != 17-spec.decrement {
			t.Fatalf("lossy helper %016X/%d, expected %016X/%d", got, exponent, spec.want, 17-spec.decrement)
		}
		exactHigh, _ := bits.Mul64(spec.x, spec.y)
		if spec.x == 0xFFFFFFFFFFFFFFFF && got == exactHigh {
			t.Fatal("full Mul64 high must not replace separately truncated cross products")
		}
	}
	for _, x := range []uint64{0x8000000000000000, 0x80000000FFFFFFFF, 0xCCCCCCCCCCCCCCCD, 0xFFFFFFFFFFFFFFFF} {
		for _, y := range []uint64{0x8000000000000000, 0x80000000FFFFFFFF, 0xA3D70A3D70A3D70B, 0xFFFFFFFFFFFFFFFF} {
			actualExponent, expectedExponent := int32(-19), int32(-19)
			got := linkDesktopCLR2NumberLossyMultiply(x, y, &actualExponent)
			want := clr2NumberDoubleNewSpecMultiply(x, y, &expectedExponent)
			if got != want || actualExponent != expectedExponent {
				t.Fatal("saved leaf specification differs")
			}
		}
	}
}

func TestLinkDesktopCLR2NumberDoubleNewAllTableIndices(t *testing.T) {
	tables := clr2NumberDoubleNewTablesLoad(t)
	for absolute := int32(0); absolute <= 352; absolute++ {
		for _, direction := range []int32{-1, 1} {
			decimalExponent := absolute * direction
			for _, number := range []struct {
				digits   string
				mantissa uint64
				negative bool
			}{
				{"1", 1, false},
				{"123456789123456789", 123456789123456789, true},
			} {
				sign := int32(0)
				if number.negative {
					sign = 9
				}
				raw := clr2NumberDoubleNewRaw(t, number.digits, int32(len(number.digits))+decimalExponent, sign, 0)
				got, err := linkDesktopCLR2NumberDoubleBits(raw)
				want := clr2NumberDoubleNewSpecBits(number.mantissa, decimalExponent, number.negative, tables)
				if err != nil || got != want {
					t.Fatalf("handcrafted scale %d M=%d: %016X/%v, want %016X", decimalExponent, number.mantissa, got, err, want)
				}
			}
		}
	}
}

func TestLinkDesktopCLR2NumberDoubleNewRoundSubnormal(t *testing.T) {
	// Exact binary integer midpoints directly select the saved guard/carry CFG.
	for _, spec := range []struct {
		digits string
		want   uint64
	}{
		{"9007199254740992", 0x4340000000000000},
		{"9007199254740993", 0x4340000000000000},
		{"9007199254740995", 0x4340000000000002},
		{"18014398509481983", 0x4350000000000000},
	} {
		raw := clr2NumberDoubleNewRaw(t, spec.digits, int32(len(spec.digits)), 0, 0)
		value, ok, err := linkDesktopCLR2NumberDoubleValue(raw)
		if err != nil || !ok || math.Float64bits(value) != spec.want {
			t.Fatalf("handcrafted integer midpoint %s: %016X/%v/%v", spec.digits, math.Float64bits(value), ok, err)
		}
	}
	tables := clr2NumberDoubleNewTablesLoad(t)
	seenSubnormal, seenZero := false, false
	for _, decimalExponent := range []int32{-307, -308, -309, -322, -323, -324, -351, -352} {
		raw := clr2NumberDoubleNewRaw(t, "1", decimalExponent+1, 1, 1)
		got, err := linkDesktopCLR2NumberDoubleBits(raw)
		want := clr2NumberDoubleNewSpecBits(1, decimalExponent, true, tables)
		if err != nil || got != want {
			t.Fatalf("53-bit rounding then subnormal truncation at %d: %016X/%v want %016X", decimalExponent, got, err, want)
		}
		magnitude := got & 0x7FFFFFFFFFFFFFFF
		if magnitude == 0 {
			seenZero = true
		} else if magnitude>>52 == 0 {
			seenSubnormal = true
		}
		value, ok, err := linkDesktopCLR2NumberDoubleValue(raw)
		if magnitude == 0 {
			want = 0
		}
		if err != nil || !ok || math.Float64bits(value) != want {
			t.Fatal("signed subnormal/zero wrapper differs")
		}
	}
	if !seenSubnormal || !seenZero {
		t.Fatal("handcrafted matrix did not enter both subnormal and underflow branches")
	}
}

func TestLinkDesktopCLR2NumberDoubleNewFailureWrites(t *testing.T) {
	const sentinel = uint64(0xBFE123456789ABCD)
	for _, exponent := range []int32{309, 351, 352, 9999} {
		for _, sign := range []int32{0, -1} {
			raw := clr2NumberDoubleNewRaw(t, "1", exponent+1, sign, 1)
			output := math.Float64frombits(sentinel)
			ok, err := linkDesktopCLR2NumberBufferToDouble(raw, &output)
			if err != nil || ok || math.Float64bits(output) != sentinel {
				t.Fatalf("overflow must reject without out-write: %v/%v/%016X", ok, err, math.Float64bits(output))
			}
		}
	}
	missingNUL := clr2NumberDoubleNewRaw(t, "1", 1, 0, 1)
	for i := 0; i < 51; i++ {
		binary.LittleEndian.PutUint16(missingNUL[12+i*2:14+i*2], uint16('1'))
	}
	badDigit := clr2NumberDoubleNewRaw(t, "12", 2, 0, 2)
	binary.LittleEndian.PutUint16(badDigit[14:16], uint16('x'))
	minimumAbs := clr2NumberDoubleNewRaw(t, "1", -2147483647, 0, 1)
	for _, raw := range [][114]byte{missingNUL, badDigit, minimumAbs} {
		output := math.Float64frombits(sentinel)
		ok, err := linkDesktopCLR2NumberBufferToDouble(raw, &output)
		if ok || !errors.Is(err, errLinkDesktopStateObjectPending) || math.Float64bits(output) != sentinel {
			t.Fatalf("unsupported unsafe native buffer domain must be explicit and write-free: %v/%v/%016X", ok, err, math.Float64bits(output))
		}
	}
	raw := clr2NumberDoubleNewRaw(t, "1", 1, 0, 1)
	if ok, err := linkDesktopCLR2NumberBufferToDouble(raw, nil); ok || err == nil || errors.Is(err, errLinkDesktopStateObjectPending) {
		t.Fatalf("successful numeric path with null output must not be accepted: %v/%v", ok, err)
	}
}
