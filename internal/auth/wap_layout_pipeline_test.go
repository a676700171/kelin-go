package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLayoutReplyStageOrderAndOptIn(t *testing.T) {
	text := legacy.TextFromString
	for _, enabled := range []bool{false, true} {
		for _, code := range []bool{false, true} {
			name := map[bool]string{false: "old", true: "extended"}[enabled] + map[bool]string{false: "-plain", true: "-code"}[code]
			t.Run(name, func(t *testing.T) {
				w := &WAPWMLContext{Ver: text("4"), Lang: text("0"), DefaultLang: text("0"), UserID: text("7"), SiteID: text("1000"), ClassID: text("879")}
				identity := func(v legacy.Text, actual *WAPWMLContext) (legacy.Text, error) {
					if actual != w {
						t.Fatal("WML reference replaced")
					}
					return v, nil
				}
				calls := []string{}
				p := WAPToWMLSteps{IncludeBBSReplies: enabled, StartIntercept: identity, Extend: identity, UBB: identity,
					Simplify: func(v legacy.Text) (legacy.Text, error) { return v, nil }, Traditional: func(v legacy.Text) (legacy.Text, error) { return v, nil },
					IndexOf: func(v, key legacy.Text) (int, error) { return strings.Index(v.String(), key.String()), nil },
					GetCodeWEB: func(legacy.Text, *WAPWMLContext) (legacy.Text, error) {
						calls = append(calls, "code")
						return text("[bbsre=879_100]"), nil
					},
					GetAllMid: func(in WAPMidInput) (legacy.Text, error) {
						if in.WML != w || !reflect.DeepEqual(in.SiteID, w.SiteID) || !reflect.DeepEqual(in.ClassID, w.ClassID) {
							t.Fatal("mid scope replaced")
						}
						calls = append(calls, in.Module.String())
						if in.Module.String() == "bbsre" {
							return in.Source.Replace("[bbsre=879_100]", "9"), nil
						}
						return in.Source, nil
					},
				}
				source := "[bbsre=879_100]"
				if code {
					source = "[code]1[/code]"
				}
				got, err := ToWAPWML(text(source), w, p)
				want := "[bbsre=879_100]"
				if enabled {
					want = "9"
				}
				if err != nil || got.String() != want {
					t.Fatal(got, err, want)
				}
				at := -1
				for n, call := range calls {
					if call == "bbsre" {
						at = n
					}
				}
				if enabled && (at < 1 || calls[at-1] != "bbs" || calls[at+1] != "bbstopic") {
					t.Fatal("reply stage order", calls)
				}
				if !enabled && at != -1 {
					t.Fatal("old pipeline changed", calls)
				}
				calls = nil
				_, err = ToWAPWML(text("plain"), w, p)
				if err != nil {
					t.Fatal(err)
				}
				for _, call := range calls {
					if call == "bbsre" {
						t.Fatal("unrelated old content took the new stage")
					}
				}
				if enabled {
					failure := errors.New("reply read failed")
					p.GetAllMid = func(in WAPMidInput) (legacy.Text, error) {
						if in.Module.String() == "bbsre" {
							return nil, failure
						}
						return in.Source, nil
					}
					got, err = ToWAPWML(text(source), w, p)
					if got != nil || !errors.Is(err, failure) {
						t.Fatal("reply failure swallowed", got, err)
					}
				}
			})
		}
	}
}
