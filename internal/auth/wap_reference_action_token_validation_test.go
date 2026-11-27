package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceActionTokenValidationPrecedenceAndOrdinal(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name                  string
		form, query, expected legacy.Text
		valid, fallback       bool
	}{
		{"form-wins", x("Ab"), x("wrong"), x("Ab"), true, false},
		{"empty-falls-back", x(""), x("Ab"), x("Ab"), true, true},
		{"null-falls-back", nil, x("Ab"), x("Ab"), true, true},
		{"ordinal-case", x("ab"), x("Ab"), x("Ab"), false, false},
		{"no-trim", x(" Ab "), x("Ab"), x("Ab"), false, false},
		{"null-request", nil, nil, x(""), false, true},
		{"empty-ordinal-equal", nil, x(""), x(""), true, true},
		{"null-tostring-not-empty", nil, x(""), nil, false, true},
		{"unpaired-UTF16", legacy.Text{0xd800}, nil, legacy.Text{0xd800}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls []string
			p := WAPReferenceActionTokenSteps{
				Get: func(key legacy.Text) (any, error) {
					calls = append(calls, "session")
					if key.String() != "ActionToken:act:obj" {
						t.Fatal(key)
					}
					return new(int), nil
				},
				ToString: func(any) (legacy.Text, error) { calls = append(calls, "string"); return tc.expected, nil },
				NewToken: func() (legacy.Text, error) { t.Fatal("validation generated token"); return nil, nil },
				Set:      func(legacy.Text, any) error { t.Fatal("validation wrote Session"); return nil },
			}
			r := WAPReferenceActionTokenRequestSteps{
				Form: func(name legacy.Text) (legacy.Text, error) {
					calls = append(calls, "form")
					if name.String() != "actiontoken" {
						t.Fatal(name)
					}
					return tc.form, nil
				},
				Query: func(name legacy.Text) (legacy.Text, error) { calls = append(calls, "query"); return tc.query, nil },
			}
			got, err := IsValidWAPReferenceActionToken(x("act"), x("obj"), p, r)
			if err != nil || got != tc.valid {
				t.Fatal(got, err)
			}
			want := []string{"session", "form"}
			if tc.fallback {
				want = append(want, "query")
			}
			if (!tc.fallback && tc.form != nil) || (tc.fallback && tc.query != nil) {
				want = append(want, "string")
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatal(calls, want)
			}
		})
	}
}

func TestWAPReferenceActionTokenMissingSessionStillReadsRequest(t *testing.T) {
	for _, missing := range []any{nil, (*int)(nil)} {
		calls := 0
		got, err := IsValidWAPReferenceActionToken(nil, nil, WAPReferenceActionTokenSteps{Get: func(legacy.Text) (any, error) { return missing, nil }, ToString: func(any) (legacy.Text, error) { t.Fatal("null ToString"); return nil, nil }}, WAPReferenceActionTokenRequestSteps{Form: func(legacy.Text) (legacy.Text, error) { calls++; return nil, nil }, Query: func(legacy.Text) (legacy.Text, error) { calls++; return legacy.TextFromString("token"), nil }})
		if got || err != nil || calls != 2 {
			t.Fatal(got, err, calls)
		}
	}
}

func TestWAPReferenceActionTokenValidationFailureOrder(t *testing.T) {
	for _, stage := range []string{"session", "form", "query", "string"} {
		var calls []string
		stop := errors.New(stage)
		visit := func(name string) error {
			calls = append(calls, name)
			if name == stage {
				return stop
			}
			return nil
		}
		p := WAPReferenceActionTokenSteps{Get: func(legacy.Text) (any, error) { return new(int), visit("session") }, ToString: func(any) (legacy.Text, error) { return legacy.Text{}, visit("string") }}
		r := WAPReferenceActionTokenRequestSteps{Form: func(legacy.Text) (legacy.Text, error) { return nil, visit("form") }, Query: func(legacy.Text) (legacy.Text, error) { return legacy.Text{}, visit("query") }}
		if got, err := IsValidWAPReferenceActionToken(nil, nil, p, r); got || err != stop {
			t.Fatal(got, err)
		}
		if calls[len(calls)-1] != stage {
			t.Fatal(calls)
		}
	}
}

func TestWAPReferenceActionTokenResetReplacesWithoutRead(t *testing.T) {
	var calls []string
	var gotKey legacy.Text
	var stored any
	p := WAPReferenceActionTokenSteps{Get: func(legacy.Text) (any, error) { t.Fatal("reset read Session"); return nil, nil }, ToString: func(any) (legacy.Text, error) { t.Fatal("reset ToString"); return nil, nil }, NewToken: func() (legacy.Text, error) { calls = append(calls, "new"); return legacy.TextFromString("fresh"), nil }, Set: func(key legacy.Text, value any) error {
		calls = append(calls, "set")
		gotKey, stored = key, value
		return nil
	}}
	action, object := make(legacy.Text, 81), make(legacy.Text, 181)
	if err := ResetWAPReferenceActionToken(action, object, p); err != nil {
		t.Fatal(err)
	}
	if len(gotKey) != len("ActionToken:")+80+1+180 || stored.(legacy.Text).String() != "fresh" || !reflect.DeepEqual(calls, []string{"new", "set"}) {
		t.Fatal(gotKey, stored, calls)
	}
	stop := errors.New("random failed")
	p.NewToken = func() (legacy.Text, error) { return nil, stop }
	p.Set = func(legacy.Text, any) error { t.Fatal("wrote after random error"); return nil }
	if err := ResetWAPReferenceActionToken(nil, nil, p); err != stop {
		t.Fatal(err)
	}
}
