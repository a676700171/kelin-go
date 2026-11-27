package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// These are independent SOURCE flow cases, not native regex/culture or HTTP
// qualification. General regex behavior is supplied explicitly by each probe.
func basePageToHtmEmptyConfig(legacy.Text) (legacy.Text, error) {
	return legacy.Text{}, nil
}

func TestBasePageToHtmValuesIncrement(t *testing.T) {
	x := legacy.TextFromString
	cases := []struct {
		name        string
		input, want legacy.Text
	}{
		{"null-original", nil, nil},
		{"empty-original", legacy.Text{}, legacy.Text{}},
		{"ordinary-plain-text", x("ordinary text 123"), x("ordinary text 123")},
		{"all-seven-ordered-replacements", x("&\"'<>$\r\n"), x("&amp;\u201c\u2018&lt;&gt;$$[br]")},
		{"existing-entities-only-ampersand-pass", x("&lt;&amp;"), x("&amp;lt;&amp;amp;")},
		{"curly-quotes-retained", x("\"\u201c'\u2018"), x("\u201c\u201c\u2018\u2018")},
		{"CRLF-only-not-lone-CR-or-LF", x("\r\n\r\n\rX\n"), x("[br][br]\rX\n")},
		{"dollar-is-literal-doubled", x("$1$$"), x("$$1$$$$")},
		{"lone-surrogates-and-supplementary-units", legacy.Text{0xd800, '&', 0xd83d, 0xde00, 0xdc00}, legacy.Text{0xd800, '&', 'a', 'm', 'p', ';', 0xd83d, 0xde00, 0xdc00}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BasePageToHtm(tc.input, BasePageToHtmSteps{Config: basePageToHtmEmptyConfig})
			if err != nil || !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v error %v want %#v", got, err, tc.want)
			}
		})
	}
	t.Run("empty-input-skips-all-dependencies", func(t *testing.T) {
		for _, input := range []legacy.Text{nil, {}} {
			got, err := BasePageToHtm(input, BasePageToHtmSteps{})
			if err != nil || !reflect.DeepEqual(got, input) {
				t.Fatal("empty input reached missing configuration")
			}
		}
	})
	t.Run("result-does-not-alias-original", func(t *testing.T) {
		input := x("unchanged")
		got, err := BasePageToHtm(input, BasePageToHtmSteps{Config: basePageToHtmEmptyConfig})
		if err != nil {
			t.Fatal(err)
		}
		got[0] = 'X'
		if !textEqual(input, "unchanged") {
			t.Fatal("returned string mutated original input")
		}
	})
}

func TestBasePageToHtmConfigIncrement(t *testing.T) {
	x := legacy.TextFromString
	failure := errors.New("ordinary ConfigurationManager exception")
	pending := fmt.Errorf("unsupported settings: %w", legacy.ErrAppSettingsPending)
	cases := []struct {
		name   string
		config func(legacy.Text) (legacy.Text, error)
		input  legacy.Text
		want   legacy.Text
		err    error
	}{
		{"nil-lookup-pending", nil, x("<&"), nil, legacy.ErrAppSettingsPending},
		{"ordinary-lookup-exception-becomes-empty", func(legacy.Text) (legacy.Text, error) { return x("must not be used"), failure }, x("<&"), x("&lt;&amp;"), nil},
		{"null-config-becomes-empty", func(legacy.Text) (legacy.Text, error) { return nil, nil }, x("<&"), x("&lt;&amp;"), nil},
		{"empty-config-skips-regex", basePageToHtmEmptyConfig, x("<&"), x("&lt;&amp;"), nil},
		{"wrapped-settings-pending-never-caught", func(legacy.Text) (legacy.Text, error) { return x("ignored"), pending }, x("<&"), nil, legacy.ErrAppSettingsPending},
		{"configured-neutral-literal-really-replaces", func(legacy.Text) (legacy.Text, error) { return x("12"), nil }, x("1212"), x("**"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := BasePageToHtm(tc.input, BasePageToHtmSteps{Config: tc.config})
			if !reflect.DeepEqual(got, tc.want) || !errors.Is(err, tc.err) || tc.err != nil && !errors.Is(err, ErrBasePageToHtmPending) {
				t.Fatalf("config result %#v error %v", got, err)
			}
		})
	}
	t.Run("fresh-complete-lookup-on-every-nonempty-call", func(t *testing.T) {
		calls := 0
		p := BasePageToHtmSteps{Config: func(key legacy.Text) (legacy.Text, error) {
			if !textEqual(key, "KL_In") {
				t.Fatal("wrong configuration key")
			}
			calls++
			if calls == 1 {
				return x("12"), nil
			}
			return x("34"), nil
		}}
		first, err := BasePageToHtm(x("12 34"), p)
		if err != nil || !textEqual(first, "* 34") {
			t.Fatal("first configured literal was not applied")
		}
		second, err := BasePageToHtm(x("12 34"), p)
		if err != nil || !textEqual(second, "12 *") || calls != 2 {
			t.Fatal("configuration cached across calls")
		}
	})
}

