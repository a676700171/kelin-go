package legacy

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

type clrLunarFixture struct {
	Properties   []string
	Tables       map[string][]int32 `json:"numeric_tables"`
	Strings      map[string][]Text  `json:"string_tables"`
	DatesCount   int                `json:"dates_count"`
	DailyCount   int                `json:"daily_count"`
	OffsetsCount int                `json:"offsets_count"`
	DatesHash    string             `json:"dates_sha256"`
	OffsetsHash  string             `json:"offsets_sha256"`
	TablesHash   string             `json:"tables_sha256"`
	Methods      []struct {
		Name      string
		Args      []int32
		Number    int32
		Text      Text
		Exception *string
	}
	Sequences []struct {
		Init     int64 `json:"init_ticks"`
		Mutate   bool
		Before   map[string]Text
		AfterSet map[string]Text `json:"after_set"`
		Results  []struct {
			Ticks     int64
			Result    Text
			Exception *string
			After     map[string]Text
		}
	}
}

func loadCLRLunarFixture(t *testing.T) clrLunarFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/csharp_lunar.json")
	if err != nil {
		t.Fatal(err)
	}
	var f clrLunarFixture
	if err := json.Unmarshal(raw, &f); err != nil || f.DatesCount != 59149 || f.DailyCount != 55517 || f.OffsetsCount != 166551 || len(f.Properties) != 10 || len(f.Methods) != 8962 || len(f.Sequences) != 8 {
		t.Fatal("original Lunar evidence incomplete", err)
	}
	return f
}

func clrLunarSnapshot(l *CLRLunar) map[string]Text {
	if l == nil {
		return nil
	}
	fields := map[string]Text{}
	v := reflect.ValueOf(l).Elem()
	for i := 0; i < v.NumField(); i++ {
		fields[v.Type().Field(i).Tag.Get("json")] = v.Field(i).Interface().(Text)
	}
	return fields
}

func clrLunarException(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, ErrCLRLunarIndex) {
		return "System.IndexOutOfRangeException"
	}
	return err.Error()
}

func readCLRLunarNumber[T int32 | int64 | uint16 | uint64](t *testing.T, reader io.Reader) T {
	t.Helper()
	var value T
	if err := binary.Read(reader, binary.LittleEndian, &value); err != nil {
		t.Fatal("incomplete original Lunar binary", err)
	}
	return value
}

func readCLRLunarText(t *testing.T, reader io.Reader) Text {
	t.Helper()
	n := readCLRLunarNumber[int32](t, reader)
	if n == -1 {
		return nil
	}
	if n < 0 || n > 4096 {
		t.Fatal("invalid original Lunar string length", n)
	}
	value := make(Text, n)
	if err := binary.Read(reader, binary.LittleEndian, value); err != nil {
		t.Fatal(err)
	}
	return value
}

