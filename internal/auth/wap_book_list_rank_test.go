package auth

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func bookRankFixture() (*WAPBookListRankState, WAPBookListRankSteps) {
	x := legacy.TextFromString
	s := NewWAPBookListRankState(x("instance"))
	s.Class = &WAPClassModel{IsModel: 10, SmallImg: x(strings.Repeat("|", 19) + "[stype]|tail")}
	s.Site = &WAPUserModel{MaxPerPageDefault: 7}
	s.SiteID, s.ClassID, s.HTTPStart, s.Ver, s.Lang = x("1000"), x("0"), x("http://local/"), x("5"), x("0")
	p := WAPBookListRankSteps{IsNumeric: legacy.CLRIsNumericZhCN, NewUser: func(legacy.Text) (any, error) { return "owner", nil },
		Count: func(any, legacy.Text) (int64, error) { return 25, nil }, CheckCurrentPage: WAPCheckCurrentPage,
		LinkTOP: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return x("pager-top"), nil
		},
		Link: func(legacy.Text, legacy.Text, int64, int64, int64, legacy.Text) (legacy.Text, error) {
			return x("pager"), nil
		}}
	return s, p
}

func TestWAPBookListRankSelections20261111(t *testing.T) {
	for _, stype := range []string{"0", "1", "2", "3", "4", "5", "", "abc", "00", "6"} {
		t.Run("stype_"+stype, func(t *testing.T) {
			s, p := bookRankFixture()
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				if name.String() == "stype" {
					return legacy.TextFromString(stype), nil
				}
				return legacy.TextFromString(""), nil
			}
			calls := 0
			p.GetList = func(owner any, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*WAPLayoutUserModel, error) {
				calls++
				selected := s.SType.String()
				want := map[string]string{"0": "bbsCount", "1": "bbsreCount", "2": "money", "3": "expr", "4": "zoneCount", "5": "TJCount"}[selected]
				if owner != "owner" || size != 10 || page != 1 || where.String() != " siteid=1000" || fields.String() != "*" || order.String() != want || total != 25 || direction != 1 {
					t.Fatal("original tuple", owner, size, page, where, fields, order, total, direction)
				}
				return []*WAPLayoutUserModel{NewWAPLayoutUserModel()}, nil
			}
			if err := LoadWAPBookListRankBody(s, p); err != nil {
				t.Fatal(err)
			}
			wantCalls := 1
			if stype == "00" || stype == "6" {
				wantCalls = 0
			}
			if calls != wantCalls || s.DownLink.String() != "" || s.Index != 0 || s.LinkTOP.String() != "pager-top" || s.LinkURL.String() != "pager" {
				t.Fatal(calls, s)
			}
		})
	}
}

