package auth

import (
	"errors"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPBookListDefaultClassUsesCommonFrameAndRetainsOverride(t *testing.T) {
	for _, action := range []string{"", "class", "unknown"} {
		t.Run(action, func(t *testing.T) {
			s, err := NewWAPBookListState(func() (legacy.Text, error) { return legacy.TextFromString("instance"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.ClassID = legacy.TextFromString("0")
			stop := errors.New("original ShowTip termination")
			tips, reads := 0, 0
			p := WAPBookListPageSteps{
				New: WAPBookListNewSteps{RequestValue: func(name legacy.Text) (legacy.Text, error) {
					reads++
					if name.String() != "action" {
						t.Fatal("class continued past terminal tip", name)
					}
					return legacy.TextFromString(action), nil
				}},
				IsManager: func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
				ClassSteps: WAPBookListClassSteps{ShowTip: func(message, url legacy.Text) error {
					tips++
					if message.String() != "\u65e0\u6b64\u680f\u76eeID" || url.String() != "" {
						t.Fatal("changed original class-zero tip", message, url)
					}
					return stop
				}},
			}
			if err := LoadWAPBookListPage(s, p); err != stop || reads != 1 || tips != 1 {
				t.Fatal("default class not dispatched on original frame", err, reads, tips)
			}
			called := false
			p.Class = func(current *WAPBookListState) error {
				called = current == s
				return stop
			}
			if err := LoadWAPBookListPage(s, p); err != stop || !called || tips != 1 {
				t.Fatal("controlled class override was replaced", err, called, tips)
			}
		})
	}
}
