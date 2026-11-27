package auth

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

// These deterministic seams test SOURCE control flow, not culture/native parity.
func layoutNicknameTestSteps(t *testing.T, trace *[]string, now legacy.CLRDateTimeValue) WAPLayoutNicknameSteps {
	t.Helper()
	return WAPLayoutNicknameSteps{
		Lower: func(value legacy.Text) (legacy.Text, error) {
			*trace = append(*trace, "lower")
			out := append(make(legacy.Text, 0, len(value)), value...)
			for i, unit := range out {
				if unit >= 'A' && unit <= 'Z' {
					out[i] += 'a' - 'A'
				}
			}
			return out, nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			*trace = append(*trace, "index:"+value.String())
			for i := 0; i+len(value) <= len(source); i++ {
				if slices.Equal(source[i:i+len(value)], value) {
					return i, nil
				}
			}
			return -1, nil
		},
		Now: func() (legacy.CLRDateTimeValue, error) {
			*trace = append(*trace, "now")
			return now, nil
		},
		FormatDays: func(value float64, format legacy.Text) (legacy.Text, error) {
			*trace = append(*trace, "format")
			if !slices.Equal(format, legacy.TextFromString("f0")) {
				t.Fatalf("format = %v", format)
			}
			return legacy.FormatCLRMembershipDoubleZhCN(value, format)
		},
		GetLang: func(value, lang legacy.Text) (legacy.Text, error) {
			*trace = append(*trace, "lang")
			if !slices.Equal(value, legacy.TextFromString("\u56fe|\u5716|PIC")) {
				t.Fatalf("language source = %v", value)
			}
			return legacy.TextFromString("PIC"), nil
		},
	}
}

func layoutNicknameTestImage(src string) string {
	return "<img src=\"" + src + "\" alt=\"PIC\"/> "
}

func TestWAPLayoutNicknameSourceSegments(t *testing.T) {
	cases := []struct {
		name, id, ver, want string
		calls               int
	}{
		{"empty", "", "5", "N", 3},
		{"plain", "plain", "5", "N", 3},
		{"first-color-only", "plain#red_blue#green", "5", "<font color=\"#red\">N</font>", 3},
		{"leading-underscore", "plain#_red", "5", "N", 3},
		{"first-hash", "plain##red", "5", "N", 3},
		{"no-trim", "plain# red _x", "5", "<font color=\"# red \">N</font>", 3},
		{"ver1", "plain#red", "1", "N", 3},
		{"ver01", "plain#red", "01", "<font color=\"#red\">N</font>", 3},
		{"ver-space", "plain#red", "1 ", "<font color=\"#red\">N</font>", 3},
		{"gif-zero", ".gif", "5", "N", 3},
		{"jpg-zero", ".jpg", "5", "N", 3},
		{"png-zero", ".png", "5", "N", 3},
		{"gif", "x.GIF#red", "5", layoutNicknameTestImage("x.GIF") + "<font color=\"#red\">N</font>", 1},
		{"jpg", "x.JPG", "5", layoutNicknameTestImage("x.JPG") + "N", 2},
		{"png", "x.PNG", "5", layoutNicknameTestImage("x.PNG") + "N", 3},
		{"not-a-url", "hello.gif.trailing", "5", layoutNicknameTestImage("hello.gif.trailing") + "N", 1},
		{"short-circuit", "x.gif/x.jpg/x.png", "5", layoutNicknameTestImage("x.gif/x.jpg/x.png") + "N", 1},
		{"zero-then-png", ".gif/x.png", "5", layoutNicknameTestImage(".gif/x.png") + "N", 3},
		{"image-ver1", "x.png#red", "1", layoutNicknameTestImage("x.png") + "N", 3},
		{"raw-markup", "plain#\"<x", "5", "<font color=\"#\"<x\">N</font>", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
			p.Now, p.FormatDays = nil, nil
			got, err := RenderWAPLayoutNickname(legacy.TextFromString(c.id), legacy.TextFromString("N"), nil, legacy.TextFromString(c.ver), legacy.CLRDateTimeValue{}, p)
			if err != nil || !slices.Equal(got, legacy.TextFromString(c.want)) || got == nil {
				t.Fatalf("got %v, %v; want %q", got, err, c.want)
			}
			var wantTrace []string
			for i, ext := range []string{".gif", ".jpg", ".png"} {
				if i == c.calls {
					break
				}
				wantTrace = append(wantTrace, "lower", "index:"+ext)
			}
			if len(c.want) >= 5 && c.want[:5] == "<img " {
				wantTrace = append(wantTrace, "lang")
			}
			if !reflect.DeepEqual(trace, wantTrace) {
				t.Fatalf("trace %v; want %v", trace, wantTrace)
			}
		})
	}
}

