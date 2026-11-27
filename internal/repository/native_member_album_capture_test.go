package repository

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These mock fixtures test exact capture/control flow, not live DB metadata.
func nativeAlbumCaptureTestPool(t *testing.T) (NativeAdminDirectPool, sqlmock.Sqlmock) {
	t.Helper()
	db, m, e := sqlmock.New()
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := m.ExpectationsWereMet(); e != nil {
			t.Error(e)
		}
		_ = db.Close()
	})
	return NativeAdminDirectPool{ReadDB: db, CommandDB: db, Timeout: time.Second, Binding: NativeMemberCommonEffectsBinding{ServerUUID: "album-test-server", Schema: "album_test", Actor: "fixture@localhost"}}, m
}
func nativeAlbumCaptureTestBinding(m sqlmock.Sqlmock) {
	m.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnRows(sqlmock.NewRows([]string{"server", "schema", "actor", "auto", "client", "connection", "results", "zone", "roles", "mode"}).AddRow("album-test-server", "album_test", "fixture@localhost", 1, "utf8mb4", "utf8mb4", "utf8mb4", "+08:00", "NONE", "STRICT_TRANS_TABLES"))
}
func nativeAlbumCaptureTestTables(m sqlmock.Sqlmock, failed string, cause error) {
	for _, name := range nativeAlbumTables {
		q := m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `album_test`.`" + name + "`"))
		if name == failed {
			q.WillReturnError(cause)
		} else {
			q.WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, "CREATE TABLE `"+name+"` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"))
		}
	}
}
func nativeAlbumCaptureTestView(m sqlmock.Sqlmock, name, ddl, charset, collation string, cause error) {
	q := m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE VIEW `album_test`.`" + name + "`"))
	if cause != nil {
		q.WillReturnError(cause)
	} else {
		q.WillReturnRows(sqlmock.NewRows([]string{"View", "Create View", "character_set_client", "collation_connection"}).AddRow(name, ddl, charset, collation))
	}
}

func TestNativeMemberAlbumCaptureKeepsCore11AndFourViewColumns(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 0)
	nativeAlbumCaptureTestTables(m, "", nil)
	albumDDL := "CREATE ALGORITHM=UNDEFINED VIEW `wap_album_view` AS select 1 AS `id`"
	classDDL := "CREATE ALGORITHM=UNDEFINED VIEW `ClassSystypeView` AS select 2 AS `classid`"
	nativeAlbumCaptureTestView(m, "wap_album_view", albumDDL, "utf8mb3", "utf8mb3_general_ci", nil)
	nativeAlbumCaptureTestView(m, "ClassSystypeView", classDDL, "utf8mb4", "utf8mb4_0900_bin", nil)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if e != nil || c.CoreError != nil || c.ViewError != nil || len(c.Tables) != 11 || len(r.Schema) != 11 || len(c.ClassViewAttempts) != 1 || r.AlbumView != albumDDL || r.ClassView != classDDL || r.AlbumViewCharacterSetClient != "utf8mb3" || r.ClassViewCollationConnection != "utf8mb4_0900_bin" {
		t.Fatalf("repository=%+v capture=%+v error=%v", r, c, e)
	}
	names := []string{}
	for _, row := range c.Tables {
		names = append(names, row.RequestedName)
		if row.Cause != nil || row.ActualName != row.RequestedName || r.Schema[row.RequestedName] != row.Definition || !strings.HasPrefix(row.Statement, "SHOW CREATE TABLE `album_test`.") {
			t.Fatal(row)
		}
	}
	if !slices.Equal(names, nativeAlbumTables) {
		t.Fatal(names)
	}
	// Existing title searches call albumListMatcher/publicAlbumMatcher and the
	// SQL80 bundle before Count/TOP. There is no unused TitleLike ready gate.
	if e := r.ValidateNativeAlbumConfiguration(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMemberAlbumCaptureOnly1146AllowsLowercaseClassView(t *testing.T) {
	cases := []struct {
		name  string
		cause error
		lower bool
	}{{"missing", &mysql.MySQLError{Number: 1146, Message: "fixture missing view"}, true}, {"wrapped-missing", errors.Join(errors.New("fixture wrapper"), &mysql.MySQLError{Number: 1146, Message: "fixture missing view"}), true}, {"permission", &mysql.MySQLError{Number: 1142, Message: "fixture SHOW VIEW denied"}, false}, {"syntax", &mysql.MySQLError{Number: 1064, Message: "fixture syntax failure"}, false}, {"plain-lookalike", errors.New("Error 1146: fixture lookalike"), false}}
	for _, item := range cases {
		t.Run(item.name, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			nativeAlbumCaptureTestBinding(m)
			nativeAlbumCaptureTestNameMode(m, 0)
			nativeAlbumCaptureTestTables(m, "", nil)
			nativeAlbumCaptureTestView(m, "wap_album_view", "fixture album view", "utf8mb4", "utf8mb4_bin", nil)
			nativeAlbumCaptureTestView(m, "ClassSystypeView", "", "", "", item.cause)
			if item.lower {
				nativeAlbumCaptureTestView(m, "classsystypeview", "fixture lowercase class view", "utf8mb4", "utf8mb4_bin", nil)
			}
			r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
			attempts := 1
			name := "ClassSystypeView"
			if item.lower {
				attempts = 2
				name = "classsystypeview"
			}
			if e != nil || c.CoreError != nil || len(c.ClassViewAttempts) != attempts || r.ClassViewName != name || !errors.Is(c.ClassViewAttempts[0].Cause, item.cause) {
				t.Fatalf("repository=%+v capture=%+v error=%v", r, c, e)
			}
			if item.lower {
				if c.ViewError != nil || r.ClassView == "" {
					t.Fatal(c.ViewError)
				}
			} else if !errors.Is(c.ViewError, item.cause) || r.ClassView != "" {
				t.Fatal("class failure was fabricated as a definition")
			}
		})
	}
}

