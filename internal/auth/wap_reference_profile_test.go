package auth

import (
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// SOURCE: second-package WapTool.cs 5940-5964, 5318-5345, 9800-9865.
// ASCII stubs expose source call order; they are not a replacement for NLS.
type referenceProfileCall struct {
	name string
	args []string
}

type referenceProfileHarness struct {
	calls          []referenceProfileCall
	failName       string
	failOccurrence int
	failure        error
	before         func(string, []string)
}

func (h *referenceProfileHarness) record(name string, args ...legacy.Text) error {
	values := make([]string, len(args))
	for i, value := range args {
		values[i] = value.String()
		if value == nil {
			values[i] = "<null>"
		}
	}
	h.calls = append(h.calls, referenceProfileCall{name, values})
	if h.before != nil {
		h.before(name, values)
	}
	if name == h.failName && h.count(name) == h.failOccurrence {
		return h.failure
	}
	return nil
}

func (h *referenceProfileHarness) count(name string) int {
	n := 0
	for _, call := range h.calls {
		if call.name == name {
			n++
		}
	}
	return n
}

func referenceNicknameSteps(h *referenceProfileHarness) WAPLayoutNicknameSteps {
	return WAPLayoutNicknameSteps{
		Now: func() (legacy.CLRDateTimeValue, error) {
			_ = h.record("Now")
			return legacy.CLRDateTimeValue{}, errors.New("four-argument overload must not read time")
		},
		FormatDays: func(_ float64, format legacy.Text) (legacy.Text, error) {
			_ = h.record("FormatDays", format)
			return nil, errors.New("four-argument overload must not format expiry")
		},
		Lower: func(value legacy.Text) (legacy.Text, error) {
			if err := h.record("Lower", value); err != nil {
				return nil, err
			}
			return legacy.TextFromString(strings.ToLower(value.String())), nil
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			if err := h.record("IndexOf", source, value); err != nil {
				return 0, err
			}
			return strings.Index(source.String(), value.String()), nil
		},
		GetLang: func(value, lang legacy.Text) (legacy.Text, error) {
			if err := h.record("GetLang", value, lang); err != nil {
				return nil, err
			}
			return legacy.TextFromString("ALT"), nil
		},
	}
}

func TestWAPReferenceNicknameLiteralBranches(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name                 string
		id, nickname, ver    legacy.Text
		want                 string
		lowers, translations int
	}{
		{"nil-id", nil, text("N"), text("2"), "N", 2, 0},
		{"empty-id", text(""), nil, text("2"), "", 2, 0},
		{"gif-with-ignored-expiry", text("Images/ICON.GIF#FF00aa_expired#ignored"), text("N<&>"), text("2"), `<img src="Images/ICON.GIF" alt="ALT"/> <font color="#FF00aa">N<&></font>`, 1, 1},
		{"jpg", text("I.JPG#abc_ignore"), text("N"), text("2"), `<img src="I.JPG" alt="ALT"/> <font color="#abc">N</font>`, 2, 1},
		{"gif-at-zero", text(".gif#abc"), text("N"), text("2"), `<font color="#abc">N</font>`, 2, 0},
		{"png-is-not-image", text("i.png#abc"), text("N"), text("2"), `<font color="#abc">N</font>`, 2, 0},
		{"ver-one", text("i.gif#abc"), text("N"), text("1"), `<img src="i.gif" alt="ALT"/> N`, 1, 1},
		{"null-ver-is-not-one", text("role#abc_def#zzz"), nil, nil, `<font color="#abc"></font>`, 2, 0},
		{"empty-color-before-underscore", text("role#_abc"), text("N"), text("2"), "N", 2, 0},
		{"first-hash-only", text("role##later"), text("N"), text("2"), "N", 2, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &referenceProfileHarness{}
			got, err := RenderWAPReferenceNickname(c.id, c.nickname, text("L"), c.ver, referenceNicknameSteps(h))
			if err != nil || got == nil || got.String() != c.want {
				t.Fatalf("nickname literal mismatch: got=%q nil=%v err=%v want=%q", got.String(), got == nil, err, c.want)
			}
			if h.count("Lower") != c.lowers || h.count("IndexOf") != c.lowers || h.count("GetLang") != c.translations || h.count("Now") != 0 || h.count("FormatDays") != 0 {
				t.Fatalf("wrong overload/short-circuit trace: %#v", h.calls)
			}
		})
	}
}

