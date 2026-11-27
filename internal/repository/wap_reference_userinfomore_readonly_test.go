package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestExistingReferenceUserInfoMoreReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_USERINFOMORE_READONLY") != "1" {
		t.Skip("explicit restored database SELECT-only check")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime configuration differs")
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MySQL.Host != "127.0.0.1" || cfg.MySQL.Port != 13306 || cfg.MySQL.Database != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" || cfg.MySQL.Username != "kelin_actor_a996309d38784182" {
		t.Fatal("wrong database")
	}
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" {
			if !strings.HasPrefix(query, "SELECT ") || strings.Contains(query, ";") || strings.Contains(query, " INTO ") || strings.Contains(query, " FOR UPDATE") {
				return errors.New("non-SELECT rejected")
			}
			return nil
		}
		reader, ok := conn.(driver.QueryerContext)
		if !ok {
			return errors.New("no native reader")
		}
		rows, err := reader.QueryContext(ctx, "SELECT DATABASE(),@@server_uuid,CURRENT_USER(),@@port", nil)
		if err != nil {
			return err
		}
		defer rows.Close()
		values := make([]driver.Value, 4)
		if err = rows.Next(values); err != nil {
			return err
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(values[0]) != cfg.MySQL.Database || text(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || !strings.HasPrefix(text(values[2]), cfg.MySQL.Username+"@") || text(values[3]) != "13306" {
			return errors.New("server/session mismatch")
		}
		if err = rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("no session initializer")
		}
		_, err = executor.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil)
		return err
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 15 * time.Second}, db, time.Now)
	x := legacy.TextFromString
	instance := x("kelinkWAP_Check")
	b, err := runtime.NewUserBLL(instance)
	if err != nil {
		t.Fatal(err)
	}
	c, err := runtime.Resolve(instance)
	if err != nil {
		t.Fatal(err)
	}
	const query = "SELECT `shenggao`,`tizhong`,`xingzuo`,`aihao`,`fenfuo`,`zhiye`,`city`,`mobile`,`email`,`money`,`age`,`MailServerUserName` FROM `user` WHERE `siteid`=1000 AND `userid`=1000 LIMIT 1"
	before, err := c.referenceUserInfoQuery(ctx, query)
	if err != nil || len(before) != 1 {
		t.Fatal("source row missing", err)
	}
	u, err := b.GetReferenceUserInfo(ctx, x("1000"), x("1000"))
	if err != nil || u == nil {
		t.Fatal("target hydration failed", err)
	}
	for _, field := range []string{"shenggao", "tizhong", "xingzuo", "aihao", "fenfuo", "zhiye", "city", "mobile", "email", "MailServerUserName"} {
		want := before[0][strings.ToLower(field)]
		// DataRow.ToString maps DBNull to empty; city also removes brackets.
		wantText := x(want.String)
		if field == "city" {
			wantText = wapInfoUnbracket(wantText)
		}
		got, err := auth.WAPReferenceUserInfoUserText(u, field)
		if err != nil || !slices.Equal(got, wantText) || got == nil {
			t.Fatal("profile mapping differs", field, err)
		}
	}
	for _, field := range []string{"money", "age"} {
		want := before[0][field]
		var number int64
		if want.Valid && want.String != "" {
			number, err = legacy.ParseCLRInt64ZhCN(x(want.String))
			if err != nil {
				t.Fatal("numeric source", field)
			}
		}
		got, err := auth.WAPReferenceUserInfoUserNumber(u, field)
		if err != nil || got != number {
			t.Fatal("numeric mapping differs", field, err)
		}
	}
	for _, lang := range []string{"0", "2"} {
		if _, err = c.ReferenceUserInfoMobile(ctx, u.MailServerUserName, x(lang)); err != nil {
			t.Fatal("real target UA read", err)
		}
	}
	// Also exercise the three-column projection on an actual stored UA, if any.
	ua, err := c.referenceUserInfoQuery(ctx, "SELECT `id`,`nameCN`,`nameEN`,`Mode` FROM `wap2_mobile_UA` LIMIT 1")
	if err != nil {
		t.Fatal(err)
	}
	if len(ua) > 0 {
		id, err := ua[0].text("id")
		if err != nil {
			t.Fatal(err)
		}
		for _, lang := range []string{"0", "2"} {
			column := "nameCN"
			if lang == "2" {
				column = "nameEN"
			}
			name, e1 := ua[0].text(column)
			mode, e2 := ua[0].text("Mode")
			got, e3 := c.ReferenceUserInfoMobile(ctx, id, x(lang))
			if e1 != nil || e2 != nil || e3 != nil || got.String() != name.String()+" "+mode.String() {
				t.Fatal("actual UA mapping differs", lang, e1, e2, e3)
			}
		}
	}
	after, err := c.referenceUserInfoQuery(ctx, query)
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("source profile changed during read-only check", err)
	}
	t.Logf("SELECT-only profile: 12 fields matched, target UA checked in 2 languages, stored UA rows=%d; no Page_Load, Visit, DML or DDL", len(ua))
}
