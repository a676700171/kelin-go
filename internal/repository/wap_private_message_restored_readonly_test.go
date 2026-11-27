package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/config"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// Uses the restored actor and rejects every non-SELECT application command.
// In particular, this test never calls the detail page's mark-as-read UPDATE.
func TestExistingPrivateMessageRestoredReadOnly(t *testing.T) {
	if os.Getenv("KELIN_PRIVATE_MESSAGE_RESTORED_READONLY") != "1" {
		t.Skip("explicit restored private-message SELECT-only acceptance")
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
		t.Fatal("wrong restored database")
	}
	guard := func(ctx context.Context, conn driver.Conn, query string) error {
		if query != "" {
			if !strings.HasPrefix(query, "SELECT ") || strings.Contains(query, ";") || strings.Contains(query, " INTO ") || strings.Contains(query, " FOR UPDATE") {
				return errors.New("non-SELECT application command rejected")
			}
			return nil
		}
		reader, ok := conn.(driver.QueryerContext)
		if !ok {
			return errors.New("native reader missing")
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
		if text(values[0]) != cfg.MySQL.Database || text(values[1]) != "9389647c-d2a4-11f1-92c6-e43a6e12ac2d" || text(values[2]) != cfg.MySQL.Username+"@127.0.0.1" || text(values[3]) != "13306" {
			return errors.New("server or actor differs")
		}
		if err = rows.Close(); err != nil {
			return err
		}
		executor, ok := conn.(driver.ExecerContext)
		if !ok {
			return errors.New("session initializer missing")
		}
		_, err = executor.ExecContext(ctx, "SET SESSION TRANSACTION READ ONLY", nil)
		return err
	}
	db, err := database.OpenGuardedLegacyCommandPool(cfg.MySQL, guard)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	runtime := NewWAPBLLRuntimeWithCommands(Users{DB: db, Timeout: 15 * time.Second}, db, time.Now)
	x := legacy.TextFromString
	b, err := runtime.NewPrivateMessageBLL(ctx, x("kelinkWAP_Check"))
	if err != nil {
		t.Fatal(err)
	}
	c := b.connection
	before, err := c.referenceUserInfoQuery(ctx, "SELECT * FROM `wap_message` ORDER BY `id`")
	if err != nil || len(before) == 0 {
		t.Fatal("expected restored nonempty message stock", err)
	}
	for _, row := range before {
		id := restoredMessageNumber(t, row, "id")
		got, err := b.GetModel(id)
		if err != nil {
			t.Fatal("GetModel", id, err)
		}
		assertRestoredMessageFields(t, got, row, true)
	}
	if got, err := b.GetModel(-1); err != nil || got != nil {
		t.Fatal("missing message model differs", err)
	}
	for _, sent := range []bool{false, true} {
		predicate := " siteid=1000 and touserid=1000 and isnew < 2 "
		if sent {
			predicate = " siteid=1000 and touserid=1000 and isnew=2 "
		}
		var expected []map[string]sql.NullString
		for _, row := range before {
			if restoredMessageInMailbox(t, row, sent) {
				expected = append(expected, row)
			}
		}
		count, err := b.GetListCount(x(predicate))
		if err != nil || int(count) != len(expected) {
			t.Fatal("restored mailbox count differs", sent, count, len(expected), err)
		}
		for _, direction := range []int64{0, 1} {
			ordered := slices.Clone(expected)
			if direction == 1 {
				slices.Reverse(ordered)
			}
			pages := (len(ordered) + 9) / 10
			if pages == 0 {
				pages = 1
			}
			for page := 1; page <= pages; page++ {
				got, err := b.GetListVo(10, int64(page), x(predicate), x("*"), x("id"), int64(count), direction)
				if err != nil {
					t.Fatal("restored page", sent, direction, page, err)
				}
				lo, hi := min((page-1)*10, len(ordered)), min(page*10, len(ordered))
				if lo == hi {
					if got != nil {
						t.Fatal("empty mailbox must return null list")
					}
					continue
				}
				if got == nil || len(got.Rows) != hi-lo {
					t.Fatal("restored page length differs", sent, direction, page)
				}
				for i, row := range ordered[lo:hi] {
					assertRestoredMessageFields(t, got.Rows[i], row, false)
				}
			}
		}
		t.Logf("restored mailbox sent=%v count=%d; both original sort directions and every page checked", sent, count)
	}
	after, err := c.referenceUserInfoQuery(ctx, "SELECT * FROM `wap_message` ORDER BY `id`")
	if err != nil || !reflect.DeepEqual(before, after) {
		t.Fatal("message stock changed during SELECT-only acceptance", err)
	}
	witness, err := json.Marshal(before)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("restored model rows=%d; all 12 model fields and original 10-field lists checked; full stock SHA256=%x unchanged; no Page_Load, unread UPDATE, fixtures, DDL or grants", len(before), sha256.Sum256(witness))
}

func restoredMessageInMailbox(t *testing.T, row map[string]sql.NullString, sent bool) bool {
	t.Helper()
	// SQL WHERE excludes UNKNOWN, unlike the model's NULL-to-zero defaults.
	for _, name := range []string{"siteid", "touserid", "isnew"} {
		if !row[name].Valid {
			return false
		}
	}
	isnew := restoredMessageNumber(t, row, "isnew")
	return restoredMessageNumber(t, row, "siteid") == 1000 && restoredMessageNumber(t, row, "touserid") == 1000 && ((sent && isnew == 2) || (!sent && isnew < 2))
}

func TestPrivateMessageRestoredMailboxSQLNullOracle(t *testing.T) {
	for _, tc := range []struct {
		name, null, site, owner, isnew string
		inbox, sent                    bool
	}{
		{"read", "", "1000", "1000", "0", true, false},
		{"unread", "", "1000", "1000", "1", true, false},
		{"sent", "", "1000", "1000", "2", false, true},
		{"negative", "", "1000", "1000", "-1", true, false},
		{"other-type", "", "1000", "1000", "3", false, false},
		{"other-site", "", "1001", "1000", "1", false, false},
		{"other-owner", "", "1000", "1001", "1", false, false},
		{"null-site", "siteid", "1000", "1000", "1", false, false},
		{"null-owner", "touserid", "1000", "1000", "1", false, false},
		{"null-isnew", "isnew", "1000", "1000", "1", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := map[string]sql.NullString{"siteid": {String: tc.site, Valid: true}, "touserid": {String: tc.owner, Valid: true}, "isnew": {String: tc.isnew, Valid: true}}
			if tc.null != "" {
				row[tc.null] = sql.NullString{}
			}
			if restoredMessageInMailbox(t, row, false) != tc.inbox || restoredMessageInMailbox(t, row, true) != tc.sent {
				t.Fatal("SQL three-value mailbox predicate differs")
			}
		})
	}
}

