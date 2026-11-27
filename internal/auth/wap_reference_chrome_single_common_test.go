package auth

import (
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

const referenceSingleCommonRetained = "<link rel=\"stylesheet\" href=\"/Template/default/default.css\" type=\"text/css\">\r\n" +
	"<script src=\"/Template/default/js/TouchSlide.1.1.js\"></script>\r\n"
const referenceSingleCommonRemoved = "<script src=\"/Template/default/js/common.js\" defer></script>\r\n"
const referenceSingleCommonPrefix = referenceSingleCommonRetained + referenceSingleCommonRemoved

func TestWAPReferenceChromeSingleCommonPrefixCopy(t *testing.T) {
	x := legacy.TextFromString
	// Include unpaired UTF-16 and a later identical tag to prove byte-order and
	// local-prefix preservation rather than a string-wide replacement.
	suffix := append(legacy.Text{0xd800, 0, 0xdc00}, x(referenceSingleCommonRemoved+"suffix")...)
	css := append(x(referenceSingleCommonPrefix), suffix...)
	original := slices.Clone(css)
	got := referenceDefaultHeadCSS(css)
	want := append(x(referenceSingleCommonRetained), suffix...)
	if !slices.Equal(got, want) || !slices.Equal(css, original) {
		t.Fatal("restored prefix/suffix changed")
	}
	got[0] = 'X'
	if !slices.Equal(css, original) {
		t.Fatal("output aliases cached CSS")
	}
	got = referenceDefaultHeadCSS(css)
	want = slices.Clone(got)
	css[len(css)-1] = 'Y'
	if !slices.Equal(got, want) {
		t.Fatal("cached CSS aliases output")
	}
	if again := referenceDefaultHeadCSS(got); !slices.Equal(again, got) {
		t.Fatal("request-local result is not idempotent")
	}
}

func TestWAPReferenceChromeSingleCommonUnmatched(t *testing.T) {
	x := legacy.TextFromString
	cases := []struct {
		name string
		css  legacy.Text
	}{
		{"nil", nil}, {"empty", x("")}, {"short", x(referenceSingleCommonRetained)},
		{"lf", x(strings.ReplaceAll(referenceSingleCommonPrefix, "\r\n", "\n"))},
		{"leading-space", x(" " + referenceSingleCommonPrefix)},
		{"middle", x("suffix" + referenceSingleCommonPrefix)},
		{"versioned", x(strings.Replace(referenceSingleCommonPrefix, "common.js\"", "common.js?v=day\"", 1))},
		{"attribute", x(strings.Replace(referenceSingleCommonPrefix, " defer>", " defer=\"defer\">", 1))},
		{"first-tag", x(strings.Replace(referenceSingleCommonPrefix, "default.css", "other.css", 1))},
		{"second-tag", x(strings.Replace(referenceSingleCommonPrefix, "TouchSlide.1.1.js", "other.js", 1))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.css)
			got := referenceDefaultHeadCSS(tc.css)
			if (got == nil) != (tc.css == nil) || !slices.Equal(got, before) || !slices.Equal(tc.css, before) {
				t.Fatal("non-exact CSS was changed")
			}
		})
	}
}

func TestWAPReferenceChromeSingleCommonDefaultHead(t *testing.T) {
	x := legacy.TextFromString
	for _, convertCSS := range []bool{false, true} {
		name := "raw"
		if convertCSS {
			name = "converted"
		}
		t.Run(name, func(t *testing.T) {
			w, p := referenceChromeTestSteps()
			suffix := "suffix"
			if convertCSS {
				suffix = "[css]<br/>suffix"
			}
			w.CSS = x(referenceSingleCommonPrefix + suffix)
			before := slices.Clone(w.CSS)
			dayCalls, conversions := 0, 0
			p.Day = func() (legacy.Text, error) { dayCalls++; return x("20261112"), nil }
			p.ToWML = func(v legacy.Text, current *WAPWMLContext) (legacy.Text, error) {
				conversions++
				if current != w || !slices.Equal(w.CSS, before) || v.String() != referenceSingleCommonRetained+suffix {
					t.Fatal("conversion did not receive local CSS with the original context")
				}
				return v, nil
			}
			for request := 0; request < 2; request++ {
				b, err := ShowWAPReferenceTop(x("Title"), w, p)
				if err != nil || !slices.Equal(w.CSS, before) {
					t.Fatal("shared style mutated", err)
				}
				html := b.Text.String()
				if strings.Count(html, "/Template/default/js/common.js") != 1 || !strings.Contains(html, "common.js?v=20261112") ||
					!strings.Contains(html, referenceSingleCommonRetained) || strings.Contains(html, referenceSingleCommonRemoved) {
					t.Fatal("duplicate script or lost retained prefix")
				}
				wantSuffix := suffix
				if convertCSS {
					wantSuffix = strings.ReplaceAll(suffix, "<br/>", "\r\n")
				}
				if !strings.Contains(html, referenceSingleCommonRetained+wantSuffix) {
					t.Fatal("editable suffix was lost")
				}
			}
			wantConversions := 0
			if convertCSS {
				wantConversions = 2
			}
			if dayCalls != 2 || conversions != wantConversions {
				t.Fatal("Day/ToWML call sequence changed", dayCalls, conversions)
			}
		})
	}
}

func TestWAPReferenceChromeSingleCommonBypasses(t *testing.T) {
	x := legacy.TextFromString
	for _, mode := range []string{"custom-head", "wml"} {
		t.Run(mode, func(t *testing.T) {
			w, p := referenceChromeTestSteps()
			w.CSS = x(referenceSingleCommonPrefix + "suffix")
			before := slices.Clone(w.CSS)
			p.Day = nil
			p.KillNone = nil
			conversions := 0
			if mode == "custom-head" {
				w.Ver = nil
				w.GlobalTop = x("CUSTOM")
				p.SiteNumber = func(any, string) (int64, error) { return 1, nil }
				p.ToWML = func(v legacy.Text, current *WAPWMLContext) (legacy.Text, error) {
					conversions++
					if current != w || v.String() != "CUSTOM" || !slices.Equal(current.CSS, before) {
						t.Fatal("custom head context changed")
					}
					return v, nil
				}
			} else {
				w.Ver = x("1")
				p.ToWML = nil
			}
			b, err := ShowWAPReferenceTop(x("Title"), w, p)
			if err != nil || !slices.Equal(w.CSS, before) || strings.Contains(b.Text.String(), "common.js?v=") {
				t.Fatal("non-owned HTML head was changed", err)
			}
			if mode == "custom-head" && (b.Text.String() != "CUSTOM" || w.Ver != nil || conversions != 1) {
				t.Fatal("custom head no longer short-circuits")
			}
			if mode == "wml" && !strings.Contains(b.Text.String(), "<!DOCTYPE wml") {
				t.Fatal("WML head was changed")
			}
		})
	}
}
