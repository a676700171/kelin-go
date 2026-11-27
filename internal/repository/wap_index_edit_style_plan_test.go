package repository

import (
	"errors"
	"math"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWapIndexEditStylePlanConditions(t *testing.T) {
	for _, site := range []int64{0, 1000, -7, math.MinInt64, math.MaxInt64} {
		for _, id := range []int64{0, 73, -7, math.MinInt64, math.MaxInt64} {
			calls := 0
			err := auth.RunWapIndexEditStyle(nil, id, site, auth.WapIndexEditStyleSteps{Execute: func(command auth.WapIndexEditStyleCommand) (int, error) {
				p, err := ParseWapIndexEditStylePlan(command)
				if err != nil {
					t.Fatal(err)
				}
				value, op := "1", "="
				if calls == 1 {
					value, op = "0", "<>"
				}
				want := "UPDATE `wap2_style` SET `style_type`=" + value + " WHERE `ID`" + op + "?"
				if site != 0 {
					want += " AND `siteid`=? AND `issystem`<>1"
				} else {
					want += " AND `issystem`=1"
				}
				if p.Query != want || p.ID != id || p.SiteID != site || p.HasSiteID != (site != 0) || p.Clear != (calls == 1) {
					t.Fatalf("%+v want %s", p, want)
				}
				if strings.Contains(p.Query, ";") {
					t.Fatal("unexpected batch")
				}
				calls++
				return 0, nil
			}})
			if err != nil || calls != 2 {
				t.Fatalf("%v count=%d", err, calls)
			}
		}
	}
}

func TestWapIndexEditStylePlanRejectsUnknownShape(t *testing.T) {
	var sample auth.WapIndexEditStyleCommand
	_ = auth.RunWapIndexEditStyle(nil, 73, 1000, auth.WapIndexEditStyleSteps{Execute: func(c auth.WapIndexEditStyleCommand) (int, error) { sample = c; return 0, errors.New("stop") }})
	mutations := []func(*auth.WapIndexEditStyleCommand){
		func(c *auth.WapIndexEditStyleCommand) { c.CommandType = 0 },
		func(c *auth.WapIndexEditStyleCommand) {
			c.SQL = legacy.TextFromString(auth.WapIndexEditStyleSelectSiteSQL + " ")
		},
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters = c.Parameters[:1] },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[0].Name = "@id" },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[0].SQLType = 8 },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[0].DeclaredSize = 1 },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[0].Size = 1 },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[0].Direction = 2 },
		func(c *auth.WapIndexEditStyleCommand) { c.Parameters[1].Value = 0 },
	}
	for n, mutate := range mutations {
		c := sample
		c.SQL = append(legacy.Text{}, sample.SQL...)
		c.Parameters = append([]auth.WapIndexEditStyleParameter{}, sample.Parameters...)
		mutate(&c)
		if _, err := ParseWapIndexEditStylePlan(c); !errors.Is(err, ErrWapIndexEditStylePlanPending) {
			t.Fatalf("mutation %d: %v", n, err)
		}
	}
}
