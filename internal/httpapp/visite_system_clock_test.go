package httpapp

import (
	"encoding/json"
	"os"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestOriginalVisiteSystemClockAndMidnightException(t *testing.T) {
	raw, err := os.ReadFile("testdata/csharp_visite_system_clock.json")
	if err != nil {
		t.Fatal(err)
	}
	var oracle struct {
		Cases []struct {
			Date             string
			Total, Yesterday int64
			Exception        *string
			Fields           map[string]string
		}
	}
	if err = json.Unmarshal(raw, &oracle); err != nil || len(oracle.Cases) != 24 {
		t.Fatal("original system clock evidence incomplete", err)
	}
	exceptions := 0
	for i, c := range oracle.Cases {
		now, err := time.ParseInLocation("2006-01-02T15:04:05", c.Date, legacy.Shanghai())
		if err != nil {
			t.Fatal(err)
		}
		summary := &repository.VisiteSystemSummary{
			VNowYear: 1, VNowMonth: 2, VPreMonth: 3, VWeek: 4, VToday: 5,
			VYesterday: c.Yesterday, VTotal: c.Total, VTotal1: 8,
			VRegTime: time.Date(2011, 5, 1, 0, 0, 0, 0, legacy.Shanghai()),
		}
		var view render.VisiteSystemIndexPage
		var failure any
		func() {
			defer func() { failure = recover() }()
			view = visiteSystemSummaryView(summary, 3, now)
		}()
		if c.Exception != nil {
			if *c.Exception != "System.DivideByZeroException" || now.Hour() != 0 || failure == nil {
				t.Fatalf("original system clock state %d exception differs: %v / %v", i, c.Exception, failure)
			}
			exceptions++
			continue
		}
		if failure != nil {
			t.Fatalf("unexpected system clock failure %d: %v", i, failure)
		}
		fields := map[string]string{
			"vtotal": view.VTotal, "vtotal1": view.VTotal1, "vnowyear": view.VNowYear,
			"vnowmonth": view.VNowMonth, "vpremonth": view.VPreMonth, "vweek": view.VWeek,
			"vtoday": view.VToday, "vyestaday": view.VYesterday, "vavercount": view.AverageCount,
			"fonline": view.Online, "startcount": view.StartCount, "vtotal2": view.VTotal2,
			"vstarttime": view.VStartTime, "vdatecount": view.DateCount, "vguesstoday": view.GuessToday,
		}
		for name, value := range fields {
			if value != c.Fields[name] {
				t.Fatalf("system clock state %d label %s: %q != original %q", i, name, value, c.Fields[name])
			}
		}
	}
	if exceptions != 6 {
		t.Fatal("original midnight exception coverage incomplete", exceptions)
	}
}