func openCLRLunarBinary(t *testing.T, path, hash, magic string, count int) *bufio.Reader {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = file.Close() })
	h := sha256.New()
	if _, err := io.Copy(h, file); err != nil || strings.ToUpper(hex.EncodeToString(h.Sum(nil))) != hash {
		t.Fatal("original Lunar binary hash differs", path, err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	reader := bufio.NewReader(file)
	header := make([]byte, 8)
	if _, err := io.ReadFull(reader, header); err != nil || string(header) != magic || int(readCLRLunarNumber[int32](t, reader)) != count {
		t.Fatal("original Lunar binary header differs", err)
	}
	return reader
}

func checkCLRLunarEOF(t *testing.T, reader *bufio.Reader) {
	t.Helper()
	if _, err := reader.ReadByte(); err != io.EOF {
		t.Fatal("original Lunar binary contains unverified trailing data", err)
	}
}

func TestOriginalCLRLunarTables(t *testing.T) {
	f := loadCLRLunarFixture(t)
	if !reflect.DeepEqual(clrLunarData.Numbers, f.Tables) || !reflect.DeepEqual(clrLunarData.Strings, f.Strings) {
		t.Fatal("embedded original Lunar tables differ")
	}
	h := sha256.Sum256(clrLunarTableJSON)
	if strings.ToUpper(hex.EncodeToString(h[:])) != f.TablesHash {
		t.Fatal("original Lunar embedded table hash differs")
	}
}

func TestOriginalCLRLunarDates(t *testing.T) {
	f := loadCLRLunarFixture(t)
	reader := openCLRLunarBinary(t, "testdata/csharp_lunar.json.dates.bin", f.DatesHash, "KLLUNAR1", f.DatesCount)
	host, err := NewCLRLunar(time.Date(2000, 1, 2, 0, 0, 0, 0, Shanghai()))
	if err != nil {
		t.Fatal(err)
	}
	before := clrLunarSnapshot(host)
	for i := 0; i < f.DatesCount; i++ {
		ticks := readCLRLunarNumber[int64](t, reader)
		bits := readCLRLunarNumber[uint64](t, reader)
		offset := readCLRLunarNumber[int32](t, reader)
		constructorError := readCLRLunarText(t, reader)
		var want map[string]Text
		if constructorError == nil {
			want = map[string]Text{}
			for _, key := range f.Properties {
				want[key] = readCLRLunarText(t, reader)
			}
		}
		dateError, result := readCLRLunarText(t, reader), readCLRLunarText(t, reader)
		date := clrLunarDateTime(ticks)
		if i < f.DailyCount && !date.Equal(time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i)) {
			t.Fatal("original daily sequence has a gap", i)
		}
		days, err := CLRLunarTotalDaysTicks(ticks)
		if err != nil || math.Float64bits(days) != bits || int32(math.RoundToEven(days)) != offset {
			t.Fatalf("CLR TotalDays/Convert.ToInt32 differs at %d/%s: bits %x/%x, offset %v/%v (%v)", i, date, math.Float64bits(days), bits, math.RoundToEven(days), offset, err)
		}
		lunar, err := NewCLRLunarTicks(ticks)
		if clrLunarException(err) != constructorError.String() || !reflect.DeepEqual(clrLunarSnapshot(lunar), want) {
			t.Fatalf("original Lunar ctor differs at %d/%s: error %s/%s; fields %v/%v", i, date, clrLunarException(err), constructorError, clrLunarSnapshot(lunar), want)
		}
		got, err := host.DateTicks(ticks)
		if clrLunarException(err) != dateError.String() || !reflect.DeepEqual(got, result) {
			t.Fatalf("original getLunarDate differs at %d/%s: error %s/%s; text %v/%v", i, date, clrLunarException(err), dateError, got, result)
		}
		if !reflect.DeepEqual(clrLunarSnapshot(host), before) {
			t.Fatal("getLunarDate mutated constructor properties", i)
		}
	}
	checkCLRLunarEOF(t, reader)
}

func TestOriginalCLRLunarNoonOffsets(t *testing.T) {
	f := loadCLRLunarFixture(t)
	reader := openCLRLunarBinary(t, "testdata/csharp_lunar.json.offsets.bin", f.OffsetsHash, "KLOFFST1", f.OffsetsCount)
	for i := 0; i < f.OffsetsCount; i++ {
		ticks := readCLRLunarNumber[int64](t, reader)
		bits := readCLRLunarNumber[uint64](t, reader)
		offset := readCLRLunarNumber[int32](t, reader)
		days, err := CLRLunarTotalDaysTicks(ticks)
		if err != nil || math.Float64bits(days) != bits || int32(math.RoundToEven(days)) != offset {
			t.Fatalf("original noon +/-1 tick rounding differs at %d: bits %x/%x; offset %v/%v", i, math.Float64bits(days), bits, math.RoundToEven(days), offset)
		}
	}
	checkCLRLunarEOF(t, reader)
}

func TestOriginalCLRLunarHelpers(t *testing.T) {
	f := loadCLRLunarFixture(t)
	for i, c := range f.Methods {
		var text Text
		var number int32
		var err error
		switch c.Name {
		case "LunarYearDays":
			number, err = CLRLunarYearDays(c.Args[0])
		case "leapDays":
			number, err = CLRLunarLeapDays(c.Args[0])
		case "leapMonth":
			number, err = CLRLunarLeapMonth(c.Args[0])
		case "monthDays":
			number, err = CLRLunarMonthDays(c.Args[0], c.Args[1])
		case "solarDays":
			number, err = CLRLunarSolarDays(c.Args[0], c.Args[1])
		case "Cyclical":
			text, err = CLRLunarCyclical(c.Args[0])
		case "CyclicalMonthorDay":
			text, err = CLRLunarCyclicalMonthDay(c.Args[0])
		case "Fete":
			text = CLRLunarFete(c.Args[0], c.Args[1])
		case "LunarFete":
			text = CLRLunarLunarFete(c.Args[0], c.Args[1])
		case "WordFete":
			text = CLRLunarWordFete(c.Args[0], c.Args[1], c.Args[2])
		case "CaculateWeekDay":
			number = CLRLunarWeekDay(c.Args[0], c.Args[1], c.Args[2])
		case "returnweekNum":
			number = CLRLunarWeekNum(c.Args[0], c.Args[1], c.Args[2])
		default:
			t.Fatal("unverified original Lunar method", c.Name)
		}
		wantError := ""
		if c.Exception != nil {
			wantError = *c.Exception
		}
		if clrLunarException(err) != wantError || number != c.Number || !reflect.DeepEqual(text, c.Text) {
			t.Fatalf("original Lunar helper differs at %d/%s/%v: %v/%v; %v/%v; %s/%s", i, c.Name, c.Args, number, c.Number, text, c.Text, clrLunarException(err), wantError)
		}
	}
}