func TestWAPReferenceNicknameRepeatedLowerAndLanguageArguments(t *testing.T) {
	h := &referenceProfileHarness{}
	p := referenceNicknameSteps(h)
	p.Lower = func(value legacy.Text) (legacy.Text, error) {
		if err := h.record("Lower", value); err != nil {
			return nil, err
		}
		if h.count("Lower") == 1 {
			return legacy.TextFromString("first"), nil
		}
		return legacy.TextFromString("a.jpg"), nil
	}
	got, err := RenderWAPReferenceNickname(legacy.TextFromString("ORIGINAL#abc"), legacy.TextFromString("N"), legacy.TextFromString("L"), legacy.TextFromString("2"), p)
	if err != nil || got.String() != `<img src="ORIGINAL" alt="ALT"/> <font color="#abc">N</font>` {
		t.Fatalf("lower results were cached or image source changed: got=%q err=%v", got.String(), err)
	}
	want := []referenceProfileCall{
		{"Lower", []string{"ORIGINAL"}}, {"IndexOf", []string{"first", ".gif"}},
		{"Lower", []string{"ORIGINAL"}}, {"IndexOf", []string{"a.jpg", ".jpg"}},
		{"GetLang", []string{"\u56fe|\u5716|PIC", "L"}},
	}
	if !reflect.DeepEqual(h.calls, want) {
		t.Fatalf("nickname call order mismatch: got=%#v want=%#v", h.calls, want)
	}
}

func TestWAPReferenceNicknamePendingNullAndFailures(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name string
		edit func(*WAPLayoutNicknameSteps)
		want error
	}{
		{"missing-lower", func(p *WAPLayoutNicknameSteps) { p.Lower = nil }, ErrWAPReferenceProfilePending},
		{"missing-index", func(p *WAPLayoutNicknameSteps) { p.IndexOf = nil }, ErrWAPReferenceProfilePending},
		{"missing-language-on-image", func(p *WAPLayoutNicknameSteps) { p.GetLang = nil }, ErrWAPReferenceProfilePending},
		{"null-lower-result", func(p *WAPLayoutNicknameSteps) {
			p.Lower = func(legacy.Text) (legacy.Text, error) { return nil, nil }
		}, legacy.ErrCLRNullString},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &referenceProfileHarness{}
			p := referenceNicknameSteps(h)
			c.edit(&p)
			_, err := RenderWAPReferenceNickname(text("i.gif#abc"), text("N"), text("L"), text("2"), p)
			if !errors.Is(err, c.want) {
				t.Fatalf("wrong reached dependency/null failure: %v", err)
			}
		})
	}
	t.Run("unreached-language", func(t *testing.T) {
		p := referenceNicknameSteps(&referenceProfileHarness{})
		p.GetLang = nil
		got, err := RenderWAPReferenceNickname(text("i.png"), text("N"), text("L"), text("2"), p)
		if err != nil || got.String() != "N" {
			t.Fatalf("non-image reached language seam: got=%q err=%v", got.String(), err)
		}
	})
	t.Run("null-language-concatenates-empty", func(t *testing.T) {
		p := referenceNicknameSteps(&referenceProfileHarness{})
		p.GetLang = func(legacy.Text, legacy.Text) (legacy.Text, error) { return nil, nil }
		got, err := RenderWAPReferenceNickname(text("i.gif"), text("N"), text("L"), text("2"), p)
		if err != nil || got.String() != `<img src="i.gif" alt=""/> N` {
			t.Fatalf("null concatenation changed: got=%q err=%v", got.String(), err)
		}
	})
	failure := errors.New("nickname-seam-failed")
	for _, name := range []string{"Lower", "IndexOf", "GetLang"} {
		t.Run("failure-"+name, func(t *testing.T) {
			h := &referenceProfileHarness{failName: name, failOccurrence: 1, failure: failure}
			_, err := RenderWAPReferenceNickname(text("i.gif"), text("N"), text("L"), text("2"), referenceNicknameSteps(h))
			if !errors.Is(err, failure) || h.calls[len(h.calls)-1].name != name {
				t.Fatalf("nickname continued after failure: err=%v calls=%#v", err, h.calls)
			}
		})
	}
}

