package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPSigninReadStorage(t *testing.T) {
	for _, state := range []string{"Duser", "Duser-empty", "Duser-null", "Total2", "Total2-empty", "Total2-null-total", "Total2-null-date",
		"open", "query", "type", "command", "parameter-name", "parameter-type", "parameter-box", "parameter-null", "projection"} {
		t.Run(state, func(t *testing.T) {
			user := state == "Duser" || state == "Duser-empty" || state == "Duser-null"
			marker := errors.New("new owned read provider marker")
			d := &signinStorageTestDriver{columns: []string{"Total", "LastSigninTime"}, rows: [][]driver.Value{{int64(37), "2026-11-12 13:14:15.003"}}}
			source := legacy.TextFromString("select Top 1 Total,LastSigninTime from wap_qiandao_total  where userid=@userid ")
			id := int64(math.MinInt64)
			if user {
				d.columns = []string{"nickname", "password", "moneyname"}
				d.rows = [][]driver.Value{{"raw&/<x>", "password-value", "money-value"}}
				source = legacy.TextFromString("select top 1 nickname,password,moneyname from [user]  where userid=@userid ")
				id = math.MaxInt64
			}
			params := []*auth.WAPSigninListParameter{{Name: legacy.TextFromString("@userid"), Type: 0, Value: &auth.WAPCountInt64{Value: id}}}
			typ := int32(1)
			switch state {
			case "Duser-empty", "Total2-empty":
				d.rows = nil
			case "Duser-null", "Total2-null-total":
				d.rows[0][0] = nil
			case "Total2-null-date":
				d.rows[0][1] = nil
			case "open":
				d.openErr = marker
				source = legacy.TextFromString("bad command")
				typ = 99
				params = nil
			case "query":
				d.queryErr = marker
			case "type":
				typ = 99
			case "command":
				source = append(source, legacy.TextFromString(" order by ID desc")...)
			case "parameter-name":
				params[0].Name = legacy.TextFromString("@siteid")
			case "parameter-type":
				params[0].Type = 8
			case "parameter-box":
				params[0].Value = (*auth.WAPCountInt64)(nil)
			case "parameter-null":
				params[0] = nil
			case "projection":
				d.columns[0] = "wrong"
			}
			c := &WAPBLLConnection{CommandDB: signinStorageTestDB(t, d)}
			data, err := c.QueryWAPSigninRead(context.Background(), typ, source, params)
			if state == "open" || state == "query" {
				if !errors.Is(err, marker) || data != nil {
					t.Fatal("provider error was normalized", err)
				}
			} else if state == "type" || state == "command" || state == "parameter-name" || state == "parameter-type" || state == "parameter-box" || state == "parameter-null" || state == "projection" {
				if !errors.Is(err, ErrWAPSigninListStoragePending) || data != nil {
					t.Fatal("unsupported command/parameter/projection silently normalized", err)
				}
			} else if err != nil || data == nil {
				t.Fatal("read dataset failed", err)
			}
			if d.openN != 1 {
				t.Fatal("did not use one physical Open before bind")
			}
			noQuery := state == "open" || state == "type" || state == "command" || state == "parameter-name" || state == "parameter-type" || state == "parameter-box" || state == "parameter-null"
			wantQueries := 1
			if noQuery {
				wantQueries = 0
			}
			if d.queryN != wantQueries {
				t.Fatal("query boundary differs", d.queryN)
			}
			if wantQueries == 1 {
				wantSQL := "select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1"
				if user {
					wantSQL = "select nickname,password,moneyname from `user` where userid=? limit 1"
				}
				if d.sql != wantSQL || len(d.args) != 1 || d.args[0].Ordinal != 1 || d.args[0].Name != "" || d.args[0].Value != id {
					t.Fatal("MySQL translation added filter/order/cast or changed Int64", d.sql, d.args)
				}
			}
			if err != nil {
				return
			}
			rows := data.Tables.Values[0].Rows.Values
			if state == "Duser-empty" || state == "Total2-empty" {
				if len(rows) != 0 {
					t.Fatal("empty result gained row")
				}
				return
			}
			if len(rows) != 1 || len(rows[0].Cells) != len(d.columns) {
				t.Fatal("dataset projection size changed")
			}
			wantCells := map[string]any{"Total": &auth.WAPCountInt64{Value: 37},
				"LastSigninTime": &auth.WAPCounterDateTime{Value: legacy.CLRDateTimeValue{Ticks: 639300860550030000}}}
			if user {
				wantCells = map[string]any{"nickname": &auth.WAPCountString{Value: legacy.TextFromString("raw&/<x>")},
					"password": &auth.WAPCountString{Value: legacy.TextFromString("password-value")}, "moneyname": &auth.WAPCountString{Value: legacy.TextFromString("money-value")}}
			}
			if state == "Duser-null" {
				wantCells["nickname"] = &auth.WAPCountDBNull{}
			} else if state == "Total2-null-total" {
				wantCells["Total"] = &auth.WAPCountDBNull{}
			} else if state == "Total2-null-date" {
				wantCells["LastSigninTime"] = &auth.WAPCountDBNull{}
			}
			if !reflect.DeepEqual(rows[0].Cells, wantCells) {
				t.Fatalf("typed/NULL cells changed: %#v", rows[0].Cells)
			}
		})
	}
}
