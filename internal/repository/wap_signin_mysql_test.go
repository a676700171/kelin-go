package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type signinMySQLWitness struct {
	Schema        string `json:"schema"`
	Connection    int64  `json:"connection"`
	UUID          string `json:"uuid"`
	QueryCases    int    `json:"query_cases"`
	IdentityCases int    `json:"identity_cases"`
}

func TestWAPSigninMySQL(t *testing.T) {
	schema := os.Getenv("KELIN_SIGNIN_MYSQL_DATABASE")
	if !regexp.MustCompile(`^kelin_signin_mysql_[0-9a-f]{32}$`).MatchString(schema) || os.Getenv("KELIN_SIGNIN_MYSQL_USER") != "root" || os.Getenv("KELIN_SIGNIN_MYSQL_PASSWORD") == "" {
		t.Fatal("requires this gate's explicitly owned MySQL schema and credential")
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = "root", os.Getenv("KELIN_SIGNIN_MYSQL_PASSWORD"), "tcp", "127.0.0.1:13306", schema
	cfg.ParseTime = false
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 15*time.Second, 120*time.Second, 120*time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("MySQL open failed")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	w := signinMySQLWitness{Schema: schema}
	identity := func(t *testing.T) {
		t.Helper()
		var gotSchema, uuid string
		var id int64
		if err := db.QueryRowContext(ctx, "SELECT DATABASE(),@@server_uuid,CONNECTION_ID()").Scan(&gotSchema, &uuid, &id); err != nil {
			t.Fatal("owned MySQL identity query failed")
		}
		if gotSchema != schema || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || w.Connection != 0 && id != w.Connection {
			t.Fatal("owned MySQL schema/server/physical connection changed")
		}
		w.Connection, w.UUID = id, uuid
	}
	identity(t)
	exec := func(t *testing.T, query string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatalf("owned fixture SQL failed: %T", err)
		}
	}
	// Only unqualified names in the fixed owned connection are mutated here.
	exec(t, "DELETE FROM `wap_qiandao`")
	exec(t, "DELETE FROM `wap_qiandao_total`")
	exec(t, "DELETE FROM `wap_qiandao_config`")
	connection := &WAPBLLConnection{CommandDB: db}
	bll := &auth.WAPSigninListBLL{DAL: &auth.WAPSigninListDAL{Connection: connection}}
	options := auth.WAPSigninListQueryOptions{TrimEmpty: auth.WAPSigninCLR2TrimEmpty, TopText: legacy.FormatCLRMembershipInt64ZhCN,
		ScalarText: func(v any) (legacy.Text, error) {
			box, ok := v.(*auth.WAPCounterInt32)
			if !ok || box == nil {
				return nil, errors.New("unexpected COUNT(*) box")
			}
			return legacy.FormatCLRVisitInt32ZhCN(box.Value)
		},
		ParseInt32: func(text legacy.Text) (int32, error) {
			n, err := strconv.ParseInt(text.String(), 10, 32)
			return int32(n), err
		},
		Dataset: auth.WAPSigninListDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN(), GetEnumerator: func(rows *auth.WAPCounterRows) (auth.WAPSigninListEnumerator, error) {
			return &signinStorageTestEnumerator{rows: rows.Values, index: -1}, nil
		}},
	}
	where := legacy.TextFromString("siteid=1000")
	for _, table := range []string{"wap_qiandao", "wap_qiandao_total"} {
		t.Run("empty-"+table, func(t *testing.T) {
			var count int32
			var models []*auth.WAPSigninModel
			var err error
			if table == "wap_qiandao" {
				count, err = bll.GetListCount(ctx, where, options)
				if err == nil {
					models, err = bll.GetList(ctx, 3, where, legacy.TextFromString("id desc"), options)
				}
			} else {
				count, err = bll.GetListCount2(ctx, where, options)
				if err == nil {
					models, err = bll.GetListHot(ctx, 3, where, legacy.TextFromString("Total desc"), options)
				}
			}
			if err != nil || count != 0 || models != nil {
				t.Fatal("real empty count/list differs", err, count)
			}
			w.QueryCases++
			identity(t)
		})
	}
	for id := int64(1); id <= 7; id++ {
		site := int64(1000)
		if id == 7 {
			site = 2000
		}
		date := "2026-11-12 13:14:15.003"
		if id == 6 {
			date = "2026-11-11 13:14:15.007"
		}
		var content any = fmt.Sprintf("owned-%d <>&", id)
		if id == 2 {
			content = nil
		}
		exec(t, "INSERT INTO `wap_qiandao` (`ID`,`userid`,`content`,`date`,`siteid`,`hangbiaoshi`) VALUES (?,?,?,?,?,?)", id, 90+id, content, date, site, id)
		exec(t, "INSERT INTO `wap_qiandao_total` (`ID`,`userid`,`Total`,`LastSigninTime`,`siteid`,`hangbiaoshi`) VALUES (?,?,?,?,?,?)", id, 90+id, id, date, site, id)
	}
	for _, name := range []string{"count", "count2", "latest", "today", "hot", "all-no-top", "all-no-order", "nullable-content", "page1", "page2", "page3", "stale-total", "zero-window", "vo2-page", "other-site", "int-overflow"} {
		t.Run(name, func(t *testing.T) {
			var models []*auth.WAPSigninModel
			var err error
			wantIDs := []int64{}
			switch name {
			case "count", "count2":
				var n int32
				if name == "count" {
					n, err = bll.GetListCount(ctx, where, options)
				} else {
					n, err = bll.GetListCount2(ctx, where, options)
				}
				if err != nil || n != 6 {
					t.Fatal("real site COUNT(*) differs", n, err)
				}
				w.QueryCases++
				identity(t)
				return
			case "latest":
				models, err = bll.GetList(ctx, 3, where, legacy.TextFromString("id desc"), options)
				wantIDs = []int64{6, 5, 4}
			case "today":
				models, err = bll.GetList(ctx, 3, legacy.TextFromString("siteid=1000 and year(date)= 2026  and month(date)= 11 and day(date)= 12"), legacy.TextFromString("id asc"), options)
				wantIDs = []int64{1, 2, 3}
			case "hot":
				models, err = bll.GetListHot(ctx, 3, where, legacy.TextFromString("Total desc"), options)
				wantIDs = []int64{6, 5, 4}
			case "all-no-top":
				models, err = bll.GetList(ctx, 0, where, legacy.TextFromString("id desc"), options)
				wantIDs = []int64{6, 5, 4, 3, 2, 1}
			case "all-no-order":
				models, err = bll.GetList(ctx, 0, where, legacy.Text{}, options)
				wantIDs = []int64{1, 2, 3, 4, 5, 6}
			case "nullable-content":
				models, err = bll.GetList(ctx, 0, where, legacy.TextFromString("id asc"), options)
				wantIDs = []int64{1, 2, 3, 4, 5, 6}
				if err == nil && (len(models) != 6 || models[1].Content == nil || len(models[1].Content) != 0) {
					t.Fatal("DBNull content did not become original nonnil empty String")
				}
			case "page1":
				models, err = bll.GetListVo(ctx, 2, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 6, 1, options)
				wantIDs = []int64{6, 5}
			case "page2":
				models, err = bll.GetListVo(ctx, 2, 2, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 6, 1, options)
				wantIDs = []int64{4, 3}
			case "page3":
				models, err = bll.GetListVo(ctx, 2, 3, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 6, 1, options)
				wantIDs = []int64{2, 1}
			case "stale-total":
				models, err = bll.GetListVo(ctx, 2, 3, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 5, 1, options)
				wantIDs = []int64{1}
			case "zero-window":
				models, err = bll.GetListVo(ctx, 0, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), 6, 1, options)
				if err != nil || models != nil {
					t.Fatal("zero window returns invented rows", err)
				}
				w.QueryCases++
				identity(t)
				return
			case "vo2-page":
				models, err = bll.GetListVo2(ctx, 2, 2, where, legacy.TextFromString("*"), legacy.TextFromString("Total"), 6, 1, options)
				wantIDs = []int64{4, 3}
				if err == nil && (len(models) != 2 || models[0].IDNum != 4 || models[1].IDNum != 3) {
					t.Fatal("Vo2 Total->idnum differs")
				}
			case "other-site":
				models, err = bll.GetList(ctx, 3, legacy.TextFromString("siteid=2000"), legacy.TextFromString("id desc"), options)
				wantIDs = []int64{7}
			case "int-overflow":
				models, err = bll.GetListVo(ctx, 1, 1, where, legacy.TextFromString("*"), legacy.TextFromString("id"), math.MaxInt32+1, 1, options)
				if models != nil || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("Int32 binding failure lost", err)
				}
				w.QueryCases++
				identity(t)
				return
			}
			if err != nil || len(models) != len(wantIDs) {
				t.Fatal("real MySQL list/page failed", err, len(models), wantIDs)
			}
			gotIDs := make([]int64, len(models))
			for i, m := range models {
				gotIDs[i] = m.ID
			}
			if name == "all-no-order" {
				slices.Sort(gotIDs)
			}
			if !slices.Equal(gotIDs, wantIDs) {
				t.Fatal("original window/order/site result differs", gotIDs, wantIDs)
			}
			if name == "latest" && (!slices.Equal(models[0].Content, legacy.TextFromString("owned-6 <>&")) || models[0].Date.Ticks != 639299996550000000) {
				t.Fatal("raw text or CLR date mapping differs")
			}
			w.QueryCases++
			identity(t)
		})
	}
	t.Run("null-total", func(t *testing.T) {
		exec(t, "UPDATE `wap_qiandao_total` SET `Total`=NULL WHERE `ID`=1")
		profile := options
		var current *auth.WAPSigninModel
		var buffer *auth.WAPSigninListBuffer
		profile.BufferCreated = func(b *auth.WAPSigninListBuffer) { buffer = b }
		profile.Dataset.NewModel = func(m *auth.WAPSigninModel) error { current = m; return nil }
		models, err := bll.GetListHot(ctx, 0, where, legacy.TextFromString("Total desc"), profile)
		if models != nil || !errors.Is(err, legacy.ErrCLRFormat) || current == nil || current.ID != 1 || current.UserID != 91 || buffer == nil || len(buffer.Models) != 5 {
			t.Fatal("real NULL Total did not fail at original mandatory mapper phase", err)
		}
		w.QueryCases++
		identity(t)
	})
	for _, name := range []string{"tied-hot", "tied-page", "nullable-sort"} {
		t.Run(name, func(t *testing.T) {
			var hang any = int64(7)
			if name == "nullable-sort" {
				hang = nil
			}
			exec(t, "UPDATE `wap_qiandao_total` SET `Total`=5,`hangbiaoshi`=? WHERE `siteid`=1000", hang)
			var models []*auth.WAPSigninModel
			var err error
			if name == "tied-page" {
				models, err = bll.GetListVo2(ctx, 10, 1, where, legacy.TextFromString("*"), legacy.TextFromString("Total"), 6, 1, options)
			} else {
				models, err = bll.GetListHot(ctx, 10, where, legacy.TextFromString("Total desc"), options)
			}
			if err != nil || len(models) != 6 {
				t.Fatal("ordinary tied/nullable ranking rejected", err, len(models))
			}
			ids := make([]int64, len(models))
			for i, m := range models {
				ids[i] = m.ID
			}
			slices.Sort(ids)
			if !slices.Equal(ids, []int64{1, 2, 3, 4, 5, 6}) {
				t.Fatal("tied ranking dropped/duplicated rows", ids)
			}
			w.QueryCases++
			identity(t)
		})
	}
	for _, table := range []string{"wap_qiandao", "wap_qiandao_config", "wap_qiandao_total"} {
		t.Run("identity-"+table, func(t *testing.T) {
			// This DDL is restricted to cloned tables inside the owned schema.
			identity(t)
			seed := int64(25)
			if table == "wap_qiandao_config" {
				seed = 8
			}
			if table == "wap_qiandao_total" {
				seed = 3
			}
			exec(t, "DELETE FROM `"+table+"`")
			exec(t, "INSERT INTO `"+table+"` (`ID`) VALUES (1),(1)")
			exec(t, "ALTER TABLE `"+table+"` ADD INDEX `kelin_signin_identity_id` (`ID`), MODIFY COLUMN `ID` BIGINT NOT NULL AUTO_INCREMENT, AUTO_INCREMENT="+strconv.FormatInt(seed, 10))
			var nonUnique, columns int
			if err := db.QueryRowContext(ctx, "SELECT MIN(NON_UNIQUE),COUNT(*) FROM information_schema.STATISTICS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? AND INDEX_NAME='kelin_signin_identity_id'", table).Scan(&nonUnique, &columns); err != nil || nonUnique != 1 || columns != 1 {
				t.Fatal("identity adaptation added a unique/compound constraint")
			}
			result, err := db.ExecContext(ctx, "INSERT INTO `"+table+"` (`siteid`) VALUES (?)", 1000)
			if err != nil {
				t.Fatal("owned identity insert failed")
			}
			id, err := result.LastInsertId()
			if err != nil || id != seed {
				t.Fatal("saved source-next identity not retained", id, seed)
			}
			result, err = db.ExecContext(ctx, "INSERT INTO `"+table+"` (`siteid`) VALUES (?)", 1000)
			if err != nil {
				t.Fatal("owned next identity insert failed")
			}
			id, err = result.LastInsertId()
			if err != nil || id != seed+1 {
				t.Fatal("identity increment not one", id)
			}
			var duplicates int
			if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"` WHERE `ID`=1").Scan(&duplicates); err != nil || duplicates != 2 {
				t.Fatal("existing duplicate IDs not preserved")
			}
			w.IdentityCases++
			identity(t)
		})
	}
	if w.QueryCases != 22 || w.IdentityCases != 3 {
		t.Fatal("actual MySQL scope incomplete", w.QueryCases, w.IdentityCases)
	}
	encoded, err := json.Marshal(w)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("SIGNIN_MYSQL_WITNESS " + string(encoded))
}