func referenceMedalSteps(h *referenceProfileHarness) WAPReferenceMedalSteps {
	return WAPReferenceMedalSteps{
		IsNumeric: func(value legacy.Text) (bool, error) {
			if err := h.record("IsNumeric", value); err != nil {
				return false, err
			}
			return regexp.MustCompile(`^[+-]?[0-9]+$`).MatchString(value.String()), nil
		},
		ParseInt: func(value legacy.Text) (int32, error) {
			if err := h.record("ParseInt", value); err != nil {
				return 0, err
			}
			n, err := strconv.ParseInt(value.String(), 10, 32)
			return int32(n), err
		},
		IndexOf: func(source, value legacy.Text) (int, error) {
			if err := h.record("IndexOf", source, value); err != nil {
				return 0, err
			}
			return strings.Index(source.String(), value.String()), nil
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			if err := h.record("StartsWith", source, value); err != nil {
				return false, err
			}
			return strings.HasPrefix(source.String(), value.String()), nil
		},
	}
}

func referenceMedalWML() *WAPWMLContext {
	return &WAPWMLContext{HTTPStart: legacy.TextFromString("/base/"), SiteID: legacy.TextFromString("S")}
}

func TestWAPReferenceMedalLiteralPathsAndOrder(t *testing.T) {
	h := &referenceProfileHarness{}
	got, err := RenderWAPReferenceMedal(legacy.TextFromString("U"), legacy.TextFromString("a.gif||/absolute.gif|http://x/y|XinZhang/a|xXinZhang/y|HTTP://x"), legacy.TextFromString("99"), referenceMedalWML(), referenceMedalSteps(h))
	want := `<img src="/base/bbs/medal/a.gif" alt="."/><img src="/absolute.gif" alt="."/><img src="http://x/y" alt="."/><img src="/base/XinZhang/a" alt="."/><img src="/base/xXinZhang/y" alt="."/><img src="/base/bbs/medal/HTTP://x" alt="."/>`
	if err != nil || got.String() != want {
		t.Fatalf("medal path literals changed: got=%q err=%v want=%q", got.String(), err, want)
	}
	wantCalls := []referenceProfileCall{
		{"IsNumeric", []string{"99"}},
		{"IndexOf", []string{"a.gif", "XinZhang"}}, {"StartsWith", []string{"a.gif", "/"}}, {"StartsWith", []string{"a.gif", "http"}}, {"ParseInt", []string{"99"}},
		{"IndexOf", []string{"/absolute.gif", "XinZhang"}}, {"StartsWith", []string{"/absolute.gif", "/"}}, {"ParseInt", []string{"99"}},
		{"IndexOf", []string{"http://x/y", "XinZhang"}}, {"StartsWith", []string{"http://x/y", "/"}}, {"StartsWith", []string{"http://x/y", "http"}}, {"ParseInt", []string{"99"}},
		{"IndexOf", []string{"XinZhang/a", "XinZhang"}}, {"ParseInt", []string{"99"}},
		{"IndexOf", []string{"xXinZhang/y", "XinZhang"}}, {"ParseInt", []string{"99"}},
		{"IndexOf", []string{"HTTP://x", "XinZhang"}}, {"StartsWith", []string{"HTTP://x", "/"}}, {"StartsWith", []string{"HTTP://x", "http"}}, {"ParseInt", []string{"99"}},
	}
	if !reflect.DeepEqual(h.calls, wantCalls) {
		t.Fatalf("medal trace mismatch: got=%#v want=%#v", h.calls, wantCalls)
	}
}

