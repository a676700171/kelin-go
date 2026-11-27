package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Independent fixture projections: never derive expectations from a planner.
var signinPrefixFixtureColumns = []string{"ID", "coin", "experience", "face", "SigninCap", "SigninFloor", "CoinIncrease", "ExperienceIncrease",
	"NewSigninTop", "StarSigninTop", "FirstSigninCoin", "FirstSigninExperience", "ALLFirstSigninCoin", "ALLFirstSigninExperience",
	"ALLCoinIncrease", "Sitename", "Greetings", "siteid", "DLLKEY", "hangbiaoshi"}

func signinPrefixFixtureValues() []driver.Value {
	return []driver.Value{int64(90), int64(101), int64(102), "face&raw", int64(60), int64(1), "1.05", "1.06",
		int64(2), int64(3), int64(107), int64(108), int64(109), int64(110), int64(111), "site&raw", "a||b|", int64(1000), nil, int64(0)}
}

const signinPrefixFixtureStarSQL = "select userid from wap_qiandao where YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0)) AND siteid=? order by id asc limit 1"

func signinPrefixFixtureOptions(t *testing.T) auth.WAPSigninPrefixQueryOptions {
	return auth.WAPSigninPrefixQueryOptions{
		Read:          auth.WAPSigninReadQueryOptions{Dataset: auth.WAPSigninSparseDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()}},
		ConfigDataset: auth.WAPSigninConfigDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()},
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRDateTimeValue{Ticks: 639301248000000000}, nil
		},
		DatePart: func(clock legacy.CLRDateTimeValue, part string) (int32, error) {
			if clock.Ticks != 639301248000000000 {
				t.Fatal("DayStar lost its independent DAL clock")
			}
			return map[string]int32{"Year": 2026, "Month": 11, "Day": 13}[part], nil
		},
		ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
	}
}

