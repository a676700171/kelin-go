package auth

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// These injected operations cover ASCII UI delimiters, not native NLS parity.
func layoutUITestCulture() WAPCultureSteps {
	return WAPCultureSteps{
		IndexOf: func(source, value legacy.Text) (int, error) {
			if source == nil || value == nil {
				return 0, legacy.ErrCLRNullString
			}
			return strings.Index(source.String(), value.String()), nil
		},
		StartsWith: func(source, value legacy.Text) (bool, error) {
			if source == nil || value == nil {
				return false, legacy.ErrCLRNullString
			}
			return strings.HasPrefix(source.String(), value.String()), nil
		},
	}
}

func TestWAPLayoutUICurrentUserAndGuestFields(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name, id, want string
		user           any
	}{
		{"guest-id", "0", "777", nil},
		{"guest-name", "1", "\u6e38\u5ba2888", nil},
		{"guest-sex", "2", "", nil},
		{"guest-avatar", "18", "", nil},
		{"guest-avatar-url", "31", "", nil},
		{"typed-nil-guest", "1", "\u6e38\u5ba2888", (*WAPUserModel)(nil)},
		{"member-id-from-context", "0", "777", &WAPUserModel{UserID: 999}},
		{"member-name-from-model", "1", "<b>member</b>", &WAPUserModel{Nickname: text("<b>member</b>")}},
		{"member-female", "2", "\u5973", &WAPUserModel{Sex: 0}},
		{"member-male", "2", "\u7537", &WAPUserModel{Sex: 1}},
		{"member-nonzero-sex", "2", "\u7537", &WAPUserModel{Sex: -1}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &WAPWMLContext{UserID: text("777"), Nickname: text("context-decoy"), User: tc.user}
			got, err := WAPLayoutUIValue(text(tc.id), w, layoutUITestCulture())
			if err != nil || got.String() != tc.want {
				t.Fatal("UI read a different context/model field or invented a guest value", got.String(), err)
			}
		})
	}
}

func TestWAPLayoutUIAvatarKeepsOriginalPathsAndNullDistinction(t *testing.T) {
	text := legacy.TextFromString
	for _, tc := range []struct {
		name string
		head legacy.Text
		url  string
	}{
		{"http-original-case", text("HTTP://example.invalid/A.PNG"), "HTTP://example.invalid/A.PNG"},
		{"relative-path", text("UploadFiles/1000/a.gif"), "/root/UploadFiles/1000/a.gif"},
		{"bare-name", text("43.gif"), "/root/bbs/head/43.gif"},
		{"leading-slash-not-normalized", text("/bbs/head/43.gif"), "/root//bbs/head/43.gif"},
		{"empty-head-not-defaulted", text(""), "/root/bbs/head/"},
		{"null-head", nil, ""},
	} {
		for _, id := range []string{"18", "31"} {
			t.Run(tc.name+"/"+id, func(t *testing.T) {
				w := &WAPWMLContext{HTTPStart: text("/root/"), User: &WAPUserModel{HeadImg: tc.head}}
				got, err := WAPLayoutUIValue(text(id), w, layoutUITestCulture())
				if tc.head == nil && id == "31" {
					if !errors.Is(err, legacy.ErrCLRNullString) {
						t.Fatal("field 31 silently defaulted null headimg", got, err)
					}
					return
				}
				want := tc.url
				if id == "18" && tc.head != nil {
					want = `<img src="` + tc.url + `" alt="` + "\u5934\u50cf" + `"/>`
				}
				if err != nil || got.String() != want {
					t.Fatal("avatar URL/image differs from the literal source branches", got.String(), want, err)
				}
			})
		}
	}
}