func TestWAPReferenceMedalLimitIncludesExtraImage(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name, limit, parsed string
		count               int
	}{
		{"two-means-three", "2", "2", 3}, {"zero-overwrites-five", "0", "5", 6},
		{"not-numeric-overwrites-five", "bad", "5", 6}, {"negative-stops-after-first", "-1", "-1", 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &referenceProfileHarness{}
			got, err := RenderWAPReferenceMedal(text("U"), text("a|b|c|d|e|f|g"), text(c.limit), referenceMedalWML(), referenceMedalSteps(h))
			want := ""
			for _, name := range []string{"a", "b", "c", "d", "e", "f", "g"}[:c.count] {
				want += `<img src="/base/bbs/medal/` + name + `" alt="."/>`
			}
			want += `<a href="/base/bbs/viewXunZhangALL.aspx?siteid=S&amp;touserid=U">` + "\u66f4\u591a..." + `</a>`
			if err != nil || got.String() != want || h.count("IsNumeric") != 1 || h.count("ParseInt") != c.count {
				t.Fatalf("medal limit/order changed: got=%q err=%v calls=%#v want=%q", got.String(), err, h.calls, want)
			}
			for _, call := range h.calls {
				if call.name == "ParseInt" && !reflect.DeepEqual(call.args, []string{c.parsed}) {
					t.Fatalf("wrong normalized limit: %#v", call)
				}
			}
		})
	}
}

func TestWAPReferenceMedalLiveWMLAfterCallbacks(t *testing.T) {
	h := &referenceProfileHarness{}
	w := referenceMedalWML()
	h.before = func(name string, _ []string) {
		if name == "IndexOf" {
			w.HTTPStart = legacy.TextFromString("/index/")
		}
		if name == "ParseInt" {
			w.HTTPStart, w.SiteID = legacy.TextFromString("/parse/"), legacy.TextFromString("S2")
		}
	}
	got, err := RenderWAPReferenceMedal(nil, legacy.TextFromString("a"), legacy.TextFromString("-1"), w, referenceMedalSteps(h))
	want := `<img src="/index/bbs/medal/a" alt="."/><a href="/parse/bbs/viewXunZhangALL.aspx?siteid=S2&amp;touserid=">` + "\u66f4\u591a..." + `</a>`
	if err != nil || got.String() != want {
		t.Fatalf("WML fields read too early: got=%q err=%v want=%q", got.String(), err, want)
	}
}

func TestWAPReferenceMedalReachedDependenciesAndNullWML(t *testing.T) {
	text := legacy.TextFromString
	for _, money := range []legacy.Text{nil, text(""), text("||")} {
		h := &referenceProfileHarness{}
		p := referenceMedalSteps(h)
		p.ParseInt, p.IndexOf, p.StartsWith = nil, nil, nil
		got, err := RenderWAPReferenceMedal(nil, money, nil, nil, p)
		if err != nil || got == nil || len(got) != 0 || len(h.calls) != 1 || h.calls[0].name != "IsNumeric" {
			t.Fatalf("empty medals reached path/WML/parse: got=%q err=%v calls=%#v", got.String(), err, h.calls)
		}
	}
	t.Run("numeric-always-required", func(t *testing.T) {
		_, err := RenderWAPReferenceMedal(nil, nil, text("0"), nil, WAPReferenceMedalSteps{})
		if !errors.Is(err, ErrWAPReferenceProfilePending) {
			t.Fatalf("numeric missing on empty medals: %v", err)
		}
	})
	t.Run("XinZhang-skips-startswith", func(t *testing.T) {
		p := referenceMedalSteps(&referenceProfileHarness{})
		p.StartsWith = nil
		got, err := RenderWAPReferenceMedal(nil, text("XinZhang/a"), text("9"), referenceMedalWML(), p)
		if err != nil || got.String() != `<img src="/base/XinZhang/a" alt="."/>` {
			t.Fatalf("XinZhang branch reached StartsWith: got=%q err=%v", got.String(), err)
		}
	})
	for _, c := range []struct {
		name, money, limit string
		wantNull           bool
		parseCalls         int
	}{
		{"absolute-needs-no-WML", "/a", "9", false, 1},
		{"relative-dereferences-before-parse", "a", "9", true, 0},
		{"XinZhang-dereferences-before-parse", "XinZhang/a", "9", true, 0},
		{"more-dereferences-after-parse", "/a", "-1", true, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := &referenceProfileHarness{}
			got, err := RenderWAPReferenceMedal(nil, text(c.money), text(c.limit), nil, referenceMedalSteps(h))
			if c.wantNull {
				if !errors.Is(err, legacy.ErrCLRNullString) {
					t.Fatalf("expected reached null WML: %v", err)
				}
			} else if err != nil || got.String() != `<img src="/a" alt="."/>` {
				t.Fatalf("absolute image wrongly needs WML: got=%q err=%v", got.String(), err)
			}
			if h.count("ParseInt") != c.parseCalls {
				t.Fatalf("wrong parse/null order: %#v", h.calls)
			}
		})
	}
}