func restoredMessageNumber(t *testing.T, row map[string]sql.NullString, name string) int64 {
	t.Helper()
	value, exists := row[strings.ToLower(name)]
	if !exists {
		t.Fatal("raw column missing", name)
	}
	if !value.Valid || value.String == "" {
		return 0
	}
	n, err := strconv.ParseInt(value.String, 10, 64)
	if err != nil {
		t.Fatal("raw integer", name, err)
	}
	return n
}

// The expected fields are decoded from SELECT *, not through the DAL mapper.
func assertRestoredMessageFields(t *testing.T, got *auth.WAPMessageRecord, row map[string]sql.NullString, model bool) {
	t.Helper()
	if got == nil || len(row) != 12 {
		t.Fatal("missing model or unexpected physical column count")
	}
	for name, value := range map[string]int64{"id": got.ID, "siteid": got.SiteID, "userid": got.UserID, "touserid": got.ToUserID, "isnew": got.IsNew, "issystem": got.IsSystem} {
		if value != restoredMessageNumber(t, row, name) {
			t.Fatal("integer field differs", got.ID, name)
		}
	}
	for name, value := range map[string]legacy.Text{"nickname": got.Nickname, "title": got.Title, "content": got.Content} {
		if value == nil || value.String() != row[name].String {
			t.Fatal("text field differs", got.ID, name)
		}
	}
	if model {
		if got.ToNickname == nil || got.ToNickname.String() != row["tonickname"].String || got.HangBiaoShi != restoredMessageNumber(t, row, "HangBiaoShi") {
			t.Fatal("model-only fields differ", got.ID)
		}
	} else if got.ToNickname != nil || got.HangBiaoShi != 0 {
		t.Fatal("list populated fields omitted by original DAL", got.ID)
	}
	var ticks int64
	if row["addtime"].String != "" {
		civil, err := time.Parse("2006-01-02 15:04:05", row["addtime"].String)
		if err != nil {
			t.Fatal("raw date", got.ID, err)
		}
		ticks = 621355968000000000 + civil.Unix()*10000000
	}
	if got.AddTime.Ticks != ticks || got.AddTime.Kind != 0 {
		t.Fatal("date field differs", got.ID)
	}
}