func TestWAPLayoutUIPlainRegexAndLiteralSelectors(t *testing.T) {
	text := legacy.TextFromString
	const formatError = "{ui\u683c\u5f0f\u9519\u8bef}"
	for _, tc := range []struct {
		name, source, want, nickname string
	}{
		{"no-ui", "unchanged", "unchanged", "member"},
		{"close-at-zero", "[/ui]prefix[ui]0[/ui]", "[/ui]prefix[ui]0[/ui]", "member"},
		{"multiple-fields", "[ui]0[/ui]|[ui]2[/ui]", "777|\u5973", "member"},
		{"empty-selector-unmatched", "[ui][/ui]", "[ui][/ui]", "member"},
		{"case-sensitive-tag", "[UI]0[/UI]", "[UI]0[/UI]", "member"},
		{"leading-newline-unmatched", "[ui]\n2[/ui]", "[ui]\n2[/ui]", "member"},
		{"spaces-not-normalized-to-field", "[ui] 2 [/ui]", "", "member"},
		{"plus-not-normalized-to-field", "[ui]+2[/ui]", "", "member"},
		{"leading-zero-not-normalized-to-field", "[ui]02[/ui]", "", "member"},
		{"slash-is-not-parameters", "[ui]18/0/2[/ui]", formatError, "member"},
		{"negative-rejected", "[ui]-2[/ui]", formatError, "member"},
		{"int64-overflow", "[ui]9223372036854775808[/ui]", formatError, "member"},
		{"nested-tag-unmatched", "[ui][b]2[/b][/ui]", "[ui][b]2[/b][/ui]", "member"},
		{"replacement-group-not-escaped", "[ui]1[/ui]", "1", "$2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &WAPWMLContext{UserID: text("777"), User: &WAPUserModel{Nickname: text(tc.nickname), Sex: 0}}
			got, err := RenderWAPLayoutUI(text(tc.source), w, layoutUITestCulture())
			if err != nil || got.String() != tc.want {
				t.Fatal("plain regex, numeric guard or literal selector differs", got.String(), tc.want, err)
			}
		})
	}
}

func TestWAPLayoutUIMissingDependenciesAndUnsupportedFieldsStayPending(t *testing.T) {
	text := legacy.TextFromString
	for _, name := range []string{"missing-index", "missing-starts", "wrong-model", "unsupported-3", "unsupported-32"} {
		t.Run(name, func(t *testing.T) {
			culture := layoutUITestCulture()
			w := &WAPWMLContext{UserID: text("777"), User: &WAPUserModel{Nickname: text("member")}}
			source, wantError := "[ui]1[/ui]", ErrWAPLayoutUIPending
			switch name {
			case "missing-index":
				culture.IndexOf = nil
			case "missing-starts":
				culture.StartsWith = nil
			case "wrong-model":
				w.User = struct{ Nickname string }{Nickname: "projection"}
				wantError = ErrWAPLoadBodyPending
			case "unsupported-3":
				source = "[ui]3[/ui]"
			case "unsupported-32":
				source = "[ui]32[/ui]"
			}
			got, err := RenderWAPLayoutUI(text(source), w, culture)
			if got != nil || !errors.Is(err, wantError) {
				t.Fatal("missing UI dependency was swallowed as empty or format-error output", got, err)
			}
		})
	}
}

func TestWAPLayoutUIExceptionsReplaceOnlyRemainingMatches(t *testing.T) {
	text := legacy.TextFromString
	const formatError = "{ui\u683c\u5f0f\u9519\u8bef}"
	for _, name := range []string{"null-context", "null-userid", "later-null-avatar-url", "index-error", "starts-error"} {
		t.Run(name, func(t *testing.T) {
			culture := layoutUITestCulture()
			w := &WAPWMLContext{UserID: text("777"), User: &WAPUserModel{Sex: 0}}
			source, want := "[ui]0[/ui]|[ui]2[/ui]", formatError+"|"+formatError
			controlled := errors.New("controlled UI culture failure")
			var wantError error
			switch name {
			case "null-context":
				w = nil
			case "null-userid":
				w.UserID = nil
			case "later-null-avatar-url":
				source = "[ui]0[/ui]|[ui]31[/ui]|[ui]2[/ui]"
				want = "777|" + formatError + "|" + formatError
			case "index-error":
				culture.IndexOf = func(legacy.Text, legacy.Text) (int, error) { return 0, controlled }
				want, wantError = source, controlled
			case "starts-error":
				culture.StartsWith = func(legacy.Text, legacy.Text) (bool, error) { return false, controlled }
				wantError = controlled
			}
			got, err := RenderWAPLayoutUI(text(source), w, culture)
			if wantError != nil {
				if !errors.Is(err, wantError) || (name == "index-error" && got.String() != want) || (name == "starts-error" && got != nil) {
					t.Fatal("injected culture failure changed its explicit error boundary", got, err)
				}
				return
			}
			if err != nil || got.String() != want {
				t.Fatal("local exception replaced already-rendered output or escaped to the page", got.String(), want, err)
			}
		})
	}
}