func TestNativeMemberAlbumViewPermissionFailureDoesNotHideOrAbortUnrelatedAssembly(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual SHOW VIEW privilege denial"}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 0)
	nativeAlbumCaptureTestTables(m, "", nil)
	nativeAlbumCaptureTestView(m, "wap_album_view", "", "", "", denied)
	nativeAlbumCaptureTestView(m, "ClassSystypeView", "fixture class view", "utf8mb4", "utf8mb4_bin", nil)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if e != nil || c.CoreError != nil || !errors.Is(c.ViewError, denied) || !errors.Is(c.AlbumView.Cause, denied) || r.AlbumView != "" || r.ValidateNativeAlbumConfiguration() != nil {
		t.Fatalf("capture=%+v error=%v", c, e)
	}
	// Reached album view rechecks the real current lease. It does not return
	// a generic missing-input error before observing the actual SQL denial.
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestView(m, "wap_album_view", "", "", "", denied)
	metadataDenied := errors.New("fixture actual metadata TABLE_TYPE query denied")
	m.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs("wap_album_view").WillReturnError(metadataDenied)
	_, _, _, e = r.open(context.Background(), false, "wap_album_view")
	if !errors.Is(e, denied) || !errors.Is(e, metadataDenied) {
		t.Fatal(e)
	}
}

func TestNativeMemberAlbumCoreCaptureFailureIsExactAndDoesNotSkipOtherEvidence(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	cause := &mysql.MySQLError{Number: 1142, Message: "fixture table denied"}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 0)
	nativeAlbumCaptureTestTables(m, "wap_album", cause)
	nativeAlbumCaptureTestView(m, "wap_album_view", "fixture album view", "utf8mb4", "utf8mb4_bin", nil)
	nativeAlbumCaptureTestView(m, "ClassSystypeView", "fixture class view", "utf8mb4", "utf8mb4_bin", nil)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if !errors.Is(e, cause) || !errors.Is(c.CoreError, cause) || len(c.Tables) != 11 || len(r.Schema) != 10 || r.Schema["wap_album"] != "" || len(c.ClassViewAttempts) != 1 {
		t.Fatalf("capture=%+v error=%v", c, e)
	}
}

func TestNativeMemberAlbumViewAdmissionRequiresExactCapturedDefinitionAndCharset(t *testing.T) {
	for _, change := range []string{"definition", "charset", "collation"} {
		t.Run(change, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			r := NativeMemberAlbumRepository{Pool: pool, AlbumView: "fixture view", AlbumViewCharacterSetClient: "utf8mb3", AlbumViewCollationConnection: "utf8mb3_bin"}
			ddl, charset, collation := r.AlbumView, r.AlbumViewCharacterSetClient, r.AlbumViewCollationConnection
			switch change {
			case "definition":
				ddl += " changed"
			case "charset":
				charset = "utf8mb4"
			case "collation":
				collation = "utf8mb3_general_ci"
			}
			nativeAlbumCaptureTestBinding(m)
			nativeAlbumCaptureTestView(m, "wap_album_view", ddl, charset, collation, nil)
			_, _, _, e := r.open(context.Background(), false, "wap_album_view")
			if !errors.Is(e, auth.ErrNativeMemberAlbum) {
				t.Fatal(e)
			}
		})
	}
}

func TestNativeMemberAlbumTitleSearchUsesExistingSQL80MatcherBeforeCount(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	name := "wap_album"
	ddl := "CREATE TABLE `wap_album` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"
	r := NativeMemberAlbumRepository{Pool: pool, Schema: map[string]string{name: ddl}}
	nativeAlbumCaptureTestBinding(m)
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `album_test`.`wap_album`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
	query := "SELECT `book_title` FROM `album_test`.`wap_album` WHERE `userid`=CAST(? AS DECIMAL(38,0))"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"book_title"}).AddRow("AbC").AddRow("def").AddRow(nil))
	count, e := r.CountAlbumPhotos(context.Background(), auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001, ClassID: 9}, legacy.TextFromString("userid=1000 and book_title like '%abc%'"), false)
	if e != nil || count != 1 {
		t.Fatalf("count=%d error=%v", count, e)
	}
}
