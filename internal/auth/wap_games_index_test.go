package auth

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPGamesIndexLoad20261111(t *testing.T) {
	for _, stage := range []string{"ok", "ad-new", "ad-get", "config-new", "site-parse", "config-get", "child"} {
		t.Run(stage, func(t *testing.T) {
			x := legacy.TextFromString
			s := NewWAPGamesIndexState(x("instance"))
			oldAd := s.Ad
			oldList := []*WAPGamesConfigModel{{ID: -1}}
			s.ConfigList = oldList
			s.SiteID, s.ClassID = x("1000"), x("0")
			s.Class = &WAPClassModel{Name: x("old"), Introduce: x("intro"), DownTip: x("down")}
			if stage == "child" {
				s.ClassID = x("882")
			}
			if stage == "site-parse" {
				s.SiteID = x("bad")
			}
			calls := []string{}
			marker := errors.New("games marker")
			step := func(name string) error {
				calls = append(calls, name)
				if stage == name {
					return marker
				}
				return nil
			}
			p := WAPGamesIndexSteps{
				NewAd: func(v legacy.Text) (any, error) {
					if v.String() != "instance" {
						t.Fatal(v)
					}
					return "ad", step("ad-new")
				},
				GetAd: func(b any, v legacy.Text) (*WAPAdShowModel, error) {
					if b != "ad" || v.String() != " and systype='games' and siteid="+s.SiteID.String() {
						t.Fatal(b, v)
					}
					return NewWAPAdShowModel(), step("ad-get")
				},
				NewConfig: func(v legacy.Text) (any, error) {
					if v.String() != "instance" {
						t.Fatal(v)
					}
					return "config", step("config-new")
				},
				GetList: func(b any, size, page int64, where, fields, order legacy.Text, total, dir int64) ([]*WAPGamesConfigModel, error) {
					if b != "config" || size != 100 || page != 1 || where.String() != " siteid=1000" || fields.String() != "*" || order.String() != "id" || total != 100 || dir != 1 {
						t.Fatal("tuple", b, size, page, where, fields, order, total, dir)
					}
					return []*WAPGamesConfigModel{{GameEn: x("stone")}}, step("config-get")
				},
			}
			err := LoadWAPGamesIndexBody(s, p)
			want := []string{"ad-new", "ad-get", "config-new", "config-get"}
			if stage == "site-parse" {
				want = want[:3]
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal(err)
				}
			} else if stage != "ok" && stage != "child" {
				for i, name := range want {
					if name == stage {
						want = want[:i+1]
						break
					}
				}
				if !errors.Is(err, marker) {
					t.Fatal(err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(calls, want) {
				t.Fatal(calls, want)
			}
			if (stage == "ad-new" || stage == "ad-get") && s.Ad != oldAd {
				t.Fatal("throwing advertisement call replaced old state")
			}
			if err != nil && !reflect.DeepEqual(s.ConfigList, oldList) {
				t.Fatal("throwing configuration call replaced old state", s.ConfigList)
			}
			if err == nil && stage == "ok" {
				if s.Class.Name.String() != "\u6e38\u620f\u5927\u5385" || s.Class.Introduce.String() != "" || s.Class.DownTip.String() != "" {
					t.Fatal(s.Class)
				}
			} else if s.Class.Name.String() != "old" || s.Class.Introduce.String() != "intro" || s.Class.DownTip.String() != "down" {
				t.Fatal("premature class mutation", s.Class)
			}
		})
	}
}

func TestWAPGamesIndexStatistics20261111(t *testing.T) {
	x := legacy.TextFromString
	s := NewWAPGamesIndexState(x("instance"))
	s.ConfigList = []*WAPGamesConfigModel{{GameEn: x("stone"), TodayTimes: 7, TodayMoney: -9}, {GameEn: x("stone"), TodayTimes: 100, TodayMoney: 200}}
	for _, item := range []struct{ game, kind, want string }{{"stone", "1", "7"}, {"stone", "2", "-9"}, {"Stone", "1", "0"}, {"missing", "2", "0"}, {"stone", "3", "0"}} {
		v, err := s.GetTodayState(item.game, item.kind)
		if err != nil || v.String() != item.want {
			t.Fatal(item, v, err)
		}
	}
	s.ConfigList = nil
	if v, err := s.GetTodayState("stone", "1"); err != nil || v.String() != "0" {
		t.Fatal(v, err)
	}
	s.ConfigList = []*WAPGamesConfigModel{nil}
	if _, err := s.GetTodayState("stone", "1"); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPGamesConfigMapper20261111(t *testing.T) {
	for _, mode := range []string{"nil", "empty", "nulls", "values", "bad-date"} {
		t.Run(mode, func(t *testing.T) {
			x := legacy.TextFromString
			var data *WAPCounterDataset
			if mode == "empty" {
				data = NewWAPCounterDataset(nil)
			}
			if mode != "nil" && mode != "empty" {
				row := &WAPCounterRow{Cells: map[string]any{}}
				for _, name := range []string{"id", "siteid", "gameEn", "gameCn", "config", "todayTimes", "todayMoney", "updateTime", "addtime", "HangBiaoShi"} {
					row.Cells[name] = &WAPCountDBNull{}
				}
				if mode != "nulls" {
					values := map[string]string{"id": "17", "siteid": "1000", "gameEn": "stone", "gameCn": "name", "config": "[getwml=1]", "todayTimes": "7", "todayMoney": "-9", "updateTime": "2026/11/11 13:14:15", "addtime": "2026/11/10 12:13:14", "HangBiaoShi": "3"}
					if mode == "bad-date" {
						values["updateTime"] = "bad"
					}
					for name, value := range values {
						row.Cells[name] = &WAPCountString{Value: x(value)}
					}
				}
				data = NewWAPCounterDataset([]*WAPCounterRow{row})
			}
			cells := []string{}
			stringsRead := 0
			list, err := MapWAPGamesConfigDataset(data, WAPGamesConfigDatasetOptions{Formatting: WAPBBSListFormattingZhCN(), Observe: func(event *WAPBBSListDatasetEvent) error {
				if event.Stage == "cell" {
					cells = append(cells, event.Name)
				}
				if event.Stage == "to-string" {
					stringsRead++
				}
				return nil
			}})
			if mode == "bad-date" {
				if !errors.Is(err, legacy.ErrCLRFormat) {
					t.Fatal(err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if mode == "nil" || mode == "empty" {
				if list != nil {
					t.Fatal(list)
				}
				return
			}
			if len(list) != 1 {
				t.Fatal(list)
			}
			wantCells := []string{}
			for _, name := range []string{"id", "siteid", "gameEn", "gameCn", "config", "todayTimes", "todayMoney", "updateTime", "addtime", "HangBiaoShi"} {
				wantCells = append(wantCells, name)
				if mode == "values" && name != "gameEn" && name != "gameCn" && name != "config" {
					wantCells = append(wantCells, name)
				}
			}
			if !reflect.DeepEqual(cells, wantCells) || stringsRead != len(wantCells) {
				t.Fatal("original cell/ToString sequence", cells, wantCells, stringsRead)
			}
			m := list[0]
			if mode == "nulls" {
				if m.ID != 0 || m.GameEn == nil || m.GameEn.String() != "" || !m.UpdateTime.IsZero() || !m.AddTime.IsZero() {
					t.Fatal(m)
				}
			} else if m.ID != 17 || m.SiteID != 1000 || m.TodayTimes != 7 || m.TodayMoney != -9 || m.HangBiaoShi != 3 || m.GameEn.String() != "stone" || m.Config.String() != "[getwml=1]" || m.UpdateTime.Year() != 2026 || m.AddTime.Day() != 10 {
				t.Fatal(m)
			}
		})
	}
}
