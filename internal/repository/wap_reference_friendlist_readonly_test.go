package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

func TestExistingReferenceFriendListReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_FRIENDLIST_READONLY") != "1" {
		t.Skip("explicit restored SELECT-only friend list check")
	}
	const path = `D:\kelin-go-runtime\layout-runtime-unified-20261109.yaml`
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != "746CD0ED2749544657F62E3D0F7419A869877D2EE160FE8CA5F04972192766E1" {
		t.Fatal("runtime config differs")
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
			return errors.New("missing native reader")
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
		str := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if str(values[0]) != cfg.MySQL.Database || str(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || str(values[2]) != cfg.MySQL.Username+"@127.0.0.1" || str(values[3]) != "13306" {
			return errors.New("server/session mismatch")
		}
		if err = rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("missing session initializer")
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
	b, err := runtime.NewReferenceFriendListBLL(x("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	c := b.summary.connection
	before, err := c.referenceUserInfoQuery(ctx, "SELECT * FROM `wap_friends` ORDER BY `id`,`HangBiaoShi`")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"0", "1", "2", "4", "5"} {
		incoming := kind == "4"
		q := friendListQuery(20, 1, 0, incoming)
		q.Where = x(" siteid= 1000 and  userid=1000 and friendtype=" + kind)
		if incoming {
			q.Where = x(" siteid= 1000 and frienduserid=1000")
		}
		condition := q.Where
		if incoming {
			condition = x("select count(id) as n from wap_friends_VIEW where " + condition.String())
		}
		count, err := b.Count(ctx, condition, incoming)
		if err != nil {
			t.Fatal(kind, err)
		}
		q.Total = count
		if count == 0 {
			q.Page = 0
		}
		rows, err := b.List(ctx, q, incoming)
		if err != nil {
			t.Fatal(kind, err)
		}
		if count == 0 && rows != nil {
			t.Fatal("empty list is not null", kind)
		}
		t.Logf("type=%s count=%d selected=%d", kind, count, len(rows))
	}
	// Compare the restored VIEW with the original projection, not a guessed type4 table.
	actual, err := c.referenceUserInfoQuery(ctx, "SELECT * FROM `wap_friends_view` ORDER BY `id`,`HangBiaoShi`")
	if err != nil {
		t.Fatal(err)
	}
	expected, err := c.referenceUserInfoQuery(ctx, "SELECT a.id,a.siteid,a.userid,a.HangBiaoShi,a.rank,a.addtime,a.friendtype,b.userid AS frienduserid,b.username AS friendusername,b.nickname AS friendnickname FROM wap_friends a INNER JOIN user b ON a.frienduserid=b.userid WHERE a.friendtype=2 ORDER BY a.id,a.HangBiaoShi")
	if err != nil || !reflect.DeepEqual(actual, expected) {
		t.Fatal("view rows differ", err)
	}
	nick, err := c.ReferenceFriendNickname(ctx, x("1000"), x("1000"))
	if err != nil {
		t.Fatal(err)
	}
	direct, err := c.referenceUserInfoQuery(ctx, "SELECT `nickname` FROM `user` WHERE `siteid`=1000 AND `userid`=1000")
	if err != nil || len(direct) == 0 || nick.String() != direct[0]["nickname"].String {
		t.Fatal("nickname differs", err)
	}
	after, err := c.referenceUserInfoQuery(ctx, "SELECT * FROM `wap_friends` ORDER BY `id`,`HangBiaoShi`")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("relationship rows changed", err)
	}
	t.Logf("SELECT-only saved-owner list/view/nickname checks; actual relationship rows=%d, view rows=%d. No fixtures, DDL, Page_Load or Visit.", len(before), len(actual))
}
