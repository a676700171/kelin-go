package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"math"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkBLLTestSession() []driver.Value {
	return []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(67108864), int64(1), int64(1)}
}

func expectLinkBLLSession(mock sqlmock.Sqlmock, values []driver.Value) {
	mock.ExpectQuery(regexp.QuoteMeta(linkAddSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow(values...))
}

func expectLinkBLLMetadata(mock sqlmock.Sqlmock, ddl, grant string, trigger int) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", ddl))
	if grant == "" {
		return
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant)).RowsWillBeClosed()
	if trigger >= 0 {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(trigger))
	}
}

func expectLinkBLLAllocator(mock sqlmock.Sqlmock, id driver.Value) {
	mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0")).WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'")).WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(id))
}

func expectLinkBLLGuard(mock sqlmock.Sqlmock, allocator int64) {
	expectLinkBLLSession(mock, linkBLLTestSession())
	expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
	expectLinkBLLAllocator(mock, allocator)
}

func linkBLLFailOpenDB(t *testing.T) *sql.DB {
	t.Helper()
	userVisitReadDriverOnce.Do(func() { sql.Register("wap-user-visit-test-fail-open", userVisitReadFailOpenDriver{}) })
	db, err := sql.Open("wap-user-visit-test-fail-open", "controlled-link")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestWAPLinkBLLIncrement(t *testing.T) {
	x := legacy.TextFromString
	t.Run("constructor-static-before-resolve-and-saved-owner", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		failure := errors.New("named connection failure")
		r := &WAPBLLRuntime{}
		r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
			if r.LastLinkInstance().String() != instance.String() {
				t.Fatal("static assignment after resolve")
			}
			if instance.String() == "saved" {
				return c, nil
			}
			if instance.String() == "fail" {
				return nil, failure
			}
			return decoy, nil
		}
		b, err := r.NewLinkBLL(x("saved"))
		if err != nil {
			t.Fatal(err)
		}
		_, err = r.NewLinkBLL(x("later"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.NewLinkBLL(x("fail")); err != failure || r.LastLinkInstance().String() != "fail" || r.LastInstance().String() != "" || r.LastClassInstance().String() != "" {
			t.Fatal(err)
		}
		expectLinkBLLGuard(mock, 731)
		mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...).WillReturnResult(sqlmock.NewResult(731, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(731)))
		id, err := b.Add(context.Background(), linkAddTestModel())
		if err != nil || id != 731 {
			t.Fatal(id, err)
		}
	})
	t.Run("saved-pool-open-precedes-date-and-int-provider", func(t *testing.T) {
		b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
		model := linkAddTestModel()
		model.BookDate.Ticks = 0
		model.Good = math.MaxInt32 + 1
		before := userVisitReadOpenCalls.Load()
		if _, err := b.Add(context.Background(), model); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
			t.Fatal(err)
		}
	})
	t.Run("null-model-property-access-precedes-open", func(t *testing.T) {
		b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
		before := userVisitReadOpenCalls.Load()
		if _, err := b.Add(context.Background(), nil); err != legacy.ErrCLRNullString || userVisitReadOpenCalls.Load() != before {
			t.Fatal(err)
		}
	})
	t.Run("provider-error-after-open-before-metadata", func(t *testing.T) {
		c, _ := userVisitReadTestConnection(t)
		m := linkAddTestModel()
		m.Good = math.MaxInt32 + 1
		if _, err := (&WAPLinkBLL{connection: c}).Add(context.Background(), m); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(err)
		}
	})
	t.Run("exact-observed-ddl-no-primary-or-invented-default", func(t *testing.T) {
		path := os.Getenv("KELIN_LINK_METADATA")
		if path == "" {
			t.Fatal("Pinned original observation is required")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var observed struct {
			DDL string `json:"ddl"`
		}
		if err := json.Unmarshal(data, &observed); err != nil {
			t.Fatal(err)
		}
		if !linkAddDDLProven(observed.DDL) || !linkAddDDLProven(linkAddDDL) {
			t.Fatal("Mapped observation not admitted")
		}
		for _, ddl := range []string{strings.Replace(linkAddDDL, "UNIQUE KEY `PK_wap_link`", "PRIMARY KEY", 1), strings.Replace(linkAddDDL, "`book_date` datetime DEFAULT NULL", "`book_date` datetime DEFAULT CURRENT_TIMESTAMP", 1), strings.Replace(linkAddDDL, "`last_time` datetime(3) DEFAULT NULL", "`last_time` datetime(3) DEFAULT CURRENT_TIMESTAMP(3)", 1), strings.Replace(linkAddDDL, "varchar(255)", "varchar(256)", 1), strings.Replace(linkAddDDL, "AUTO_INCREMENT,", "AUTO_INCREMENT=9,", 1)} {
			if linkAddDDLProven(ddl) {
				t.Fatal("Altered mapping accepted", ddl)
			}
		}
	})
	t.Run("session-and-trigger-visibility-reject-before-insert", func(t *testing.T) {
		for _, index := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 10} {
			conn, mock := linkAddTestConnection(t)
			values := linkBLLTestSession()
			if index == 0 {
				values[index] = ""
			} else if index == 1 {
				values[index] = "+00:00"
			} else if index == 3 || index == 4 || index == 5 {
				values[index] = "latin1"
			} else if index == 7 {
				values[index] = "role"
			} else {
				values[index] = int64(0)
			}
			expectLinkBLLSession(mock, values)
			if err := guardWAPLinkAdd(context.Background(), conn, 4096); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(index, err)
			}
		}
		conn, mock := linkAddTestConnection(t)
		expectLinkBLLSession(mock, linkBLLTestSession())
		expectLinkBLLMetadata(mock, linkAddDDL, "GRANT SELECT ON `kelin`.`wap_link` TO `fixture`@`localhost`", -1)
		if err := guardWAPLinkAdd(context.Background(), conn, 4096); err == nil {
			t.Fatal(err)
		}
		conn, mock = linkAddTestConnection(t)
		expectLinkBLLSession(mock, linkBLLTestSession())
		expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 1)
		if err := guardWAPLinkAdd(context.Background(), conn, 4096); err == nil {
			t.Fatal("Unproved trigger identity domain admitted")
		}
	})
	t.Run("allocator-and-escaped-grant-own-lease-qualification", func(t *testing.T) {
		for _, id := range []driver.Value{nil, int64(0), int64(math.MaxInt64), int64(1), int64(math.MaxInt32) + 1} {
			conn, mock := linkAddTestConnection(t)
			expectLinkBLLSession(mock, linkBLLTestSession())
			expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
			expectLinkBLLAllocator(mock, id)
			err := guardWAPLinkAdd(context.Background(), conn, 4096)
			good := id != nil && id.(int64) > 0 && id.(int64) < math.MaxInt64
			if good && err != nil || !good && !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(id, err)
			}
		}
		for _, partial := range []int{0, 1} {
			conn, mock := linkAddTestConnection(t)
			values := linkBLLTestSession()
			values[6] = "own_db"
			expectLinkBLLSession(mock, values)
			expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `own\\_db`.* TO `fixture`@`localhost`", -1)
			mock.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(partial))
			if partial == 0 {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'")).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
				expectLinkBLLAllocator(mock, 731)
			}
			err := guardWAPLinkAdd(context.Background(), conn, 4096)
			if partial == 0 && err != nil || partial == 1 && err == nil {
				t.Fatal(partial, err)
			}
		}
	})
	t.Run("bll-identity-overflow-retains-autocommit-prefix", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectLinkBLLGuard(mock, math.MaxInt32+1)
		mock.ExpectExec(regexp.QuoteMeta(linkAddInsertSQL)).WithArgs(linkAddTestArgs()...).WillReturnResult(sqlmock.NewResult(math.MaxInt32+1, 1))
		mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(math.MaxInt32) + 1))
		if _, err := (&WAPLinkBLL{connection: c}).Add(context.Background(), linkAddTestModel()); !errors.Is(err, legacy.ErrCLROverflow) {
			t.Fatal(err)
		}
	})
}