func TestWAPReferenceMedalPendingAndFailureStops(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name string
		edit func(*WAPReferenceMedalSteps)
	}{
		{"IsNumeric", func(p *WAPReferenceMedalSteps) { p.IsNumeric = nil }},
		{"IndexOf", func(p *WAPReferenceMedalSteps) { p.IndexOf = nil }},
		{"StartsWith", func(p *WAPReferenceMedalSteps) { p.StartsWith = nil }},
		{"ParseInt", func(p *WAPReferenceMedalSteps) { p.ParseInt = nil }},
	} {
		t.Run("missing-"+c.name, func(t *testing.T) {
			p := referenceMedalSteps(&referenceProfileHarness{})
			c.edit(&p)
			_, err := RenderWAPReferenceMedal(text("U"), text("a|b"), text("9"), referenceMedalWML(), p)
			if !errors.Is(err, ErrWAPReferenceProfilePending) {
				t.Fatalf("missing seam must be pending: %v", err)
			}
		})
	}
	failure := errors.New("medal-seam-failed")
	for _, name := range []string{"IsNumeric", "IndexOf", "StartsWith", "ParseInt"} {
		t.Run("failure-"+name, func(t *testing.T) {
			h := &referenceProfileHarness{failName: name, failOccurrence: 1, failure: failure}
			_, err := RenderWAPReferenceMedal(text("U"), text("a|b"), text("9"), referenceMedalWML(), referenceMedalSteps(h))
			if !errors.Is(err, failure) || h.calls[len(h.calls)-1].name != name {
				t.Fatalf("continued after medal failure: err=%v calls=%#v", err, h.calls)
			}
		})
	}
}

func referenceHeadImageSteps(h *referenceProfileHarness) WAPReferenceHeadImageSteps {
	return WAPReferenceHeadImageSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			if err := h.record("IndexOf", source, value); err != nil {
				return 0, err
			}
			return strings.Index(source.String(), value.String()), nil
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			if err := h.record("StartsWith", source, value); err != nil {
				return false, err
			}
			return strings.HasPrefix(source.String(), value.String()), nil
		},
		OrdinalIgnoreCaseStartsWith: func(source, value legacy.Text) (bool, error) {
			if err := h.record("OrdinalStartsWith", source, value); err != nil {
				return false, err
			}
			return strings.HasPrefix(strings.ToLower(source.String()), strings.ToLower(value.String())), nil
		},
	}
}