func TestWAPSigninPrefixStorageIncrement(t *testing.T) {
	for _, state := range []string{"config", "config-empty", "config-null", "config-partial", "total", "total-null", "total-overflow",
		"last", "last-null", "last-empty", "star", "star-null", "star-empty", "query-error"} {
		t.Run(state, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			b, err := NewWAPBLLRuntimeWithCommands(Users{}, db, nil).NewSigninBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			o := signinPrefixFixtureOptions(t)
			var cfg *auth.WAPSigninConfigModel
			var model *auth.WAPSigninModel
			var total *auth.WAPSigninTotalModel
			o.ConfigCreated = func(v *auth.WAPSigninConfigModel) { cfg = v }
			o.ModelCreated = func(v *auth.WAPSigninModel) { model = v }
			o.Read.TotalCreated = func(v *auth.WAPSigninTotalModel) { total = v }
			marker := errors.New("new prefix provider/mapper marker")
			var out any
			switch state {
			case "config", "config-empty", "config-null", "config-partial", "query-error":
				values := signinPrefixFixtureValues()
				if state == "config-null" {
					values[1], values[3], values[6] = nil, nil, nil
				}
				rows := sqlmock.NewRows(signinPrefixFixtureColumns)
				if state != "config-empty" {
					rows.AddRow(values...)
				}
				expect := mock.ExpectQuery("select * from wap_qiandao_config where siteid=?").WithArgs(int64(math.MinInt64))
				if state == "query-error" {
					expect.WillReturnError(marker)
				} else {
					expect.WillReturnRows(rows).RowsWillBeClosed()
				}
				if state == "config-partial" {
					o.ConfigDataset.Observe = func(e *auth.WAPBBSListDatasetEvent) error {
						if e.Stage == "set-number" && e.Name == "SigninCap" {
							return marker
						}
						return nil
					}
				}
				out, err = b.Config(context.Background(), math.MinInt64, o)
			case "total", "total-null", "total-overflow":
				var n driver.Value = int64(2147483647)
				if state == "total-null" {
					n = nil
				} else if state == "total-overflow" {
					n = int64(2147483648)
				}
				mock.ExpectQuery("select count(id) as idnum from wap_qiandao where userid=?").WithArgs(int64(math.MaxInt64)).
					WillReturnRows(sqlmock.NewRows([]string{"idnum"}).AddRow(n)).RowsWillBeClosed()
				out, err = b.TotalSignin(context.Background(), math.MaxInt64, o)
			case "last", "last-null", "last-empty":
				if state == "last-null" {
					o.Read.Dataset.Formatting = auth.WAPBBSListFormattingZhCN()
				}
				rows := sqlmock.NewRows([]string{"Total", "LastSigninTime"})
				if state == "last" {
					rows.AddRow(nil, "2026-11-12 13:14:15.003")
				} else if state == "last-null" {
					rows.AddRow(37, nil)
				}
				mock.ExpectQuery("select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1").WithArgs(int64(101)).WillReturnRows(rows).RowsWillBeClosed()
				out, err = b.TotalSignins(context.Background(), 101, o)
			case "star", "star-null", "star-empty":
				rows := sqlmock.NewRows([]string{"userid"})
				if state == "star" {
					rows.AddRow(int64(math.MaxInt64))
				} else if state == "star-null" {
					rows.AddRow(nil)
				}
				mock.ExpectQuery(signinPrefixFixtureStarSQL).WithArgs("2026", "11", "13", int64(math.MinInt64)).WillReturnRows(rows).RowsWillBeClosed()
				out, err = b.DayStar(context.Background(), math.MinInt64, o)
			}
			if e := mock.ExpectationsWereMet(); e != nil {
				t.Fatal("wrong/missing/reordered SQL or leaked rows", e)
			}
			if state == "query-error" || state == "config-partial" {
				if !errors.Is(err, marker) || !reflect.ValueOf(out).IsNil() || cfg == nil {
					t.Fatal("lost provider/mapper failure or allocated model", err)
				}
				if state == "config-partial" && (cfg.Coin != 101 || cfg.Experience != 102 || cfg.Face.String() != "face&raw" || cfg.SigninCap != 0) {
					t.Fatal("partial assignments changed", cfg)
				}
				return
			}
			if state == "total-overflow" {
				var sqlErr *WAPSigninListSQLError
				if !errors.As(err, &sqlErr) || sqlErr.Number != 8115 || model == nil || model.IDNum != 0 || !reflect.ValueOf(out).IsNil() {
					t.Fatal("COUNT no longer has SQL Int32 overflow", err)
				}
				return
			}
			if state == "total-null" || state == "last-null" || state == "star-null" {
				if !errors.Is(err, legacy.ErrCLRFormat) || !reflect.ValueOf(out).IsNil() || (total == nil && model == nil) {
					t.Fatal("DBNull sparse parse was replaced by default success", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			switch state {
			case "config", "config-null":
				want := &auth.WAPSigninConfigModel{Coin: 101, Experience: 102, Face: legacy.TextFromString("face&raw"), SigninCap: 60, SigninFloor: 1,
					CoinIncrease: legacy.TextFromString("1.05"), ExperienceIncrease: legacy.TextFromString("1.06"), NewSigninTop: 2, StarSigninTop: 3,
					FirstSigninCoin: 107, FirstSigninExperience: 108, ALLFirstSigninCoin: 109, ALLFirstSigninExperience: 110, ALLCoinIncrease: 111,
					SiteName: legacy.TextFromString("site&raw"), Greetings: legacy.TextFromString("a||b|"), DLLKEY: legacy.Text{}}
				if state == "config-null" {
					want.Coin, want.Face, want.CoinIncrease = 0, legacy.Text{}, legacy.Text{}
				}
				if out != cfg || !reflect.DeepEqual(cfg, want) {
					t.Fatal("Config20 raw/NULL mapping differs", cfg)
				}
			case "config-empty", "last-empty", "star-empty":
				if !reflect.ValueOf(out).IsNil() || (cfg == nil && total == nil && model == nil) {
					t.Fatal("empty row fabricated/default model or skipped allocation")
				}
			case "total", "total-null":
				want := int64(2147483647)
				if state == "total-null" {
					want = 0
				}
				if out != model || !reflect.DeepEqual(model, &auth.WAPSigninModel{IDNum: want}) {
					t.Fatal("COUNT sparse mapping changed", model)
				}
			case "last", "last-null":
				want := int64(639300860550000000)
				if state == "last-null" {
					want = 0
				}
				if out != total || !reflect.DeepEqual(total, &auth.WAPSigninTotalModel{LastSigninTime: legacy.CLRDateTimeValue{Ticks: want}}) {
					t.Fatal("date mapper borrowed Total2 IDNum", total)
				}
			case "star", "star-null":
				want := int64(math.MaxInt64)
				if state == "star-null" {
					want = 0
				}
				if out != model || !reflect.DeepEqual(model, &auth.WAPSigninModel{UserID: want}) {
					t.Fatal("DayStar sparse mapping changed", model)
				}
			}
		})
	}
}

type signinPrefixCompositionRandom struct{}

func (*signinPrefixCompositionRandom) Next(min, max int32) (int32, error) {
	if min != 0 || max != 4 {
		return 0, errors.New("wrong prefix Random bounds")
	}
	return 0, nil
}

func TestWAPSigninPrefixSavedBLLIncrement(t *testing.T) {
	for _, branch := range []string{"guest", "member-reset"} {
		t.Run(branch, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntimeWithCommands(Users{}, db, nil)
			resolve := runtime.Resolve
			resolves, clocks, dalClocks, sites := 0, 0, 0, 0
			runtime.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
				resolves++
				if instance.String() != "kelinkWAP_Check" {
					t.Fatal("not saved WapIndex.a field")
				}
				return resolve(instance)
			}
			mock.ExpectQuery("select * from wap_qiandao_config where siteid=?").WithArgs(int64(1000)).
				WillReturnRows(sqlmock.NewRows(signinPrefixFixtureColumns).AddRow(signinPrefixFixtureValues()...)).RowsWillBeClosed()
			newProjection := "`ID` AS `ID`,`userid` AS `userid`,`content` AS `content`,`date` AS `date`,`siteid` AS `siteid`,`hangbiaoshi` AS `hangbiaoshi`"
			hotProjection := "`ID` AS `ID`,`userid` AS `userid`,`Total` AS `Total`,`LastSigninTime` AS `LastSigninTime`,`siteid` AS `siteid`,`hangbiaoshi` AS `hangbiaoshi`"
			mock.ExpectQuery("SELECT "+newProjection+" FROM `wap_qiandao` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) ORDER BY `ID` DESC LIMIT ?").
				WithArgs("1000", int64(2)).WillReturnRows(sqlmock.NewRows([]string{"ID", "userid", "content", "date", "siteid", "hangbiaoshi"})).RowsWillBeClosed()
			mock.ExpectQuery("SELECT "+newProjection+" FROM `wap_qiandao` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND YEAR(`date`)=CAST(? AS DECIMAL(38,0)) AND MONTH(`date`)=CAST(? AS DECIMAL(38,0)) AND DAY(`date`)=CAST(? AS DECIMAL(38,0)) ORDER BY `ID` ASC LIMIT ?").
				WithArgs("1000", "2026", "11", "12", int64(3)).WillReturnRows(sqlmock.NewRows([]string{"ID", "userid", "content", "date", "siteid", "hangbiaoshi"})).RowsWillBeClosed()
			mock.ExpectQuery("SELECT "+hotProjection+" FROM `wap_qiandao_total` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) ORDER BY `Total` DESC LIMIT ?").
				WithArgs("1000", int64(3)).WillReturnRows(sqlmock.NewRows([]string{"ID", "userid", "Total", "LastSigninTime", "siteid", "hangbiaoshi"})).RowsWillBeClosed()
			userid := int64(0)
			if branch == "member-reset" {
				userid = 101
			}
			mock.ExpectQuery("select count(id) as idnum from wap_qiandao where userid=?").WithArgs(userid).
				WillReturnRows(sqlmock.NewRows([]string{"idnum"}).AddRow(11)).RowsWillBeClosed()
			mock.ExpectQuery("select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1").WithArgs(userid).
				WillReturnRows(sqlmock.NewRows([]string{"Total", "LastSigninTime"}).AddRow(7, nil)).RowsWillBeClosed()
			if branch == "member-reset" {
				mock.ExpectQuery("select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1").WithArgs(userid).
					WillReturnRows(sqlmock.NewRows([]string{"Total", "LastSigninTime"}).AddRow(999, "2026-11-10 00:00:00")).RowsWillBeClosed()
			}
			mock.ExpectQuery(signinPrefixFixtureStarSQL).WithArgs("2026", "11", "13", int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"userid"}).AddRow(9)).RowsWillBeClosed()
			o := signinPrefixFixtureOptions(t)
			dalNow := o.Now
			o.Now = func() (legacy.CLRDateTimeValue, error) { dalClocks++; return dalNow() }
			var allocations []*auth.WAPSigninTotalModel
			o.Read.TotalCreated = func(m *auth.WAPSigninTotalModel) { allocations = append(allocations, m) }
			var writes []string
			steps := runtime.BindSigninPrefix(auth.WAPSigninPrefixSteps{
				SiteID: func() legacy.Text {
					sites++
					if sites > 1 {
						return legacy.TextFromString("2000")
					}
					return legacy.TextFromString("1000")
				},
				SID: func() legacy.Text { return legacy.TextFromString("raw&sid") },
				UserID: func() legacy.Text {
					if userid == 0 {
						return legacy.TextFromString("0")
					}
					return legacy.TextFromString("101")
				},
				Instance:        func() legacy.Text { return legacy.TextFromString("kelinkWAP_Check") },
				GetRequestValue: func(name string) (legacy.Text, error) { return legacy.Text{}, nil },
				ParseInt64:      legacy.ParseCLRInt64ZhCN,
				UpdateSQL: func(_ context.Context, text legacy.Text) (int64, error) {
					writes = append(writes, text.String())
					return 0, nil
				},
				ServerVariable: func(name string) (legacy.Text, error) {
					if name != "HTTP_HOST" {
						t.Fatal("wrong server variable")
					}
					return legacy.TextFromString("owned-host"), nil
				},
				Now: func() (legacy.CLRDateTimeValue, error) {
					clocks++
					return legacy.CLRDateTimeValue{Ticks: 639300384000000000 + int64(9+clocks)*36000000000}, nil
				},
				DatePart: func(clock legacy.CLRDateTimeValue, part string) (int32, error) {
					if clock.Ticks != 639300744000000000 {
						t.Fatal("page day snapshot changed")
					}
					return map[string]int32{"Year": 2026, "Month": 11, "Day": 12}[part], nil
				},
				ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
				DateText: func(clock legacy.CLRDateTimeValue) (legacy.Text, error) {
					if clock.Ticks != 639300816000000000 {
						t.Fatal("reset lost third Page Now")
					}
					return legacy.TextFromString("2026/11/12 12:00:00"), nil
				},
				NewRandom: func() (auth.WAPSigninPrefixRandom, error) { return &signinPrefixCompositionRandom{}, nil },
			}, o, auth.WAPSigninListOptionsZhCN())
			s, err := auth.LoadWAPSigninPrefix(context.Background(), steps)
			if err != nil || s == nil {
				t.Fatal("actual prefix/BLL/storage/mapper composition", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("extra/missing/reordered query", err)
			}
			if resolves != 1 || dalClocks != 1 || s.Total != 11 || s.TheDayStar.UserID != 9 || s.SigninTotals.IDNum != 7 ||
				s.SigninTotals.LastSigninTime.Ticks != 0 || s.Action.String() != "index" || s.SiteID.String() != "1000" ||
				s.Settings.Coin != 101 || len(s.Greetings) != 4 || s.Greetings[1] == nil || s.Greetings[3] == nil {
				t.Fatal("saved owner/sparse model/empty split/default action changed", resolves, clocks, dalClocks, s)
			}
			if branch == "guest" {
				if clocks != 1 || sites != 1 || len(writes) != 0 || s.Streak != 7 || s.LastSignin != nil || len(allocations) != 1 || s.SigninTotals != allocations[0] {
					t.Fatal("guest did not perform unconditional totals or gained member effects")
				}
			} else if clocks != 3 || sites != 2 || !reflect.DeepEqual(writes, []string{"update [wap_qiandao_total] set Total=0 ,LastSigninTime='2026/11/12 12:00:00' where siteid=2000 and userid=101"}) ||
				s.Streak != 0 || len(allocations) != 2 || allocations[0] == allocations[1] || s.SigninTotals != allocations[0] || s.LastSignin != allocations[1] ||
				s.LastSignin.IDNum != 0 || s.LastSignin.LastSigninTime.Ticks != 639298656000000000 {
				t.Fatal("reset reloaded/mutated old models or lost fresh fields", s, writes)
			}
		})
	}
}
