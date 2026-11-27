package repository

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Independent fixtures only; no business rows or schema are written here.
func TestIsolatedReferenceGuestbookEditStorage(t *testing.T) {
	if os.Getenv("KELIN_GUESTBOOK_EDIT_ISOLATED") != "1" {
		t.Skip("explicit independent guestbook edit acceptance")
	}
	if os.Getenv("KELIN_GUESTBOOK_ACCEPT_ROOT_PASSWORD") == "" {
		t.Fatal("missing isolated credential")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	control := guestbookAcceptanceDB(t, "", "STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION")
	defer control.Close()
	conn, err := control.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := friendAcceptanceIdentity(ctx, conn, ""); err != nil {
		t.Fatal(err)
	}
	before, err := guestbookAcceptanceWitness(ctx, conn)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("source-before", before)
	var triggers int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE='wap2_userguessbook'", friendAcceptanceSource).Scan(&triggers); err != nil || triggers != 0 {
		t.Fatal("unqualified trigger domain", triggers, err)
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	name := "kelin_guestbook_accept_" + hex.EncodeToString(random[:])
	var present int
	if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
		t.Fatal("not absent", err)
	}
	if _, err := conn.ExecContext(ctx, "CREATE DATABASE `"+name+"` CHARACTER SET utf8mb4 COLLATE utf8mb4_general_ci"); err != nil {
		t.Fatal(err)
	}
	t.Log("CREATED", name)
	defer func() {
		clean, done := context.WithTimeout(context.Background(), 30*time.Second)
		defer done()
		if err := friendAcceptanceIdentity(clean, conn, ""); err != nil {
			t.Error("cleanup identity", err)
			return
		}
		if _, err := conn.ExecContext(clean, "DROP DATABASE `"+name+"`"); err != nil {
			t.Error("owned cleanup failed", err)
			return
		}
		if err := conn.QueryRowContext(clean, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&present); err != nil || present != 0 {
			t.Error("absence not proven", present, err)
			return
		}
		t.Log("DROPPED_ABSENT", name)
		after, err := guestbookAcceptanceWitness(clean, conn)
		if err != nil || after != before {
			t.Error("protected source changed", before, after, err)
			return
		}
		t.Log("source-after-unchanged", after)
	}()
	if _, err := conn.ExecContext(ctx, "CREATE TABLE `"+name+"`.`wap2_userguessbook` LIKE `"+friendAcceptanceSource+"`.`wap2_userguessbook`"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES,NO_ENGINE_SUBSTITUTION", "NO_ENGINE_SUBSTITUTION"} {
		t.Run(mode, func(t *testing.T) {
			db := guestbookAcceptanceDB(t, name, mode)
			defer db.Close()
			connection, err := db.Conn(ctx)
			if err != nil {
				t.Fatal(err)
			}
			err = friendAcceptanceIdentity(ctx, connection, name)
			connection.Close()
			if err != nil {
				t.Fatal(err)
			}
			c := &WAPBLLConnection{CommandDB: db}
			b := &WAPReferenceGuestbookBLL{connection: c}
			exec := func(query string, args ...any) {
				t.Helper()
				if _, err := db.ExecContext(ctx, query, args...); err != nil {
					t.Fatal(err)
				}
			}
			count := func(query string, args ...any) int {
				t.Helper()
				var n int
				if err := db.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			seed := func(id, site, user, hang int64) {
				exec("INSERT INTO wap2_userguessbook(id,siteid,userid,fromuserid,fromnickname,content,addtime,ischeck,hangbiaoshi) VALUES (?,?,?,23,'author','old','2026-11-09 12:34:56.347',1,?)", id, site, user, hang)
			}
			exec("TRUNCATE TABLE wap2_userguessbook")
			seed(9, 1000, 42, 88)
			item, err := b.GetModel(ctx, 9)
			if err != nil || item == nil || item.AddTime.Ticks%10000000 != 0 {
				t.Fatal("native GetModel", item, err)
			}
			body := "<b>\u4e2d\U0001f642</b>'\x00[img]face/20.gif[/img]"
			item.Content = legacy.TextFromString(body)
			if err := b.Update(ctx, item); err != nil {
				t.Fatal(err)
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook WHERE id=9 AND siteid=1000 AND userid=42 AND fromuserid=23 AND fromnickname='author' AND content=? AND DATE_FORMAT(addtime,'%Y-%m-%d %H:%i:%s.%f')='2026-11-09 12:34:56.000000' AND ischeck=1 AND hangbiaoshi=88", body); got != 1 {
				t.Fatal("full native row differs", got)
			}
			t.Log("PASS full-eight-field-update/ninth-column-preserved/date-reparse")
			item.Content = legacy.Text{0xd800}
			if err := b.Update(ctx, item); err == nil {
				t.Fatal("unpaired text stored")
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook WHERE id=9 AND content=?", body); got != 1 {
				t.Fatal("rejected write mutated row")
			}
			seed(9, 2000, 42, 89)
			seed(9, 1000, 43, 90)
			seed(10, 1000, 42, 91)
			if err := c.DeleteReferenceGuestbook(ctx, 1000, 9, 42); err != nil {
				t.Fatal(err)
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook"); got != 3 {
				t.Fatal("composite delete escaped scope", got)
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook WHERE (siteid=2000 AND id=9 AND userid=42 AND hangbiaoshi=89) OR (siteid=1000 AND id=9 AND userid=43 AND hangbiaoshi=90) OR (siteid=1000 AND id=10 AND userid=42 AND hangbiaoshi=91)"); got != 3 {
				t.Fatal("unrelated native rows changed")
			}
			if err := c.DeleteReferenceGuestbook(ctx, 1000, 9, 42); err != nil {
				t.Fatal("zero affected delete", err)
			}
			t.Log("PASS composite-delete/cross-site/cross-owner/zero-affected")
			model, err := b.GetModel(ctx, 10)
			if err != nil || model == nil {
				t.Fatal(err)
			}
			model.ID = 999
			if err := b.Update(ctx, model); err != nil {
				t.Fatal("zero affected update", err)
			}
			if missing, err := b.GetModel(ctx, 999); err != nil || missing != nil {
				t.Fatal("missing model", missing, err)
			}
			// The source Update uses id alone even when the restored index is not unique.
			seed(10, 2000, 99, 92)
			model.ID = 10
			model.Content = legacy.TextFromString("id-only")
			if err := b.Update(ctx, model); err != nil {
				t.Fatal(err)
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook WHERE id=10 AND siteid=1000 AND userid=42 AND content='id-only' AND hangbiaoshi IN (91,92)"); got != 2 {
				t.Fatal("id-only source Update was narrowed", got)
			}
			t.Log("PASS source-id-only-update/duplicate-id/unchanged-hangbiaoshi")
			// Exercise the real auth reply and DAL on this fixture, not the live HTTP route.
			exec("TRUNCATE TABLE wap2_userguessbook")
			seed(9, 1000, 42, 88)
			x := legacy.TextFromString
			s := auth.NewWAPReferenceGuestbookEditState(x("fixture"), x("0"))
			s.SiteID, s.ClassID, s.UserID, s.Nickname, s.HTTPStart = x("1000"), x("9"), x("42"), x("owner"), x("http://fixture.test/")
			values := map[string]string{"touserid": "42", "reid": "9", "page": "1", "content": "native reply"}
			reset, visit := 0, 0
			p := auth.WAPReferenceGuestbookEditSteps{WAPReferenceGuestbookAddSteps: auth.WAPReferenceGuestbookAddSteps{
				Request: auth.WAPReferenceGuestbookPageSteps{IsPost: func() (bool, error) { return true, nil }, FormValue: func(legacy.Text) (legacy.Text, error) { return x("gomod"), nil }, RequestValue: func(key legacy.Text) (legacy.Text, error) { return x(values[key.String()]), nil }},
				IsLogin: func(legacy.Text, legacy.Text) error { return nil }, NewBLL: func(legacy.Text) (any, error) { return b, nil }, ValidToken: func(legacy.Text, legacy.Text) (bool, error) { return true, nil }, ResetToken: func(legacy.Text, legacy.Text) error { reset++; return nil },
				SessionGet: func(legacy.Text) (any, error) { return nil, nil }, SessionSet: func(legacy.Text, legacy.Text) error { return nil }, CheckIPTime: func(int64) (bool, error) { return false, nil }, IsLockUser: func(legacy.Text, legacy.Text, legacy.Text) (int64, error) { return -1, nil },
				Lower: legacy.CLRLowerZhCN, IndexOf: func(legacy.Text, legacy.Text) (int, error) { return -1, nil }, Now: func() (legacy.CLRDateTimeValue, error) {
					return legacy.CLRBusinessDateTime(time.Date(2026, 11, 9, 12, 34, 56, 0, legacy.Shanghai()), 2)
				}, DateText: func(value legacy.CLRDateTimeValue) (legacy.Text, error) {
					return legacy.FormatCLRReplyDateZhCN(x("{0:MM-dd HH:mm}"), value)
				}, Visit: func(legacy.Text) error { visit++; return nil },
			}, GetModel: func(any, int64) (*auth.WAPReferenceGuestbookItem, error) { return b.GetModel(ctx, 9) }, Update: func(_ any, item *auth.WAPReferenceGuestbookItem) error { return b.Update(ctx, item) }}
			if err := auth.LoadWAPReferenceGuestbookReplyPage(s, p); err != nil || s.INFO.String() != "OK" || reset != 1 || visit != 1 {
				t.Fatal("native page/DAL reply", err, s.INFO, reset, visit)
			}
			if got := count("SELECT COUNT(*) FROM wap2_userguessbook WHERE id=9 AND content=? AND hangbiaoshi=88", "old<br/>?????:native reply <span class=\"right\">11-09 12:34</span>"); got != 1 {
				t.Fatal("native reply payload", got)
			}
			t.Log("PASS auth-reply-to-native-update/controlled-login-token-visit")
		})
	}
}
