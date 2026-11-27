package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceActionTokenSessionSequence(t *testing.T) {
	x := legacy.TextFromString
	for _, initial := range []any{nil, x(""), x("existing")} {
		value := initial
		var trace []string
		p := WAPReferenceActionTokenSteps{
			Get:      func(key legacy.Text) (any, error) { trace = append(trace, "get:"+key.String()); return value, nil },
			Set:      func(key legacy.Text, v any) error { trace = append(trace, "set:"+key.String()); value = v; return nil },
			ToString: func(v any) (legacy.Text, error) { trace = append(trace, "string"); return v.(legacy.Text), nil },
			NewToken: func() (legacy.Text, error) { trace = append(trace, "new"); return x("new-token"), nil },
		}
		got, err := GetWAPReferenceActionToken(x("bbs_reply_add"), x("568:1000:873"), p)
		want := []string{"get:ActionToken:bbs_reply_add:568:1000:873"}
		if initial != nil {
			want = append(want, "string")
		}
		if initial == nil || len(initial.(legacy.Text)) == 0 {
			want = append(want, "new", "set:ActionToken:bbs_reply_add:568:1000:873", "string")
			if got.String() != "new-token" {
				t.Fatal(got)
			}
		} else {
			want = append(want, "string")
			if got.String() != "existing" {
				t.Fatal(got)
			}
		}
		if err != nil || !reflect.DeepEqual(trace, want) {
			t.Fatal(err, trace, want)
		}
	}
}

func TestWAPReferenceActionTokenKeyUTF16AndFailure(t *testing.T) {
	action, object := make(legacy.Text, 90), make(legacy.Text, 190)
	for i := range action {
		action[i] = 'a'
	}
	for i := range object {
		object[i] = 'o'
	}
	action[79], object[179] = 0xd800, 0xdc00
	key := WAPReferenceActionTokenKey(action, object)
	if len(key) != len("ActionToken:")+80+1+180 || !slices.Contains(key, uint16(0xd800)) || !slices.Contains(key, uint16(0xdc00)) {
		t.Fatal(key)
	}
	if WAPReferenceActionTokenKey(nil, nil).String() != "ActionToken::" {
		t.Fatal("null key components differ")
	}
	stop := errors.New("set failure")
	p := WAPReferenceActionTokenSteps{Get: func(legacy.Text) (any, error) { return nil, nil }, NewToken: func() (legacy.Text, error) { return legacy.TextFromString("token"), nil }, Set: func(legacy.Text, any) error { return stop }, ToString: func(any) (legacy.Text, error) { t.Fatal("ToString after failed Session write"); return nil, nil }}
	if _, err := GetWAPReferenceActionToken(nil, nil, p); !errors.Is(err, stop) {
		t.Fatal(err)
	}
}
