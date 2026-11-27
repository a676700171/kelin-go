package repository

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPNativeVcountVisitWriteRolloverExpressionAssociation(t *testing.T) {
	const base = "update vcount set vtoday=vtoday+1,vtotal=vtotal+1,vnowmonth=vnowmonth+1,vnowyear=vnowyear+1,vweek=vweek+1 where vuser='wap'"
	for _, branch := range []struct{ same, rollover, hybrid string }{
		{"vtoday=vtoday+1,vtotal=vtotal+1", "vtoday=1,vyestaday=12,vtotal=vtotal+1,vdate='2026-10-31 00:00:00'", "vtoday=vtoday+1,vyestaday=12,vtotal=vtotal+1,vdate='2026-10-31 00:00:00'"},
		{"vnowmonth=vnowmonth+1", "vpremonth=12,vnowmonth=1,vmonth='10'", "vpremonth=12,vnowmonth=vnowmonth+1,vmonth='10'"},
		{"vnowyear=vnowyear+1", "vnowyear=1,vyear='2026'", "vnowyear=vnowyear+1,vyear='2026'"},
		{"vweek=vweek+1", "vweek=1,vweeknum='44'", "vweek=vweek+1,vweeknum='44'"},
	} {
		t.Run(branch.same, func(t *testing.T) {
			for _, source := range []string{base, strings.Replace(base, branch.same, branch.rollover, 1)} {
				if _, err := planVcountVisitWrite(legacy.TextFromString(source)); err != nil {
					t.Fatal("original same-period/rollover branch rejected", err)
				}
			}
			column, _, _ := strings.Cut(branch.same, "=")
			for _, source := range []string{
				strings.Replace(base, branch.same, branch.hybrid, 1),
				strings.Replace(base, branch.same, column+"=1", 1),
			} {
				if _, err := planVcountVisitWrite(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
					t.Fatal("non-original hybrid reset/increment branch admitted", source, err)
				}
			}
		})
	}
}