func TestWAPLayoutNicknameRawUTF16AndNull(t *testing.T) {
	for _, c := range []struct {
		name                    string
		id, nickname, ver, want legacy.Text
	}{
		{"null-all", nil, nil, nil, legacy.Text{}},
		{"null-id", nil, legacy.Text{0xd800}, nil, legacy.Text{0xd800}},
		{"null-ver-color", legacy.TextFromString("x#red"), nil, nil, legacy.TextFromString("<font color=\"#red\"></font>")},
		{"empty-nickname", legacy.TextFromString("x"), legacy.Text{}, legacy.TextFromString("5"), legacy.Text{}},
		{"lone-color", legacy.Text{'x', '#', 0xdc00, '_', 'r'}, legacy.Text{0xd800, '<', '&'}, nil, append(append(append(legacy.TextFromString("<font color=\"#"), 0xdc00), legacy.TextFromString("\">")...), append(legacy.Text{0xd800, '<', '&'}, legacy.TextFromString("</font>")...)...)},
	} {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			got, err := RenderWAPLayoutNickname(c.id, c.nickname, nil, c.ver, legacy.CLRDateTimeValue{}, layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{}))
			if err != nil || got == nil || !slices.Equal(got, c.want) {
				t.Fatalf("raw %v, %v; want %v", got, err, c.want)
			}
		})
	}
	t.Run("image-source-color-label-and-nickname", func(t *testing.T) {
		var trace []string
		p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
		lang := legacy.Text{0xd801}
		p.GetLang = func(value, passedLang legacy.Text) (legacy.Text, error) {
			if !slices.Equal(passedLang, lang) {
				t.Fatalf("lang changed: %v", passedLang)
			}
			return legacy.Text{0xdc02, '"'}, nil
		}
		id := append(legacy.Text{0xd800}, legacy.TextFromString(".PNG#blue")...)
		want := append(legacy.TextFromString("<img src=\""), 0xd800)
		want = append(want, legacy.TextFromString(".PNG\" alt=\"")...)
		want = append(want, 0xdc02, '"')
		want = append(want, legacy.TextFromString("\"/> <font color=\"#blue\">")...)
		want = append(want, 0xdc03)
		want = append(want, legacy.TextFromString("</font>")...)
		got, err := RenderWAPLayoutNickname(id, legacy.Text{0xdc03}, lang, nil, legacy.CLRDateTimeValue{}, p)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("image raw %v, %v; want %v", got, err, want)
		}
	})
}

func TestWAPLayoutNicknameCivilDaysAndF0(t *testing.T) {
	const day int64 = 864000000000
	const base int64 = 1000 * day
	cases := []struct {
		name        string
		delta, days int64
	}{
		{"equal", 0, 0},
		{"one-tick-future", 1, 0},
		{"one-tick-past", -1, 0},
		{"below-half", day/2 - 100, 0},
		{"half", day / 2, 1},
		{"above-half", day/2 + 100, 1},
		{"negative-half", -day / 2, -1},
		{"one-day", day, 1},
		{"one-and-half", 3 * day / 2, 2},
		{"negative-one-and-half", -3 * day / 2, -2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{Ticks: base, Kind: 2})
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif#red"), legacy.TextFromString("N"), nil, legacy.TextFromString("5"), legacy.CLRDateTimeValue{Ticks: base + c.delta, Kind: 1}, p)
			want := layoutNicknameTestImage("x.gif")
			wantTrace := []string{"lower", "index:.gif", "now", "format"}
			if c.days < 1 {
				want = "<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f" + strconv.FormatInt(c.days, 10) + "\u5929\"/> "
			} else {
				wantTrace = append(wantTrace, "lang")
			}
			want += "<font color=\"#red\">N</font>"
			if err != nil || !slices.Equal(got, legacy.TextFromString(want)) || !reflect.DeepEqual(trace, wantTrace) {
				t.Fatalf("got %v/%v/%v; want %q/%v", got, err, trace, want, wantTrace)
			}
		})
	}
	for _, c := range []struct {
		name     string
		end, now int64
		want     string
	}{
		{"positive-full-range", legacy.CLRDateTimeMaxTicks, 0, layoutNicknameTestImage("x.gif")},
		// MaxTicks is 3652058 days plus 863999999999 ticks, not 3652059
		// whole days. Framework's double multiplication/f0 yields -3652059.
		{"negative-full-range", 1, legacy.CLRDateTimeMaxTicks, "<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f-3652059\u5929\"/> "},
	} {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif"), nil, nil, nil, legacy.CLRDateTimeValue{Ticks: c.end}, layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{Ticks: c.now}))
			if err != nil || !slices.Equal(got, legacy.TextFromString(c.want)) {
				t.Fatalf("full range %v/%v; want %q", got, err, c.want)
			}
		})
	}
}

