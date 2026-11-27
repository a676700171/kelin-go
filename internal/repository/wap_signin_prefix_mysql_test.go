package repository

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

type signinPrefixMySQLWitness struct {
	Schema     string `json:"schema"`
	UUID       string `json:"uuid"`
	Connection int64  `json:"connection"`
	Cases      int    `json:"cases"`
}

type signinPrefixMySQLRandom struct{}

func (*signinPrefixMySQLRandom) Next(min, max int32) (int32, error) {
	if min != 0 || max < 1 {
		return 0, errors.New("unexpected original Random bounds")
	}
	return 0, nil
}

func signinPrefixMySQLPart(value legacy.CLRDateTimeValue, part string) (int32, error) {
	civil := time.Unix(value.Ticks/10000000-62135596800, 0).UTC()
	switch part {
	case "Year":
		return int32(civil.Year()), nil
	case "Month":
		return int32(civil.Month()), nil
	case "Day":
		return int32(civil.Day()), nil
	}
	return 0, errors.New("unexpected original date part")
}

func TestWAPSigninPrefixMySQL(t *testing.T) {
	schema := os.Getenv("KELIN_SIGNIN_PREFIX_DATABASE")
	if !regexp.MustCompile(`^kelin_signin_prefix_[0-9a-f]{32}$`).MatchString(schema) || os.Getenv("KELIN_SIGNIN_PREFIX_USER") != "root" ||
		os.Getenv("KELIN_SIGNIN_PREFIX_PASSWORD") == "" {
		t.Fatal("requires new owned prefix schema and scoped credential")
	}
	db, err := database.OpenLegacyCommandPool(config.MySQL{Host: "127.0.0.1", Port: 13306, Database: schema, Username: "root",
		PasswordEnv: "KELIN_SIGNIN_PREFIX_PASSWORD", Charset: "utf8mb4", Collation: "utf8mb4_bin", ConnectTimeout: 15 * time.Second,
		MaxOpenConnections: 1, MaxIdleConnections: 1})
	if err != nil {
		t.Fatal("owned legacy command pool failed")
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 240*time.Second)
	defer cancel()
	witness := signinPrefixMySQLWitness{Schema: schema}
	identity := func(t *testing.T) {
		t.Helper()
		var gotSchema, uuid string
		var id int64
		if err := db.QueryRowContext(ctx, "SELECT DATABASE(),@@server_uuid,CONNECTION_ID()").Scan(&gotSchema, &uuid, &id); err != nil {
			t.Fatal("owned physical identity failed")
		}
		if gotSchema != schema || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || id <= 0 || witness.Connection != 0 && id != witness.Connection ||
			!database.LegacyCommandUsesMatchedRows(db) {
			t.Fatal("owned schema/server/connection/CLIENT_FOUND_ROWS changed")
		}
		witness.UUID, witness.Connection = uuid, id
	}
	identity(t)
	for _, table := range []string{"wap_qiandao", "wap_qiandao_config", "wap_qiandao_total"} {
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&n); err != nil || n != 0 {
			t.Fatal("requires fresh empty three-table clone", err)
		}
	}
	exec := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("owned fixture SQL failed: %T", err)
		}
	}
	runtime := NewWAPBLLRuntimeWithCommands(Users{}, db, nil)
	main, err := runtime.NewUserBLL(legacy.TextFromString("kelinkWAP_Check"))
	if err != nil {
		t.Fatal("saved original MainBLL constructor", err)
	}
	read := auth.WAPSigninPrefixQueryOptions{
		Read:          auth.WAPSigninReadQueryOptions{Dataset: auth.WAPSigninSparseDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()}},
		ConfigDataset: auth.WAPSigninConfigDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()},
		Now: func() (legacy.CLRDateTimeValue, error) {
			return legacy.CLRDateTimeValue{Ticks: 639301248000000000}, nil
		},
		DatePart: signinPrefixMySQLPart, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
	}
	list := auth.WAPSigninListOptionsZhCN()
	list.Dataset.Formatting = auth.WAPBBSListFormattingZhCN()
	var configCreated []*auth.WAPSigninConfigModel
	var readCommands []string
	read.ConfigCreated = func(m *auth.WAPSigninConfigModel) { configCreated = append(configCreated, m) }
	read.Read.Observe = func(e *auth.WAPSigninReadQueryEvent) error {
		if e.Stage == "execute-dataset" {
			readCommands = append(readCommands, e.Text.String())
		}
		return nil
	}
	var pageClocks, sites int
	var writes []string
	var saved *WAPSigninBLL
	load := func(t *testing.T, user, freshSite, action, mod string) *auth.WAPSigninPrefixState {
		t.Helper()
		pageClocks, sites, writes = 0, 0, nil
		readCommands = nil
		p := auth.WAPSigninPrefixSteps{
			SiteID: func() legacy.Text {
				sites++
				if sites > 1 {
					return legacy.TextFromString(freshSite)
				}
				return legacy.TextFromString("1000")
			},
			SID:      func() legacy.Text { return legacy.TextFromString("owned-sid") },
			UserID:   func() legacy.Text { return legacy.TextFromString(user) },
			Instance: func() legacy.Text { return legacy.TextFromString("kelinkWAP_Check") },
			GetRequestValue: func(name string) (legacy.Text, error) {
				if name == "Action" {
					return legacy.TextFromString(action), nil
				}
				return legacy.TextFromString(mod), nil
			},
			NewBLL: func(instance legacy.Text) (*auth.WAPSigninPrefixBLL, error) {
				var err error
				saved, err = runtime.NewSigninBLL(instance)
				if err != nil {
					return nil, err
				}
				return saved.PrefixCalls(read, list), nil
			},
			ParseInt64: legacy.ParseCLRInt64ZhCN,
			UpdateSQL: func(ctx context.Context, source legacy.Text) (int64, error) {
				writes = append(writes, source.String())
				return main.UpdateWAPSigninSQL(ctx, source)
			},
			ServerVariable: func(name string) (legacy.Text, error) {
				if name != "HTTP_HOST" {
					t.Fatal("wrong server variable")
				}
				return legacy.TextFromString("owned-host"), nil
			},
			Now: func() (legacy.CLRDateTimeValue, error) {
				pageClocks++
				return legacy.CLRDateTimeValue{Ticks: 639300384000000000 + int64(9+pageClocks)*36000000000}, nil
			},
			DatePart: signinPrefixMySQLPart, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN, DateText: legacy.FormatCLRVisitGeneralDateZhCN,
			NewRandom: func() (auth.WAPSigninPrefixRandom, error) { return &signinPrefixMySQLRandom{}, nil },
		}
		s, err := auth.LoadWAPSigninPrefix(ctx, p)
		if err != nil || s == nil || saved == nil || saved.dal.connection != main.dal.connection || saved.dal.connection.CommandDB != db {
			t.Fatal("actual prefix -> saved BLL/MainBLL -> owned storage failed", err)
		}
		return s
	}

	t.Run("default-config-insert-reload", func(t *testing.T) {
		s := load(t, "0", "1000", "", "")
		if len(configCreated) != 2 || configCreated[0] == configCreated[1] || s.Config != configCreated[1] || configCreated[0].Coin != 0 ||
			s.Settings.Coin != 100 || s.Settings.Experience != 100 || s.Settings.SigninCap != 60 || s.Settings.SigninFloor != 1 ||
			s.Settings.CoinIncrease.String() != "1.05" || s.Settings.NewSigninTop != 10 || s.Settings.StarSigninTop != 3 || s.Settings.ALLCoinIncrease != 30 ||
			s.Settings.SiteName.String() != "\u5feb\u4e50\u4e00\u5929" || s.Settings.DLLKEY == nil || len(s.Settings.DLLKEY) != 0 || s.Action.String() != "index" ||
			s.SigninTotal == nil || s.Total != 0 || s.SigninTotals != nil || s.LastSignin != nil || s.TheDayStar != nil || pageClocks != 1 || sites != 1 ||
			len(writes) != 1 || writes[0] != auth.WAPSigninDefaultConfigInsertPrefix+"1000)" || len(readCommands) != 5 ||
			readCommands[0] != "select * from wap_qiandao_config  where siteid=@siteid " || readCommands[1] != readCommands[0] {
			t.Fatal("missing-config real insert/reload/unconditional totals changed", s, readCommands)
		}
		var id, n int64
		var rawKey any
		if err := db.QueryRowContext(ctx, "SELECT ID,DLLKEY FROM wap_qiandao_config WHERE siteid=1000").Scan(&id, &rawKey); err != nil || id <= 0 || rawKey != nil {
			t.Fatal("automatic ID or omitted raw DLLKEY NULL was fabricated", err)
		}
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap_qiandao_config").Scan(&n); err != nil || n != 1 {
			t.Fatal("extra config rows", err)
		}
		witness.Cases++
		identity(t)
	})

	t.Run("member-reset-fresh-site-old-models", func(t *testing.T) {
		exec(t, "INSERT INTO wap_qiandao_total (ID,userid,Total,LastSigninTime,siteid) VALUES (10,101,7,'2026-11-10 00:00:00',1000),(20,101,99,'2026-11-10 00:00:00',2000),(30,202,55,'2026-11-10 00:00:00',2000)")
		exec(t, "INSERT INTO wap_qiandao (ID,userid,content,`date`,siteid) VALUES (31,101,'day12','2026-11-12 13:14:15.003',1000),(32,9,'day13','2026-11-13 00:00:00',1000),(33,101,'other-site','2026-11-13 00:00:00',2000)")
		s := load(t, "101", "2000", "Page", "New")
		if pageClocks != 3 || sites != 2 || s.Streak != 0 || s.Total != 2 || s.SigninTotals == nil || s.LastSignin == nil || s.SigninTotals == s.LastSignin ||
			(s.SigninTotals.IDNum != 7 && s.SigninTotals.IDNum != 99) || s.SigninTotals.LastSigninTime.Ticks != 0 || s.LastSignin.IDNum != 0 ||
			s.LastSignin.LastSigninTime.Ticks != 639298656000000000 || s.TheDayStar == nil || s.TheDayStar.UserID != 9 || len(s.NewDay) != 1 || s.NewDay[0].ID != 31 ||
			len(writes) != 1 || writes[0] != "update [wap_qiandao_total] set Total=0 ,LastSigninTime='2026/11/12 12:00:00' where siteid=2000 and userid=101" {
			t.Fatal("actual reset lost snapshot/fresh site/application clocks", s, writes)
		}
		rows, err := db.QueryContext(ctx, "SELECT ID,Total,LastSigninTime FROM wap_qiandao_total ORDER BY ID")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var got []string
		for rows.Next() {
			var id, total int64
			var date string
			if err := rows.Scan(&id, &total, &date); err != nil {
				t.Fatal(err)
			}
			got = append(got, legacy.TextFromString(date).String())
			if id == 10 && total != 7 || id == 20 && total != 0 || id == 30 && total != 55 {
				t.Fatal("reset predicate changed other site/user")
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if err := rows.Close(); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, []string{"2026-11-10 00:00:00.000", "2026-11-12 12:00:00.000", "2026-11-10 00:00:00.000"}) {
			t.Fatal("stored reset date or control row changed", got)
		}
		witness.Cases++
		identity(t)
	})

	t.Run("matched-row-and-zero-row-results", func(t *testing.T) {
		for _, pair := range []struct {
			site string
			want int64
		}{{"2000", 1}, {"9999", 0}} {
			n, err := main.UpdateWAPSigninSQL(ctx, legacy.TextFromString("update [wap_qiandao_total] set Total=0 ,LastSigninTime='2026/11/12 12:00:00' where siteid="+pair.site+" and userid=101"))
			if err != nil || n != pair.want {
				t.Fatal("matched/no-match row count changed or false business failure", n, err)
			}
		}
		witness.Cases++
		identity(t)
	})

	dispatch := func(t *testing.T, s *auth.WAPSigninPrefixState, id string, events *[]string) (*auth.WAPSigninNewDispatchState, error) {
		t.Helper()
		return auth.LoadWAPSigninNewDispatch(ctx, s, auth.WAPSigninNewDispatchSteps{
			GetRequestValue: func(name string) (legacy.Text, error) {
				*events = append(*events, name)
				if name == "Mod2" {
					return legacy.TextFromString("del"), nil
				}
				if name == "id" {
					return legacy.TextFromString(id), nil
				}
				t.Fatal("unexpected pre-pagination request")
				return nil, nil
			},
			MainBLL: func() any { *events = append(*events, "receiver"); return main },
			ParseInt64: func(v legacy.Text) (int64, error) {
				*events = append(*events, "parse")
				return legacy.ParseCLRInt64ZhCN(v)
			},
			ObjectConcat: func(v []any) (legacy.Text, error) {
				*events = append(*events, "concat")
				return legacy.ConcatCLRVisitBoxesZhCN(v)
			},
			UpdateSQL: func(ctx context.Context, receiver any, source legacy.Text) (int64, error) {
				*events = append(*events, "delete")
				if receiver != main {
					t.Fatal("MainBLL receiver replaced")
				}
				return receiver.(*WAPUserBLL).UpdateWAPSigninSQL(ctx, source)
			},
		})
	}
	t.Run("guest-delete-before-pagination", func(t *testing.T) {
		exec(t, "INSERT INTO wap_qiandao (ID,userid,content,`date`,siteid) VALUES (32,808,'same-id-no-owner','2026-11-13 00:00:00',1000),(32,808,'other-site-control','2026-11-13 00:00:00',2000)")
		s := load(t, "0", "2000", "Page", "New")
		var events []string
		d, err := dispatch(t, s, " +00032 ", &events)
		if err != nil || !d.PageNew || !d.DeleteCompleted || d.Receiver != main || d.DeleteCommand.String() != "delete from [wap_qiandao] where siteid = 1000 and id = 32" ||
			!reflect.DeepEqual(events, []string{"Mod2", "id", "receiver", "parse", "concat", "delete"}) || sites != 1 || len(writes) != 0 {
			t.Fatal("original deletion sequence/saved site/guest semantics changed", d, events, err)
		}
		p, err := auth.LoadWAPSigninNewPage(ctx, auth.WAPSigninPageInput{SiteID: s.SiteID, Size: 3}, saved.BindPage(auth.WAPSigninPageSteps{
			GetRequestValue: func(name string) (legacy.Text, error) { events = append(events, name); return legacy.Text{}, nil },
			FormGet:         func(name string) (legacy.Text, error) { events = append(events, "form:"+name); return nil, nil },
			ParseInt64:      legacy.ParseCLRInt64ZhCN, CheckCurrpage: auth.WAPCheckCurrentPage,
		}, list))
		if err != nil || p.Total != 1 || len(p.Models) != 1 || p.Models[0].ID != 31 || p.Page != 1 ||
			!reflect.DeepEqual(events, []string{"Mod2", "id", "receiver", "parse", "concat", "delete", "page", "form:page", "getTotal"}) {
			t.Fatal("delete did not precede first/only original page read", p, events, err)
		}
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap_qiandao WHERE ID=32 AND siteid=2000").Scan(&n); err != nil || n != 1 {
			t.Fatal("delete lost other-site row", err)
		}
		witness.Cases++
		identity(t)
	})
	t.Run("delete-parse-error-stops-before-page", func(t *testing.T) {
		s := load(t, "0", "1000", "Page", "New")
		var events []string
		d, err := dispatch(t, s, "bad", &events)
		if !errors.Is(err, legacy.ErrCLRFormat) || d.DeleteCompleted || d.DeleteCommand != nil || d.Receiver != main || !reflect.DeepEqual(events, []string{"Mod2", "id", "receiver", "parse"}) {
			t.Fatal("parse failure reached delete/page or skipped receiver evaluation", d, events, err)
		}
		var n int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM wap_qiandao WHERE siteid=1000").Scan(&n); err != nil || n != 1 {
			t.Fatal("failed parse wrote data", err)
		}
		witness.Cases++
		identity(t)
	})
	if witness.Cases != 5 {
		t.Fatal("actual owned case count differs")
	}
	data, err := json.Marshal(witness)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("SIGNIN_PREFIX_MYSQL_WITNESS " + string(data))
}