func TestWAPReferenceHeadImageLiteralNormalization(t *testing.T) {
	text := legacy.TextFromString
	for _, c := range []struct {
		name        string
		start, head legacy.Text
		want        string
	}{
		{"nil-both", nil, nil, "/bbs/head/64.gif"},
		{"trimmed", text(" \t/base/\r\n"), text(" 64.gif \t"), "/base/bbs/head/64.gif"},
		{"filename", text("/base/"), text("a_1-2.gif"), "/base/bbs/head/a_1-2.gif"},
		{"relative-path", text("/base/"), text("album/a.gif"), "/base/album/a.gif"},
		{"leading-slash", text("/base/"), text("/album/a.gif"), "/base/album/a.gif"},
		{"slash-only", text("/base/"), text("/"), "/base/bbs/head/64.gif"},
		{"no-inserted-start-slash", text("base"), text("a.gif"), "basebbs/head/a.gif"},
		{"unsafe-start", text(`/bad"/`), text("a.gif"), "/bbs/head/a.gif"},
		{"quote-head", text("/base/"), text(`a".gif`), "/base/bbs/head/64.gif"},
		{"backslash-head", text("/base/"), text(`a\b.gif`), "/base/bbs/head/64.gif"},
		{"javascript", text("/base/"), text("JaVaScRiPt:x"), "/base/bbs/head/64.gif"},
		{"data", text("/base/"), text("DATA:x"), "/base/bbs/head/64.gif"},
		{"scheme-relative", text("/base/"), text("//x/a"), "/base/bbs/head/64.gif"},
		{"other-http", text("/base/"), text("http://x/a"), "/base/bbs/head/64.gif"},
		{"https-qlogo-not-allowed", text("/base/"), text("https://qzapp.qlogo.cn/a"), "/base/bbs/head/64.gif"},
		{"qlogo-case-and-query", text("/base/"), text("HTTP://QZAPP.QLOGO.CN/a?x=1"), "HTTP://QZAPP.QLOGO.CN/a?x=1"},
		{"dotdot", text("/base/"), text("a..gif"), "/base/bbs/head/64.gif"},
		{"non-ASCII-regex-rejects", text("/base/"), text("\u4e2d.gif"), "/base/bbs/head/64.gif"},
		{"length-160", text("/base/"), text(strings.Repeat("a", 160)), "/base/bbs/head/" + strings.Repeat("a", 160)},
		{"length-161", text("/base/"), text(strings.Repeat("a", 161)), "/base/bbs/head/64.gif"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := RenderWAPReferenceHeadImage(c.start, c.head, referenceHeadImageSteps(&referenceProfileHarness{}))
			if err != nil || got == nil || got.String() != c.want {
				t.Fatalf("head normalization mismatch: got=%q err=%v want=%q", got.String(), err, c.want)
			}
		})
	}
}