func basePageToHtmReplaceCases() [][4]string {
	return [][4]string{
		{"ampersand", "&", "&amp;", "&\"'<>$\r\n"},
		{"double-quote", "\"", "\u201c", "&amp;\"'<>$\r\n"},
		{"apostrophe", "'", "\u2018", "&amp;\u201c'<>$\r\n"},
		{"less-than", "<", "&lt;", "&amp;\u201c\u2018<>$\r\n"},
		{"greater-than", ">", "&gt;", "&amp;\u201c\u2018&lt;>$\r\n"},
		{"dollar", "$", "$$", "&amp;\u201c\u2018&lt;&gt;$\r\n"},
		{"CRLF", "\r\n", "[br]", "&amp;\u201c\u2018&lt;&gt;$$\r\n"},
	}
}

func TestBasePageToHtmReplaceIncrement(t *testing.T) {
	x := legacy.TextFromString
	failure := errors.New("String.Replace SOURCE failure")
	cases := basePageToHtmReplaceCases()
	for stop, tc := range cases {
		t.Run("failure-"+tc[0], func(t *testing.T) {
			calls := 0
			p := BasePageToHtmSteps{
				Config: func(legacy.Text) (legacy.Text, error) {
					t.Fatal("escape failure reached configuration")
					return nil, nil
				},
				Replace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
					i := calls
					calls++
					if !textEqual(value, cases[i][3]) || !textEqual(old, cases[i][1]) || !textEqual(replacement, cases[i][2]) {
						t.Fatal("replacement order or completed local prefix changed")
					}
					if i == stop {
						return x("failed adapter output"), failure
					}
					return basePageToHtmLiteralReplace(value, old, replacement)
				},
			}
			got, err := BasePageToHtm(x(cases[0][3]), p)
			if err != failure || got != nil || calls != stop+1 {
				t.Fatalf("escape error %v calls %d", err, calls)
			}
		})
	}
	t.Run("seven-replacements-before-config-before-regex", func(t *testing.T) {
		var events []string
		p := BasePageToHtmSteps{
			Replace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
				i := len(events)
				if i >= 7 || !textEqual(value, cases[i][3]) || !textEqual(old, cases[i][1]) || !textEqual(replacement, cases[i][2]) {
					t.Fatal("seven literal call sites changed")
				}
				events = append(events, cases[i][0])
				return basePageToHtmLiteralReplace(value, old, replacement)
			},
			Config: func(key legacy.Text) (legacy.Text, error) {
				if len(events) != 7 || !textEqual(key, "KL_In") {
					t.Fatal("configuration acquired before seventh replacement")
				}
				events = append(events, "config")
				return x("probe"), nil
			},
			RegexReplace: func(value, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
				if len(events) != 8 || !textEqual(value, "&amp;\u201c\u2018&lt;&gt;$$[br]") || !textEqual(pattern, "probe") || !textEqual(replacement, "*") || options != 1 {
					t.Fatal("regex arguments/order differ")
				}
				events = append(events, "regex")
				return value, nil
			},
		}
		got, err := BasePageToHtm(x(cases[0][3]), p)
		if err != nil || !textEqual(got, "&amp;\u201c\u2018&lt;&gt;$$[br]") || len(events) != 9 {
			t.Fatal("complete replacement sequence changed")
		}
	})
	t.Run("native-wrapper-outside-regex-catch-escapes", func(t *testing.T) {
		native := &BasePageToHtmNativeRegexException{Cause: failure}
		got, err := BasePageToHtm(x("input"), BasePageToHtmSteps{Replace: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, native }})
		if err != native || got != nil {
			t.Fatal("outer catch incorrectly swallowed a replacement failure")
		}
	})
	t.Run("null-replacement-success-is-pending", func(t *testing.T) {
		got, err := BasePageToHtm(x("input"), BasePageToHtmSteps{Replace: func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) { return nil, nil }})
		if got != nil || !errors.Is(err, ErrBasePageToHtmPending) {
			t.Fatal("impossible null String.Replace output accepted")
		}
	})
}

func TestBasePageToHtmRegexIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("ordered-pipe-split-keeps-all-empty-patterns", func(t *testing.T) {
		var patterns []legacy.Text
		p := BasePageToHtmSteps{
			Config: func(legacy.Text) (legacy.Text, error) { return x("|first||last|"), nil },
			RegexReplace: func(value, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
				if pattern == nil || !textEqual(replacement, "*") || options != 1 {
					t.Fatal("empty pattern or regex constants changed")
				}
				patterns = append(patterns, pattern)
				return value, nil
			},
		}
		got, err := BasePageToHtm(x("input"), p)
		if err != nil || !textEqual(got, "input") || !reflect.DeepEqual(patterns, []legacy.Text{x(""), x("first"), x(""), x("last"), x("")}) {
			t.Fatalf("split result %#v error %v", patterns, err)
		}
	})
	t.Run("native-exception-retains-prior-success-and-continues", func(t *testing.T) {
		calls := 0
		p := BasePageToHtmSteps{
			Config: func(legacy.Text) (legacy.Text, error) { return x("first|bad|last"), nil },
			RegexReplace: func(value, pattern, _ legacy.Text, _ int32) (legacy.Text, error) {
				calls++
				switch calls {
				case 1:
					return x("prior success"), nil
				case 2:
					if !textEqual(value, "prior success") || !textEqual(pattern, "bad") {
						t.Fatal("second pattern lost earlier success")
					}
					value[0] = 'X'
					return x("failed output"), &BasePageToHtmNativeRegexException{Cause: errors.New("native regex execution exception")}
				case 3:
					if !textEqual(value, "prior success") || !textEqual(pattern, "last") {
						t.Fatal("caught call overwrote the pre-call current string")
					}
					return x("final success"), nil
				default:
					t.Fatal("extra regex call")
					return nil, nil
				}
			},
		}
		got, err := BasePageToHtm(x("input"), p)
		if err != nil || !textEqual(got, "final success") || calls != 3 {
			t.Fatal("native catch did not continue locally")
		}
	})
	t.Run("wrapped-native-exception-is-local-catch", func(t *testing.T) {
		p := BasePageToHtmSteps{
			Config: func(legacy.Text) (legacy.Text, error) { return x("bad"), nil },
			RegexReplace: func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) {
				return x("not committed"), fmt.Errorf("adapter: %w", &BasePageToHtmNativeRegexException{Cause: errors.New("qualified native exception")})
			},
		}
		got, err := BasePageToHtm(x("<&"), p)
		if err != nil || !textEqual(got, "&lt;&amp;") {
			t.Fatal("wrapped native exception changed pre-call value")
		}
	})
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"unclassified-tool-error-not-caught", errors.New("regex transport/tool error")},
		{"terminal-signal-not-caught", errors.New("terminal CLR/runtime signal")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			p := BasePageToHtmSteps{
				Config: func(legacy.Text) (legacy.Text, error) { return x("first|unreached"), nil },
				RegexReplace: func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) {
					calls++
					return x("failed output"), tc.err
				},
			}
			got, err := BasePageToHtm(x("input"), p)
			if got != nil || err != tc.err || calls != 1 {
				t.Fatal("unclassified failure fabricated filtering success")
			}
		})
	}
	t.Run("null-regex-success-is-pending", func(t *testing.T) {
		p := BasePageToHtmSteps{
			Config:       func(legacy.Text) (legacy.Text, error) { return x("first"), nil },
			RegexReplace: func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) { return nil, nil },
		}
		got, err := BasePageToHtm(x("input"), p)
		if got != nil || !errors.Is(err, ErrBasePageToHtmPending) {
			t.Fatal("missing regex implementation accepted null success")
		}
	})
	t.Run("Go-panic-is-not-native-System-Exception", func(t *testing.T) {
		failure := errors.New("Go adapter panic")
		defer func() {
			if recover() != failure {
				t.Fatal("Go panic was swallowed or changed")
			}
		}()
		p := BasePageToHtmSteps{
			Config:       func(legacy.Text) (legacy.Text, error) { return x("first"), nil },
			RegexReplace: func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) { panic(failure) },
		}
		_, _ = BasePageToHtm(x("input"), p)
	})
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"own-pending-overrides-native-wrapper", ErrBasePageToHtmPending},
		{"settings-pending-overrides-native-wrapper", legacy.ErrAppSettingsPending},
		{"WAP-regex-pending-overrides-native-wrapper", legacy.ErrWAPFilterPatternPending},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := BasePageToHtmSteps{
				Config: func(legacy.Text) (legacy.Text, error) { return x("first"), nil },
				RegexReplace: func(legacy.Text, legacy.Text, legacy.Text, int32) (legacy.Text, error) {
					return nil, &BasePageToHtmNativeRegexException{Cause: tc.err}
				},
			}
			got, err := BasePageToHtm(x("input"), p)
			if got != nil || !errors.Is(err, tc.err) {
				t.Fatal("typed missing support swallowed as native failure")
			}
		})
	}
}

