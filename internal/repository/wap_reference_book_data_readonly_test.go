package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceBookDataRestoredReadOnly(t *testing.T) {
	dsn := os.Getenv("KELIN_REFERENCE_READONLY_DSN")
	if dsn == "" {
		t.Skip("explicit restored read-only DSN required")
	}
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		t.Fatal("invalid read-only DSN")
	}
	if cfg.Net != "tcp" || cfg.Addr != "127.0.0.1:13306" || cfg.DBName != "kelin_runtime_work_a996309d38784182af838919cb9d3ae6" {
		t.Fatal("not the selected restored database")
	}
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["transaction_read_only"] = "1"
	cfg.ParseTime = false
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(2)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var readOnly int
	if err := db.QueryRowContext(ctx, "SELECT @@session.transaction_read_only").Scan(&readOnly); err != nil || readOnly != 1 {
		t.Fatal("read-only session not established", err, readOnly)
	}
	conn := &WAPBLLConnection{CommandDB: db}
	b := &WAPBBSListBLL{ctx: ctx, dal: &wapBBSListDAL{connection: conn}}
	book, err := b.GetReferenceModel(568)
	if err != nil || book == nil || book.Model == nil {
		t.Fatal("reference restored post", err)
	}
	var reward sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT myGetMoney FROM wap_bbs WHERE id=568").Scan(&reward); err != nil || book.Data.MyGetMoney != reward.Int64 {
		t.Fatal("restored reward differs", err)
	}
	var post, count int64
	err = db.QueryRowContext(ctx, "SELECT bookid,COUNT(*) FROM wap_bbsre WHERE devid='1000' AND ischeck=0 AND book_top=0 GROUP BY bookid ORDER BY MAX(id) DESC LIMIT 1").Scan(&post, &count)
	if err != nil {
		t.Fatal("nonempty restored reply required", err)
	}
	replies := &WAPBBSReplyBLL{ctx: ctx, dal: &wapBBSReplyDAL{connection: conn}}
	x := legacy.TextFromString
	list, err := replies.GetReferenceListVo(5, 1, x(fmt.Sprintf("  devid='1000' and bookid=%d and ischeck=0 and book_top=0 ", post)), x("*"), x("id"), count, 1)
	if err != nil || list == nil || len(list.Rows) == 0 {
		t.Fatal("nonempty restored reference replies", err)
	}
	ids, seen := []int64{}, map[int64]bool{}
	for _, row := range list.Rows {
		if row.Reference == nil {
			t.Fatal("profile not mapped")
		}
		var head, sex, online sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT headimg,sex,isonline FROM wap_bbsre_view WHERE id=?", row.ID).Scan(&head, &sex, &online); err != nil {
			t.Fatal(err)
		}
		if row.Reference.HeadImg.String() != head.String || row.Reference.Sex.String() != sex.String || row.Reference.IsOnline.String() != online.String {
			t.Fatal("profile differs from the restored view", row.ID)
		}
		if row.UserID > 0 && !seen[row.UserID] {
			ids, seen[row.UserID] = append(ids, row.UserID), true
		}
	}
	users := &WAPUserBLL{dal: &wapUserDAL{connection: conn}}
	models, err := users.GetReferenceReplyUsers(ctx, x("1000"), ids)
	if err != nil || len(models) == 0 {
		t.Fatal("actual nonempty reply-user batch required", err)
	}
	for _, model := range models {
		var idname, end sql.NullString
		if err := db.QueryRowContext(ctx, "SELECT idname,DATE_FORMAT(endTime,'%Y-%m-%d %H:%i:%s') FROM uservo_view WHERE siteid=1000 AND userid=?", model.UserID).Scan(&idname, &end); err != nil {
			t.Fatal(err)
		}
		if model.IDName.String() != idname.String {
			t.Fatal("batch nickname profile differs", model.UserID)
		}
		if end.Valid {
			if model.EndTime.Format("2006-01-02 15:04:05") != end.String {
				t.Fatal("batch expiry differs", model.UserID)
			}
		} else if !model.EndTime.Equal(auth.NewWAPUserModel().EndTime) {
			t.Fatal("NULL expiry changed constructor default", model.UserID)
		}
	}
	t.Logf("read-only restored post 568 board=%d reward=%d; post %d mapped %d actual replies and %d complete user models", book.Model.BookClassID, book.Data.MyGetMoney, post, len(list.Rows), len(models))
}