func TestWAPLayoutNicknameLazyClockLanguageAndKind(t *testing.T) {
	for _, kind := range []int32{0, 1, 2} {
		t.Run("min-kind-"+strconv.Itoa(int(kind)), func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
			p.Now, p.FormatDays = nil, nil
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.jpg"), nil, nil, nil, legacy.CLRDateTimeValue{Kind: kind}, p)
			if err != nil || !slices.Equal(got, legacy.TextFromString(layoutNicknameTestImage("x.jpg"))) || !reflect.DeepEqual(trace, []string{"lower", "index:.gif", "lower", "index:.jpg", "lang"}) {
				t.Fatalf("MinValue %v/%v/%v", got, err, trace)
			}
		})
	}
	t.Run("not-image-does-not-read-invalid-date-or-late-seams", func(t *testing.T) {
		var trace []string
		p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
		p.Now, p.FormatDays, p.GetLang = nil, nil, nil
		got, err := RenderWAPLayoutNickname(nil, nil, nil, nil, legacy.CLRDateTimeValue{Ticks: -1, Kind: 3}, p)
		if err != nil || got == nil || len(got) != 0 || len(trace) != 6 {
			t.Fatalf("not image %v/%v/%v", got, err, trace)
		}
	})
	t.Run("expired-does-not-get-language", func(t *testing.T) {
		var trace []string
		p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{Ticks: 1})
		p.GetLang = nil
		got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.png"), nil, nil, nil, legacy.CLRDateTimeValue{Ticks: 1}, p)
		if err != nil || !slices.Equal(got, legacy.TextFromString("<img src=\"/NetImages/vipx.gif\" alt=\"\u5df2\u8fc7\u671f0\u5929\"/> ")) {
			t.Fatalf("expired %v/%v", got, err)
		}
	})
	t.Run("language-null-concatenates-empty", func(t *testing.T) {
		var trace []string
		p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
		p.GetLang = func(_, _ legacy.Text) (legacy.Text, error) { return nil, nil }
		got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif"), nil, nil, nil, legacy.CLRDateTimeValue{}, p)
		if err != nil || !slices.Equal(got, legacy.TextFromString("<img src=\"x.gif\" alt=\"\"/> ")) {
			t.Fatalf("null language %v/%v", got, err)
		}
	})
}

func TestWAPLayoutNicknameFailurePrefixes(t *testing.T) {
	failure := errors.New("injected")
	for _, stage := range []string{"lower1", "index1", "lower2", "index2", "lower3", "index3", "now", "format", "lang"} {
		t.Run(stage, func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{Ticks: 1})
			calls := 0
			lower, index, now, format, lang := p.Lower, p.IndexOf, p.Now, p.FormatDays, p.GetLang
			p.Lower = func(value legacy.Text) (legacy.Text, error) {
				calls++
				out, err := lower(value)
				if stage == "lower"+strconv.Itoa(calls) {
					return nil, failure
				}
				return out, err
			}
			p.IndexOf = func(source, value legacy.Text) (int, error) {
				out, err := index(source, value)
				if stage == "index"+strconv.Itoa(calls) {
					return 0, failure
				}
				return out, err
			}
			p.Now = func() (legacy.CLRDateTimeValue, error) {
				out, err := now()
				if stage == "now" {
					return out, failure
				}
				return out, err
			}
			p.FormatDays = func(value float64, f legacy.Text) (legacy.Text, error) {
				out, err := format(value, f)
				if stage == "format" {
					return nil, failure
				}
				return out, err
			}
			p.GetLang = func(value, language legacy.Text) (legacy.Text, error) {
				out, err := lang(value, language)
				if stage == "lang" {
					return nil, failure
				}
				return out, err
			}
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.png#red"), legacy.TextFromString("N"), nil, nil, legacy.CLRDateTimeValue{Ticks: 864000000001}, p)
			full := []string{"lower", "index:.gif", "lower", "index:.jpg", "lower", "index:.png", "now", "format", "lang"}
			cut := slices.Index([]string{"lower1", "index1", "lower2", "index2", "lower3", "index3", "now", "format", "lang"}, stage) + 1
			if got != nil || !errors.Is(err, failure) || !reflect.DeepEqual(trace, full[:cut]) {
				t.Fatalf("failure %v/%v/%v; want prefix %v", got, err, trace, full[:cut])
			}
		})
	}
}

