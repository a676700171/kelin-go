package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"regexp"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type signinReadMySQLWitness struct {
	Schema     string `json:"schema"`
	UUID       string `json:"uuid"`
	Connection int64  `json:"connection"`
	Cases      int    `json:"cases"`
}

func TestWAPSigninReadMySQL(t *testing.T) {
	schema := os.Getenv("KELIN_SIGNIN_READ_MYSQL_DATABASE")
	if !regexp.MustCompile(`^kelin_signin_read_mysql_[0-9a-f]{32}$`).MatchString(schema) ||
		os.Getenv("KELIN_SIGNIN_READ_MYSQL_USER") != "root" || os.Getenv("KELIN_SIGNIN_READ_MYSQL_PASSWORD") == "" {
		t.Fatal("requires this new gate's owned MySQL schema and credential")
	}
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.Net, cfg.Addr, cfg.DBName = "root", os.Getenv("KELIN_SIGNIN_READ_MYSQL_PASSWORD"), "tcp", "127.0.0.1:13306", schema
	cfg.ParseTime = false
	cfg.Params = map[string]string{"charset": "utf8mb4"}
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 15*time.Second, 120*time.Second, 120*time.Second
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal("owned MySQL open failed")
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 180*time.Second)
	defer cancel()
	witness := signinReadMySQLWitness{Schema: schema}
	identity := func(t *testing.T) {
		t.Helper()
		var gotSchema, uuid string
		var id int64
		if err := db.QueryRowContext(ctx, "SELECT DATABASE(),@@server_uuid,CONNECTION_ID()").Scan(&gotSchema, &uuid, &id); err != nil {
			t.Fatal("owned identity query failed")
		}
		if gotSchema != schema || uuid != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || id <= 0 || witness.Connection != 0 && id != witness.Connection {
			t.Fatal("owned schema/server/physical connection changed")
		}
		witness.UUID, witness.Connection = uuid, id
	}
	identity(t)
	for _, table := range []string{"user", "wap_qiandao_total"} {
		var count int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&count); err != nil || count != 0 {
			t.Fatal("requires fresh empty owned clone", err)
		}
	}
	exec := func(t *testing.T, command string, values ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, command, values...); err != nil {
			t.Fatalf("owned fixture write failed: %T", err)
		}
	}
	// The fixed, verified owned DB is the only write target. No source table,
	// constraint or NULL declaration is changed to accommodate a fixture.
	exec(t, "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`moneyname`) VALUES (?,?,?,?,?)", int64(101), int64(2000), "raw&/<x>", "password-value", "money-value")
	exec(t, "INSERT INTO `user` (`userid`,`siteid`,`nickname`,`password`,`moneyname`) VALUES (?,?,?,?,?)", int64(102), int64(3000), "nullable-money", "password-value", nil)
	date := "2026-11-12 13:14:15.003"
	for _, row := range []struct {
		id, user, site int64
		total, date    any
	}{
		{1, 201, 2000, int64(37), date},
		{2, 202, 3000, nil, date},
		{3, 203, 4000, int64(41), nil},
		{4, 204, 2000, int64(43), date},
		{5, 204, 5000, int64(47), "2026-11-11 13:14:15.007"},
	} {
		exec(t, "INSERT INTO `wap_qiandao_total` (`ID`,`userid`,`Total`,`LastSigninTime`,`siteid`,`hangbiaoshi`) VALUES (?,?,?,?,?,?)",
			row.id, row.user, row.total, row.date, row.site, int32(7))
	}
	dal := &auth.WAPSigninReadDAL{Connection: &WAPBLLConnection{CommandDB: db}}
	options := auth.WAPSigninReadQueryOptions{Dataset: auth.WAPSigninSparseDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()}}
	for _, name := range []string{"Duser-success", "Total2-success", "Duser-empty", "Total2-empty", "Duser-money-null", "Total2-total-null", "Total2-date-null", "Total2-same-user-ties"} {
		t.Run(name, func(t *testing.T) {
			profile := options
			if name == "Duser-success" || name == "Duser-empty" || name == "Duser-money-null" {
				id := int64(101)
				if name == "Duser-empty" {
					id = 9999
				} else if name == "Duser-money-null" {
					id = 102
				}
				model, err := dal.Duser(ctx, id, profile)
				if err != nil {
					t.Fatalf("actual Duser failed: %T", err)
				}
				var want *auth.WAPSigninUserModel
				if name == "Duser-success" {
					want = &auth.WAPSigninUserModel{Nickname: legacy.TextFromString("raw&/<x>"), Password: legacy.TextFromString("password-value"), MoneyName: legacy.TextFromString("money-value")}
				} else if name == "Duser-money-null" {
					want = &auth.WAPSigninUserModel{Nickname: legacy.TextFromString("nullable-money"), Password: legacy.TextFromString("password-value"), MoneyName: legacy.Text{}}
				}
				if !reflect.DeepEqual(model, want) {
					t.Fatalf("Duser raw strings/NULL/default fields differ: %#v", model)
				}
			} else {
				id := int64(201)
				switch name {
				case "Total2-empty":
					id = 9999
				case "Total2-total-null":
					id = 202
				case "Total2-date-null":
					id = 203
				case "Total2-same-user-ties":
					id = 204
				}
				var captured *auth.WAPSigninTotalModel
				profile.TotalCreated = func(m *auth.WAPSigninTotalModel) { captured = m }
				model, err := dal.TotalSignins2(ctx, id, profile)
				if name == "Total2-total-null" {
					if !errors.Is(err, legacy.ErrCLRFormat) || model != nil || !reflect.DeepEqual(captured, &auth.WAPSigninTotalModel{}) {
						t.Fatal("actual NULL Total lost parse failure/zero model")
					}
				} else if err != nil {
					t.Fatalf("actual Total2 failed: %T", err)
				} else if name == "Total2-empty" {
					if model != nil {
						t.Fatal("actual empty Total2 gained model")
					}
				} else if name == "Total2-same-user-ties" {
					// Original TOP1 has no ORDER BY or site filter. Either
					// independently specified candidate is admissible.
					if !reflect.DeepEqual(model, &auth.WAPSigninTotalModel{IDNum: 43}) &&
						!reflect.DeepEqual(model, &auth.WAPSigninTotalModel{IDNum: 47}) {
						t.Fatal("actual tied query rejected original candidate set or read unused date")
					}
				} else {
					want := int64(37)
					if name == "Total2-date-null" {
						want = 41
					}
					if !reflect.DeepEqual(model, &auth.WAPSigninTotalModel{IDNum: want}) {
						t.Fatalf("Total2 read unused date or changed Total: %#v", model)
					}
				}
			}
			witness.Cases++
			identity(t)
		})
	}
	identity(t)
	encoded, err := json.Marshal(witness)
	if err != nil {
		t.Fatal("witness encoding failed")
	}
	t.Logf("SIGNIN_READ_MYSQL_WITNESS %s", encoded)
}
