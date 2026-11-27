package httpapp

import (
	"errors"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceDelOnlineHTTPStoredClockAndThrottle(t *testing.T) {
	x := legacy.TextFromString
	f := LegacyFlow{WAPApplication: &auth.WAPApplicationState{}}
	s := auth.NewWAPAlbumBookListState(x("saved")).WAPLoadBodyState
	s.SiteID, s.DeleteOnlineInterval, s.BLL = x("1000"), x("180"), &struct{}{}
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, legacy.Shanghai())
	deletes := 0
	var failure error
	p := f.referenceDelOnlineSteps(auth.WAPLoadTailSteps{
		Now: func() (time.Time, error) { return now, nil },
		DelOnline: func(owner any, site, interval legacy.Text) error {
			if owner != s.BLL || site.String() != "1000" || interval.String() != "180" {
				t.Fatal("saved owner/arguments")
			}
			deletes++
			return failure
		},
	})
	run := func() {
		t.Helper()
		if err := auth.RunWAPReferenceDelOnlineIfDue(s, p); err != nil {
			t.Fatal(err)
		}
	}
	run()
	value, found, err := f.WAPApplication.Get(x("KL_LastDelOnline_1000"))
	text, ok := value.(legacy.Text)
	if err != nil || !found || !ok || text.String() != "2026/11/10 12:00:00" || deletes != 1 {
		t.Fatal(value, found, err, deletes)
	}
	now = now.Add(5*time.Minute - time.Nanosecond*100)
	run()
	if deletes != 1 {
		t.Fatal("less than five minutes deleted")
	}
	now = now.Add(time.Nanosecond * 100)
	run()
	if deletes != 2 {
		t.Fatal("exact five minutes skipped")
	}
	value, _, _ = f.WAPApplication.Get(x("KL_LastDelOnline_1000"))
	before := value.(legacy.Text).String()
	now = now.Add(5 * time.Minute)
	failure = errors.New("native cleanup denied")
	run()
	value, _, _ = f.WAPApplication.Get(x("KL_LastDelOnline_1000"))
	if deletes != 3 || value.(legacy.Text).String() != before {
		t.Fatal("failed cleanup stamped")
	}
	s.DeleteOnlineInterval = x("0")
	if err := auth.RunWAPReferenceDelOnlineIfDue(s, (LegacyFlow{}).referenceDelOnlineSteps(auth.WAPLoadTailSteps{})); err != nil {
		t.Fatal("zero touched dependencies", err)
	}
}