func TestBasePageToHtmLiteralDomainIncrement(t *testing.T) {
	x := legacy.TextFromString
	cases := []struct {
		name                 string
		input, pattern, want legacy.Text
		pending              bool
	}{
		{"digit-literal-nonoverlapping", x("12 1212"), x("12"), x("* **"), false},
		{"neutral-punctuation-literal", x("-_=-_"), x("-_"), x("*=*"), false},
		{"unmatched-literal-retains-input", x("ordinary"), x("99"), x("ordinary"), false},
		{"literal-lone-surrogate", legacy.Text{0xd800, 'a', 0xd800}, legacy.Text{0xd800}, x("*a*"), false},
		{"two-empty-patterns-are-not-skipped", x("ab"), x("|"), x("***a***b***"), false},
		{"empty-pattern-advances-UTF16-units", legacy.Text{0xd800, 0xdc00, 0xdc01}, x("|"), legacy.Text{'*', '*', '*', 0xd800, '*', '*', '*', 0xdc00, '*', '*', '*', 0xdc01, '*', '*', '*'}, false},
		{"alphabetic-current-culture-is-pending", x("UPDATE"), x("update"), nil, true},
		{"general-dot-is-pending", x("input"), x("."), nil, true},
		{"escaped-class-is-pending", x("123"), x("\\d"), nil, true},
		{"invalid-pattern-not-fake-native-exception", x("input"), x("["), nil, true},
		{"non-ASCII-casing-is-pending", x("\u4e2d"), x("\u4e2d"), nil, true},
		{"literal-LF-not-CRLF-pattern", x("a\nb"), x("\n"), x("a*b"), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := BasePageToHtmSteps{Config: func(legacy.Text) (legacy.Text, error) { return tc.pattern, nil }}
			got, err := BasePageToHtm(tc.input, p)
			if !reflect.DeepEqual(got, tc.want) || errors.Is(err, ErrBasePageToHtmPending) != tc.pending || !tc.pending && err != nil {
				t.Fatalf("literal domain result %#v error %v want %#v", got, err, tc.want)
			}
		})
	}
}

func TestBasePageToHtmSnapshotsIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("config-and-all-split-patterns-are-snapshots", func(t *testing.T) {
		config := legacy.Text{0xd800, '|', '2'}
		calls := 0
		p := BasePageToHtmSteps{
			Config: func(legacy.Text) (legacy.Text, error) { return config, nil },
			RegexReplace: func(value, pattern, _ legacy.Text, _ int32) (legacy.Text, error) {
				calls++
				if calls == 1 {
					if !reflect.DeepEqual(pattern, legacy.Text{0xd800}) {
						t.Fatal("lone-surrogate pattern decoded through UTF-8")
					}
					config[2], pattern[0] = '9', 'X'
				} else if calls != 2 || !textEqual(pattern, "2") {
					t.Fatal("later pattern changed through returned config alias")
				}
				return value, nil
			},
		}
		got, err := BasePageToHtm(x("input"), p)
		if err != nil || calls != 2 || !textEqual(got, "input") {
			t.Fatal("config/pattern snapshot flow failed")
		}
	})
	t.Run("regex-results-and-arguments-never-alias-current", func(t *testing.T) {
		var previous, returned legacy.Text
		calls := 0
		p := BasePageToHtmSteps{
			Config: func(legacy.Text) (legacy.Text, error) { return x("first|last"), nil },
			RegexReplace: func(value, _, _ legacy.Text, _ int32) (legacy.Text, error) {
				calls++
				if calls == 1 {
					previous = x("stage")
					return previous, nil
				}
				previous[0] = 'X'
				if !textEqual(value, "stage") {
					t.Fatal("previous callback result mutated current string")
				}
				returned = value
				return value, nil
			},
		}
		got, err := BasePageToHtm(x("input"), p)
		if err != nil || calls != 2 || !textEqual(got, "stage") {
			t.Fatal("regex result snapshot failed")
		}
		returned[0] = 'Y'
		if !textEqual(got, "stage") {
			t.Fatal("final output aliased adapter-owned string")
		}
	})
	t.Run("replacement-arguments-and-results-are-snapshots", func(t *testing.T) {
		input := x("value")
		var previous legacy.Text
		calls := 0
		p := BasePageToHtmSteps{
			Config: basePageToHtmEmptyConfig,
			Replace: func(value, old, replacement legacy.Text) (legacy.Text, error) {
				calls++
				if previous != nil {
					previous[0] = 'X'
				}
				if !textEqual(value, "value") {
					t.Fatal("previous replacement result or caller input aliased current")
				}
				old[0], replacement[0] = 'X', 'Y'
				previous = value
				return value, nil
			},
		}
		got, err := BasePageToHtm(input, p)
		if err != nil || calls != 7 || !textEqual(input, "value") || !textEqual(got, "value") {
			t.Fatal("replacement snapshots changed")
		}
		previous[0] = 'Z'
		if !textEqual(got, "value") {
			t.Fatal("returned output aliases final replacement")
		}
	})
}
