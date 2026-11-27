package httpapp

import (
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPLinkVoteTransferValidatesConfiguredNativePath(t *testing.T) {
	for _, test := range []struct {
		name, target, path string
		valid              bool
	}{
		{name: "native", target: "/link/book_view.html?action=smalltype&siteid=1000&classid=9&id=42", path: "/link/book_view.html", valid: true},
		{name: "wrong native route", target: "/link/book_list.html?action=smalltype&siteid=1000&classid=9&id=42", path: "/link/book_view.html"},
		{name: "external", target: "//attacker.invalid/link/book_view.html?action=smalltype&siteid=1000&classid=9&id=42", path: "/link/book_view.html"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := linkVoteTransferURL(legacy.TextFromString(test.target), test.path)
			if test.valid {
				if err != nil || got == nil || got.Path != test.path || got.RawQuery != "action=smalltype&siteid=1000&classid=9&id=42" {
					t.Fatalf("transfer URL = %#v, err %v", got, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("unexpectedly accepted URL %#v", got)
			}
		})
	}
}