func TestWAPBookListRankLazyAndFailures20261111(t *testing.T) {
	for _, kind := range []string{"stale-total", "parse", "factory", "pending", "class-page", "site-page"} {
		t.Run(kind, func(t *testing.T) {
			s, p := bookRankFixture()
			p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
				v := ""
				if name.String() == "stype" {
					v = "00"
					if kind == "stale-total" {
						v = "3"
					}
				}
				if name.String() == "getTotal" && kind == "stale-total" {
					v = "11"
				}
				if name.String() == "page" && kind == "stale-total" {
					v = "2"
				}
				if name.String() == "page" && kind == "parse" {
					v = "bad"
				}
				return legacy.TextFromString(v), nil
			}
			if kind == "stale-total" {
				p.Count = nil
				p.GetList = func(_ any, size, page int64, where, fields, order legacy.Text, total, direction int64) ([]*WAPLayoutUserModel, error) {
					if size != 10 || page != 2 || total != 11 || order.String() != "expr" || direction != 1 {
						t.Fatal("stale total not passed through", size, page, total, order, direction)
					}
					return nil, nil
				}
			}
			if kind == "factory" {
				p.NewUser = func(legacy.Text) (any, error) { return nil, errors.New("native failure") }
			}
			if kind == "pending" {
				p.NewUser = nil
			}
			if kind == "class-page" {
				s.Site = nil
			}
			if kind == "site-page" {
				s.Class.IsModel = 0
			}
			err := LoadWAPBookListRankBody(s, p)
			if kind == "pending" {
				if !errors.Is(err, ErrWAPBookListRankPending) || s.ERROR.String() != "" {
					t.Fatal(err, s.ERROR)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if kind == "factory" || kind == "parse" {
				if s.ERROR.String() != "Operation failed." {
					t.Fatal(s.ERROR)
				}
				return
			}
			if s.ERROR.String() != "" {
				t.Fatal(s.ERROR)
			}
			if kind == "stale-total" && (s.Total != 11 || s.CurrentPage != 2 || s.Index != 10) {
				t.Fatal(s.Total, s.CurrentPage, s.Index)
			}
			if kind == "site-page" && s.PageSize != 7 {
				t.Fatal(s.PageSize)
			}
		})
	}
	s, _ := bookRankFixture()
	base := WAPHomepageSteps{Bootstrap: WAPBootstrapSteps{CloseTip: func() (legacy.Text, error) { return legacy.TextFromString("closed"), nil }}}
	base.Body.Response = func() (*WAPPageResponse, error) {
		return &WAPPageResponse{
			Set: func(WAPResponseProperty) error { return nil }, Write: func(legacy.Text) error { return nil }, End: func() error { return nil },
		}, nil
	}
	if err := LoadWAPBookListRank(s, base, WAPBookListRankSteps{}); err != nil {
		t.Fatal("stopped lifecycle entered rank body", err)
	}
	for _, raw := range []string{"bad", "9223372036854775808"} {
		s, p := bookRankFixture()
		p.RequestValue = func(name legacy.Text) (legacy.Text, error) {
			if name.String() == "getTotal" {
				return legacy.TextFromString(raw), nil
			}
			return legacy.TextFromString("0"), nil
		}
		if err := LoadWAPBookListRankBody(s, p); err != nil || s.ERROR.String() != "Operation failed." {
			t.Fatal("original invalid total catch", raw, err, s.ERROR)
		}
	}
}

func rankDatasetRow() *WAPCounterRow {
	x := legacy.TextFromString
	r := &WAPCounterRow{Cells: map[string]any{}}
	for _, name := range strings.Fields("username nickname managerlvl city mobile isonline headimg remark idname") {
		r.Cells[name] = x(name)
	}
	for i, name := range strings.Fields("userid sex money expr bbsCount bbsReCount zoneCount TJCount") {
		r.Cells[name] = x(fmt.Sprint(i + 1))
	}
	r.Cells["RegTime"] = x("2026/11/8 19:03:02")
	return r
}

func TestWAPBookListRank18Mapper20261111(t *testing.T) {
	r := rankDatasetRow()
	r.Cells["nickname"] = legacy.TextFromString("&/[n]'<>\u3000")
	r.Cells["city"] = legacy.TextFromString("[city]")
	r.Cells["remark"] = legacy.TextFromString("[r]")
	var reads []string
	got, err := MapWAPBookListRankDataset(NewWAPCounterDataset([]*WAPCounterRow{r}), WAPLayoutUserDatasetOptions{Formatting: WAPBBSListFormattingZhCN(), Observe: func(e *WAPBBSListDatasetEvent) error {
		if e.Stage == "cell" {
			reads = append(reads, e.Name)
		}
		return nil
	}})
	if err != nil || len(got) != 1 {
		t.Fatal(got, err)
	}
	want := strings.Fields("userid username nickname managerlvl sex sex money expr city mobile isonline headimg remark idname bbsCount bbsCount bbsReCount bbsReCount zoneCount zoneCount TJCount TJCount RegTime")
	if !reflect.DeepEqual(reads, want) {
		t.Fatal(reads)
	}
	m := got[0]
	if m.Nickname.String() != "\uff06\uff5c\uff3bn\uff3d'<>\u7a7a\u683c" || m.City.String() != "city" || m.Remark.String() != "\uff3br\uff3d" || m.Money != 3 || m.RegTime.Year() != 2026 || m.SiteID != 0 || m.Password != nil {
		t.Fatal(m)
	}
}

func TestWAPBookListRankMapperFailures20261111(t *testing.T) {
	for _, kind := range []string{"nil", "empty", "money-fraction", "date", "optional-null"} {
		t.Run(kind, func(t *testing.T) {
			r := rankDatasetRow()
			data := NewWAPCounterDataset([]*WAPCounterRow{r})
			switch kind {
			case "nil":
				data = nil
			case "empty":
				data = NewWAPCounterDataset(nil)
			case "money-fraction":
				r.Cells["money"] = legacy.TextFromString("1.5")
			case "date":
				r.Cells["RegTime"] = &WAPCountDBNull{}
			case "optional-null":
				for _, n := range strings.Fields("sex bbsCount bbsReCount zoneCount TJCount") {
					r.Cells[n] = &WAPCountDBNull{}
				}
			}
			got, err := MapWAPBookListRankDataset(data, WAPLayoutUserDatasetOptions{Formatting: WAPBBSListFormattingZhCN()})
			if kind == "date" || kind == "money-fraction" {
				if err == nil || got != nil {
					t.Fatal(got, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (kind == "nil" || kind == "empty") && got != nil {
				t.Fatal(got)
			}
			if kind == "optional-null" && (len(got) != 1 || got[0].Sex != 0 || got[0].BBSCount != 0 || got[0].TJCount != 0) {
				t.Fatal(got)
			}
		})
	}
}
