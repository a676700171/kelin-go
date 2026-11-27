package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestWAPLatestLinkSelfFunctionUsesLatestTrialRule(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("tip ends response")
	for _, tc := range []struct {
		name, functions string
		active          bool
		features        []string
		page            int64
		wantCalls       []string
		wantErr         error
	}{
		{"inactive-first", "", false, []string{"lin", "trial"}, 1, []string{"index"}, nil},
		{"inactive-third", "", false, []string{"lin", "trial"}, 3, []string{"index"}, nil},
		{"missing-first", "website", true, []string{"website"}, 1, []string{"index"}, nil},
		{"missing-third", "website|trial", true, []string{"website", "trial"}, 3, []string{"index"}, nil},
		{"trial-second", "lin|trial", true, []string{"lin", "trial"}, 2, []string{"index"}, nil},
		{"trial-third", "lin|trial", true, []string{"lin", "trial"}, 3, []string{"index", "reg", "tip"}, stop},
		{"substring-and-lowercase", "xliny|trial", true, []string{"XLInY", "trial"}, 3, []string{"index", "reg", "tip"}, stop},
		{"formal-third", "lin", true, []string{"lin"}, 3, []string{"index", "reg"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
			s.SelfAuthorization = WAPSelfAuthorizationState{
				Active: tc.active,
				Claims: licensing.SelfClaims{Features: tc.features},
			}
			var calls []string
			p := WAPCheckFunctionSteps{
				Function: func() (legacy.Text, error) { t.Fatal("external function owner read"); return nil, nil },
				GetLang:  func(legacy.Text) (legacy.Text, error) { t.Fatal("latest tip translated"); return nil, nil },
				IndexOf: func(source, fun legacy.Text) (int, error) {
					calls = append(calls, "index")
					if source == nil || source.String() != tc.functions || fun.String() != "lin" {
						t.Fatal("verified function marker changed", source, fun)
					}
					return strings.Index(source.String(), fun.String()), nil
				},
				Registration: func() (legacy.Text, error) {
					calls = append(calls, "reg")
					return ReadWAPSelfRegistration(s)
				},
				TrialMessage: x("provided trial tip"),
				ShowTip: func(message, back legacy.Text) error {
					calls = append(calls, "tip")
					if message.String() != "provided trial tip" || back == nil || back.String() != "" {
						t.Fatal("latest tip arguments changed", message, back)
					}
					return stop
				},
			}
			if err := CheckWAPLatestLinkSelfFunction(s, x("lin"), tc.page, p); err != tc.wantErr || !slices.Equal(calls, tc.wantCalls) {
				t.Fatalf("got err=%v calls=%v; want err=%v calls=%v", err, calls, tc.wantErr, tc.wantCalls)
			}
		})
	}
}

func TestWAPLatestLinkSelfFunctionPropagatesOwnerErrors(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("owner error")
	s := &WAPLoadBodyState{SIDReadState: &SIDReadState{}}
	s.SelfAuthorization = WAPSelfAuthorizationState{Active: true, Claims: licensing.SelfClaims{Features: []string{"lin", "trial"}}}
	for _, stage := range []string{"index", "registration", "tip"} {
		t.Run(stage, func(t *testing.T) {
			p := WAPCheckFunctionSteps{
				IndexOf: func(_, _ legacy.Text) (int, error) {
					if stage == "index" {
						return 0, stop
					}
					return 0, nil
				},
				Registration: func() (legacy.Text, error) {
					if stage == "index" {
						t.Fatal("registration called after index error")
					}
					if stage == "registration" {
						return nil, stop
					}
					return x("0"), nil
				},
				ShowTip: func(message, back legacy.Text) error {
					if stage != "tip" {
						t.Fatal("tip called after earlier owner error")
					}
					if !strings.HasPrefix(message.String(), "<!--listS-->") ||
						!strings.HasSuffix(message.String(), "<!--listE-->") ||
						back == nil || back.String() != "" {
						t.Fatal("missing original latest fallback tip", message, back)
					}
					return stop
				},
			}
			if err := CheckWAPLatestLinkSelfFunction(s, x("lin"), 3, p); err != stop {
				t.Fatal("error propagation changed", err)
			}
		})
	}
}
