package auth

import (
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestOrdinaryReplyMissingIntervalStopsBeforeWrites(t *testing.T) {
	for _, omitted := range []bool{false, true} {
		t.Run(map[bool]string{false: "original_zero", true: "missing_interval"}[omitted], func(t *testing.T) {
			instance, limit, interval := "instance-A", "300", "0"
			values := map[string]*string{"InstanceName": &instance, "KL_CheckBBSreCount": &limit, "KL_CheckIPTime": &interval}
			if omitted {
				delete(values, "KL_CheckIPTime")
			}
			settings, err := legacy.NewAppSettings(values)
			if err != nil {
				t.Fatal(err)
			}
			constructed, err := NewWAPBookReplyState(settings.GetAppString)
			if err != nil {
				t.Fatal(err)
			}
			s, p, probe := replyAddContractFixture(t)
			s.CheckIPTime, s.CheckBBSReCount = constructed.CheckIPTime, constructed.CheckBBSReCount
			ipCalls, dailyCalls := 0, 0
			p.IPTime = func(value int64) (bool, error) {
				ipCalls++
				if value != 0 {
					t.Fatal("original zero interval changed", value)
				}
				return false, nil
			}
			p.DailyCount = func(_, _, count, kind legacy.Text) (bool, error) {
				dailyCalls++
				if count.String() != "300" || kind.String() != "bbsre" {
					t.Fatal("original reply count domain changed", count, kind)
				}
				return true, nil
			}
			if err := LoadWAPBookReplyAdd(s, p); err != nil {
				t.Fatal(err)
			}
			if omitted {
				if ipCalls != 0 || dailyCalls != 0 || probe.model != nil || probe.session != nil || len(s.ERROR) == 0 ||
					s.INFO.String() == "OK" || !reflect.DeepEqual(probe.order, []string{"catch"}) {
					t.Fatal("missing interval became zero or reached a business write", ipCalls, dailyCalls, probe.order, s.INFO, s.ERROR)
				}
				return
			}
			if ipCalls != 1 || dailyCalls != 1 || probe.model == nil || len(s.ERROR) != 0 || s.INFO.String() != "OK" ||
				!reflect.DeepEqual(probe.order, []string{"insert", "post", "user", "cache", "visit", "showclass"}) {
				t.Fatal("original configured zero stopped ordinary reply", ipCalls, dailyCalls, probe.order, s.INFO, s.ERROR)
			}
		})
	}
}