func TestOriginalCLRLunarSharedProperties(t *testing.T) {
	f := loadCLRLunarFixture(t)
	for i, c := range f.Sequences {
		lunar, err := NewCLRLunarTicks(c.Init)
		if err != nil || !reflect.DeepEqual(clrLunarSnapshot(lunar), c.Before) {
			t.Fatal("original shared Lunar constructor differs", i, err)
		}
		// Replay the same inputs to original public setters, not their expected
		// outputs. getLunarDate must remain independent of all these properties.
		v := reflect.ValueOf(lunar).Elem()
		if c.Mutate {
			for index, key := range f.Properties {
				var value Text
				switch index % 3 {
				case 1:
					value = append(TextFromString("[sid]"), 0xd800, 0xdc00, 0xd800)
				case 2:
					value = Text{}
				}
				for n := 0; n < v.NumField(); n++ {
					if v.Type().Field(n).Tag.Get("json") == key {
						v.Field(n).Set(reflect.ValueOf(value))
					}
				}
			}
		}
		if !reflect.DeepEqual(clrLunarSnapshot(lunar), c.AfterSet) {
			t.Fatal("original setter outputs differ", i)
		}
		for _, call := range c.Results {
			result, err := lunar.DateTicks(call.Ticks)
			wantError := ""
			if call.Exception != nil {
				wantError = *call.Exception
			}
			if clrLunarException(err) != wantError || !reflect.DeepEqual(result, call.Result) || !reflect.DeepEqual(clrLunarSnapshot(lunar), call.After) {
				t.Fatal("original shared Lunar date/setter behavior differs", i, call.Ticks, err)
			}
		}
		week, err := lunar.Week()
		if err != nil || !reflect.DeepEqual(week, c.AfterSet["weekValue"]) {
			t.Fatal("original mutable week getter differs", i, err)
		}
	}
}

func TestCLRLunarBusinessTimeAndNull(t *testing.T) {
	for _, date := range []time.Time{
		time.Date(1900, 1, 31, 0, 0, 0, 0, Shanghai()),
		time.Date(1988, 4, 17, 12, 0, 0, 100, Shanghai()),
		time.Date(2000, 2, 29, 12, 0, 0, 0, Shanghai()),
		time.Date(2026, 10, 30, 23, 59, 59, 999999900, Shanghai()),
	} {
		ticks, err := clrLunarBusinessTicks(date)
		if err != nil {
			t.Fatal(err)
		}
		want, err := NewCLRLunarTicks(ticks)
		if err != nil {
			t.Fatal(err)
		}
		for _, input := range []time.Time{date, date.UTC()} {
			got, err := NewCLRLunar(input)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("business-zone Lunar wrapper differs", input, err)
			}
			text, err := got.Date(input)
			wantText, wantErr := want.DateTicks(ticks)
			if err != nil || wantErr != nil || !reflect.DeepEqual(text, wantText) {
				t.Fatal("business-zone getLunarDate differs", err, wantErr)
			}
		}
	}
	var empty *CLRLunar
	if _, err := empty.Week(); !errors.Is(err, ErrCLRNullString) {
		t.Fatal("null Lunar week getter must fail", err)
	}
	if _, err := empty.DateTicks(0); !errors.Is(err, ErrCLRNullString) {
		t.Fatal("null Lunar dispatch must fail before date calculation", err)
	}
	for _, ticks := range []int64{-1, 3155378976000000000} {
		if _, err := NewCLRLunarTicks(ticks); !errors.Is(err, ErrLegacyDateRange) {
			t.Fatal("invalid CLR DateTime ticks accepted", ticks, err)
		}
	}
}