func TestWAPReferenceHeadImageCultureOrdinalCallOrder(t *testing.T) {
	h := &referenceProfileHarness{}
	got, err := RenderWAPReferenceHeadImage(legacy.TextFromString("/base/"), legacy.TextFromString("64.gif"), referenceHeadImageSteps(h))
	if err != nil || got.String() != "/base/bbs/head/64.gif" {
		t.Fatalf("unexpected normal head output: %q %v", got.String(), err)
	}
	want := []referenceProfileCall{
		{"IndexOf", []string{"/base/", `"`}}, {"IndexOf", []string{"/base/", `'`}}, {"IndexOf", []string{"/base/", "<"}}, {"IndexOf", []string{"/base/", ">"}},
		{"IndexOf", []string{"64.gif", `"`}}, {"IndexOf", []string{"64.gif", `'`}}, {"IndexOf", []string{"64.gif", "<"}}, {"IndexOf", []string{"64.gif", ">"}}, {"IndexOf", []string{"64.gif", `\`}},
		{"OrdinalStartsWith", []string{"64.gif", "javascript:"}}, {"OrdinalStartsWith", []string{"64.gif", "data:"}},
		{"StartsWith", []string{"64.gif", "//"}},
		{"OrdinalStartsWith", []string{"64.gif", "http://"}}, {"OrdinalStartsWith", []string{"64.gif", "https://"}},
		{"IndexOf", []string{"64.gif", ".."}},
		{"OrdinalStartsWith", []string{"64.gif", "http://qzapp.qlogo.cn/"}},
		{"IndexOf", []string{"64.gif", "/"}},
	}
	if !reflect.DeepEqual(h.calls, want) {
		t.Fatalf("culture/ordinal/short-circuit trace changed: got=%#v want=%#v", h.calls, want)
	}
}

func TestWAPReferenceHeadImageControlledSeamShortCircuits(t *testing.T) {
	text := legacy.TextFromString
	t.Run("culture-startswith-not-Go-prefix", func(t *testing.T) {
		h := &referenceProfileHarness{}
		p := referenceHeadImageSteps(h)
		p.StartsWith = func(source, value legacy.Text) (bool, error) {
			if err := h.record("StartsWith", source, value); err != nil {
				return false, err
			}
			return true, nil
		}
		got, err := RenderWAPReferenceHeadImage(nil, text("64.gif"), p)
		if err != nil || got.String() != "/bbs/head/64.gif" || h.count("OrdinalStartsWith") != 2 || h.count("StartsWith") != 1 {
			t.Fatalf("culture rejection did not short circuit: got=%q err=%v calls=%#v", got.String(), err, h.calls)
		}
	})
	t.Run("culture-quote-zero-rejects", func(t *testing.T) {
		h := &referenceProfileHarness{}
		p := referenceHeadImageSteps(h)
		p.IndexOf = func(source, value legacy.Text) (int, error) {
			_ = h.record("IndexOf", source, value)
			return 0, nil
		}
		got, err := RenderWAPReferenceHeadImage(text("/base/"), nil, p)
		if err != nil || got.String() != "/bbs/head/64.gif" || h.count("IndexOf") != 1 {
			t.Fatalf("IndexOf zero was not rejection: got=%q err=%v calls=%#v", got.String(), err, h.calls)
		}
	})
	t.Run("final-qlogo-check-is-ordinal", func(t *testing.T) {
		h := &referenceProfileHarness{}
		p := referenceHeadImageSteps(h)
		p.OrdinalIgnoreCaseStartsWith = func(source, value legacy.Text) (bool, error) {
			_ = h.record("OrdinalStartsWith", source, value)
			return value.String() == "http://qzapp.qlogo.cn/", nil
		}
		got, err := RenderWAPReferenceHeadImage(nil, text("64.gif"), p)
		if err != nil || got.String() != "64.gif" || h.calls[len(h.calls)-1].name != "OrdinalStartsWith" {
			t.Fatalf("final ordinal seam replaced by lexical/culture test: got=%q err=%v calls=%#v", got.String(), err, h.calls)
		}
	})
}

func TestWAPReferenceHeadImageReachedPendingAndFailure(t *testing.T) {
	text := legacy.TextFromString
	t.Run("nil-default-needs-no-seams", func(t *testing.T) {
		got, err := RenderWAPReferenceHeadImage(nil, nil, WAPReferenceHeadImageSteps{})
		if err != nil || got.String() != "/bbs/head/64.gif" {
			t.Fatalf("nil default reached missing seam: got=%q err=%v", got.String(), err)
		}
	})
	t.Run("rejected-head-needs-no-prefix-seams", func(t *testing.T) {
		p := referenceHeadImageSteps(&referenceProfileHarness{})
		p.StartsWith, p.OrdinalIgnoreCaseStartsWith = nil, nil
		got, err := RenderWAPReferenceHeadImage(nil, text(`a"`), p)
		if err != nil || got.String() != "/bbs/head/64.gif" {
			t.Fatalf("quote rejection reached later seam: got=%q err=%v", got.String(), err)
		}
	})
	for _, c := range []struct {
		name string
		edit func(*WAPReferenceHeadImageSteps)
	}{
		{"IndexOf", func(p *WAPReferenceHeadImageSteps) { p.IndexOf = nil }},
		{"StartsWith", func(p *WAPReferenceHeadImageSteps) { p.StartsWith = nil }},
		{"OrdinalStartsWith", func(p *WAPReferenceHeadImageSteps) { p.OrdinalIgnoreCaseStartsWith = nil }},
	} {
		t.Run("missing-"+c.name, func(t *testing.T) {
			p := referenceHeadImageSteps(&referenceProfileHarness{})
			c.edit(&p)
			_, err := RenderWAPReferenceHeadImage(text("/base/"), text("64.gif"), p)
			if !errors.Is(err, ErrWAPReferenceProfilePending) {
				t.Fatalf("missing reached seam must be Pending: %v", err)
			}
		})
	}
	failure := errors.New("head-seam-failed")
	for _, name := range []string{"IndexOf", "StartsWith", "OrdinalStartsWith"} {
		t.Run("failure-"+name, func(t *testing.T) {
			h := &referenceProfileHarness{failName: name, failOccurrence: 1, failure: failure}
			_, err := RenderWAPReferenceHeadImage(text("/base/"), text("64.gif"), referenceHeadImageSteps(h))
			if !errors.Is(err, failure) || h.calls[len(h.calls)-1].name != name {
				t.Fatalf("continued after head failure: err=%v calls=%#v", err, h.calls)
			}
		})
	}
}
