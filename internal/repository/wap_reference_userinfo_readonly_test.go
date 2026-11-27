package repository

import (
	"context"
	"crypto/sha256"
	"database/sql/driver"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Existing restored rows only. Each newly opened server session is read-only;
// the guard additionally rejects non-SELECT commands before driver execution.
func TestExistingReferenceUserInfoReadOnly(t *testing.T) {
	if os.Getenv("KELIN_REFERENCE_USERINFO_READONLY") != "1" {
		t.Skip("explicit restored database read-only qualification only")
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
		t.Fatal("not the authorized restored working database")
	}
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" {
			if !strings.HasPrefix(query, "SELECT ") || strings.Contains(query, ";") || strings.Contains(query, " INTO ") || strings.Contains(query, " FOR UPDATE") {
				return errors.New("read-only replay rejected command")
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
		if err := rows.Next(values); err != nil {
			return err
		}
		text := func(v driver.Value) string {
			if b, ok := v.([]byte); ok {
				return string(b)
			}
			return fmt.Sprint(v)
		}
		if text(values[0]) != cfg.MySQL.Database || text(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || !strings.HasPrefix(text(values[2]), cfg.MySQL.Username+"@") || text(values[3]) != "13306" {
			return errors.New("database/session identity mismatch")
		}
		if err := rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("missing native session initializer")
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
	instance, txt := legacy.TextFromString("kelinkWAP_Check"), legacy.TextFromString
	b, err := runtime.NewUserBLL(instance)
	if err != nil {
		t.Fatal(err)
	}
	user, err := b.GetReferenceUserInfo(ctx, txt("1000"), txt("1000"))
	if err != nil || user == nil || user.UserID != 1000 || user.SiteID != 1000 {
		t.Fatal("real target hydration failed", err)
	}
	state, err := auth.NewWAPReferenceUserInfoState(func(legacy.Text) (legacy.Text, error) { return instance, nil })
	if err != nil {
		t.Fatal(err)
	}
	state.SiteID, state.ClassID, state.HTTPStart = txt("1000"), txt("0"), txt("http://127.0.0.1:8080/")
	c, err := runtime.Resolve(instance)
	if err != nil {
		t.Fatal(err)
	}
	cache := map[string]*auth.WAPReferenceUserInfoSummary{}
	reads, inserted := 0, false
	steps := auth.WAPReferenceUserInfoSummarySteps{
		CacheGet: func(key legacy.Text) (any, error) { return cache[key.String()], nil },
		CacheInsert: func(key legacy.Text, value *auth.WAPReferenceUserInfoSummary, expiry time.Time) error {
			cache[key.String()] = value
			inserted = expiry.After(time.Now())
			return nil
		},
		UTCNow: func() (time.Time, error) { return time.Now().UTC(), nil },
		NewBLL: func(kind string, name legacy.Text) (any, error) { return runtime.NewReferenceUserInfoBLL(kind, name) },
		Count: func(b any, where legacy.Text) (int64, error) {
			reads++
			return b.(*WAPReferenceUserInfoBLL).Count(ctx, where)
		},
		List: func(b any, q auth.WAPReferenceUserInfoListQuery) ([]auth.WAPReferenceUserInfoItem, error) {
			reads++
			return b.(*WAPReferenceUserInfoBLL).List(ctx, q)
		},
		ClanHTML: func() (legacy.Text, error) {
			reads++
			_, err := c.ReferenceUserInfoClan(ctx, 1000, 1000)
			return legacy.Text{}, err
		},
	}
	if err := auth.LoadWAPReferenceUserInfoSummary(state, 1000, 1000, steps); err != nil {
		t.Fatal("real summary read failed", err)
	}
	if reads != 9 || !inserted || state.Summary == nil {
		t.Fatal("summary read/cache order", reads, inserted)
	}
	if err := auth.LoadWAPReferenceUserInfoSummary(state, 1000, 1000, steps); err != nil || reads != 9 {
		t.Fatal("public summary cache hit reread database", err)
	}
	for _, tc := range []struct {
		table, predicate string
		got              int64
	}{
		{"wap_rizhi", "ischeck=0 AND ishidden=0 AND book_type=0 AND userid=1000 AND makerid=1000", state.Summary.RizhiCount},
		{"wap_album", "ischeck=0 AND ishidden=0 AND userid=1000 AND makerid=1000", state.Summary.AlbumCount},
		{"wap2_userguessbook", "ischeck=0 AND siteid=1000 AND userid=1000", state.Summary.GuessBookCount},
		{"wap_friends", "siteid=1000 AND friendtype=0 AND frienduserid=1000", state.Summary.Fans},
	} {
		var want int64
		if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+tc.table+"` WHERE "+tc.predicate).Scan(&want); err != nil || want != tc.got {
			t.Fatal("independent public count differs", tc.table, err)
		}
	}
	if _, err := c.ReferenceUserInfoBackground(ctx, txt("1000"), txt("1000")); err != nil {
		t.Fatal("real background", err)
	}
	if _, err := c.ReferenceUserInfoClassAdmin(ctx, txt("/"), txt("0"), txt("1000"), txt("1000")); err != nil {
		t.Fatal("real class admin", err)
	}
	friends, err := runtime.NewReferenceUserInfoBLL("wap_friends", instance)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := friends.Friend(ctx, 1000, 1000, 0, 1000); err != nil {
		t.Fatal("real friend read", err)
	}
	t.Logf("restored read-only UserInfo: target=1000 public_counts=%d/%d/%d/%d lists=%d/%d/%d/%d; no Page_Load, Visit, form submission or business write", state.Summary.RizhiCount, state.Summary.AlbumCount, state.Summary.GuessBookCount, state.Summary.Fans, len(state.Summary.Logs), len(state.Summary.Rizhi), len(state.Summary.Album), len(state.Summary.Guestbook))
}