func TestWAPLayoutNicknameMissingReachedSeams(t *testing.T) {
	for _, stage := range []string{"lower", "index", "now", "format", "lang"} {
		t.Run(stage, func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{Ticks: 1})
			wantTrace := []string{}
			switch stage {
			case "lower":
				p.Lower = nil
			case "index":
				p.IndexOf = nil
				wantTrace = []string{"lower"}
			case "now":
				p.Now = nil
				wantTrace = []string{"lower", "index:.gif"}
			case "format":
				p.FormatDays = nil
				wantTrace = []string{"lower", "index:.gif", "now"}
			case "lang":
				p.GetLang = nil
				wantTrace = []string{"lower", "index:.gif", "now", "format"}
			}
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif"), nil, nil, nil, legacy.CLRDateTimeValue{Ticks: 864000000001}, p)
			if got != nil || !errors.Is(err, ErrWAPLayoutNicknamePending) || !slices.Equal(trace, wantTrace) {
				t.Fatalf("missing %v/%v/%v; want %v", got, err, trace, wantTrace)
			}
		})
	}
}

func TestWAPLayoutNicknameFormatParseAndDateErrors(t *testing.T) {
	for _, c := range []struct {
		name  string
		value legacy.Text
	}{
		{"null", nil},
		{"empty", legacy.Text{}},
		{"fraction", legacy.TextFromString("1.0")},
		{"overflow", legacy.TextFromString("9223372036854775808")},
		{"raw-surrogate", legacy.Text{0xd800}},
	} {
		t.Run("format-"+c.name, func(t *testing.T) {
			var trace []string
			p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
			p.FormatDays = func(_ float64, _ legacy.Text) (legacy.Text, error) {
				trace = append(trace, "format")
				return c.value, nil
			}
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif"), nil, nil, nil, legacy.CLRDateTimeValue{Ticks: 1}, p)
			_, wantErr := legacy.ParseCLRInt64ZhCN(c.value)
			if got != nil || err == nil || wantErr == nil || err.Error() != wantErr.Error() || !reflect.DeepEqual(trace, []string{"lower", "index:.gif", "now", "format"}) {
				t.Fatalf("parse %v/%v/%v; want %v", got, err, trace, wantErr)
			}
		})
	}
	for _, c := range []struct {
		name     string
		end, now legacy.CLRDateTimeValue
		want     error
		readNow  bool
	}{
		{"end-negative", legacy.CLRDateTimeValue{Ticks: -1}, legacy.CLRDateTimeValue{}, legacy.ErrLegacyDateRange, false},
		{"end-overflow", legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks + 1}, legacy.CLRDateTimeValue{}, legacy.ErrLegacyDateRange, false},
		{"end-kind", legacy.CLRDateTimeValue{Ticks: 1, Kind: 3}, legacy.CLRDateTimeValue{}, legacy.ErrCLRDateTimeKind, false},
		{"now-negative", legacy.CLRDateTimeValue{Ticks: 1}, legacy.CLRDateTimeValue{Ticks: -1}, legacy.ErrLegacyDateRange, true},
		{"now-kind", legacy.CLRDateTimeValue{Ticks: 1}, legacy.CLRDateTimeValue{Kind: -1}, legacy.ErrCLRDateTimeKind, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			var trace []string
			got, err := RenderWAPLayoutNickname(legacy.TextFromString("x.gif"), nil, nil, nil, c.end, layoutNicknameTestSteps(t, &trace, c.now))
			wantTrace := []string{"lower", "index:.gif"}
			if c.readNow {
				wantTrace = append(wantTrace, "now")
			}
			if got != nil || !errors.Is(err, c.want) || !reflect.DeepEqual(trace, wantTrace) {
				t.Fatalf("date %v/%v/%v; want %v/%v", got, err, trace, c.want, wantTrace)
			}
		})
	}
	t.Run("lower-null-instance", func(t *testing.T) {
		var trace []string
		p := layoutNicknameTestSteps(t, &trace, legacy.CLRDateTimeValue{})
		p.Lower = func(_ legacy.Text) (legacy.Text, error) { return nil, nil }
		got, err := RenderWAPLayoutNickname(nil, nil, nil, nil, legacy.CLRDateTimeValue{}, p)
		if got != nil || !errors.Is(err, ErrWAPLayoutNicknameNullReference) || len(trace) != 0 {
			t.Fatalf("null lower %v/%v/%v", got, err, trace)
		}
	})
}
