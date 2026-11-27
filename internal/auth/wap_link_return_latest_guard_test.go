package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestWAPLinkReturnLatestCapturedRecordAndClassIdentityGuards(t *testing.T) {
	for _, kind := range []string{"wrong-record", "negative-class", "changed-after-count", "wrong-class-row"} {
		t.Run(kind, func(t *testing.T) {
			f := newLatestGourlFixture()
			switch kind {
			case "wrong-record":
				f.link.ID = 43
			case "negative-class":
				f.link.ClassID = -1
			case "changed-after-count":
				prior := f.steps.SaveCount
				f.steps.SaveCount = func(c WAPLinkReturnLatestCount) error {
					if err := prior(c); err != nil {
						return err
					}
					f.link.ClassID = 9
					return nil
				}
			case "wrong-class-row":
				f.class.ID = 9
			}
			err := runLatestGourl(f)
			if !errors.Is(err, ErrWAPLinkPending) || len(f.redirects) != 0 || f.counter != 1 {
				t.Fatal("captured model/class guard lost committed counter or emitted fallback")
			}
			if kind == "wrong-record" || kind == "negative-class" {
				if len(f.counts) != 0 {
					t.Fatal("foreign loaded DTO reached Count")
				}
			}
			if strings.Contains(strings.Join(f.events, ","), "clear-cookie:") {
				t.Fatal("identity failure cleared SID")
			}
		})
	}
}
