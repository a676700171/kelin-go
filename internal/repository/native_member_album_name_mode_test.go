package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
)

func nativeAlbumCaptureTestNameMode(m sqlmock.Sqlmock, mode int64) {
	m.ExpectQuery(regexp.QuoteMeta(nativeAlbumNameModeSQL)).WillReturnRows(sqlmock.NewRows([]string{"@@lower_case_table_names"}).AddRow(mode))
}
func nativeAlbumNameModeTestTables(m sqlmock.Sqlmock, mode int64, mixedSubject bool) {
	for _, logical := range nativeAlbumTables {
		physical := logical
		if mode == 1 {
			physical = strings.ToLower(logical)
		}
		actual := physical
		if mixedSubject && logical == "wap_albumSubject" {
			actual = "wap_albumsubject"
		}
		m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `album_test`.`" + physical + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(actual, "CREATE TABLE `"+actual+"` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"))
	}
}

func TestNativeMemberAlbumPhysicalNamesRequireCapturedModeOne(t *testing.T) {
	for _, item := range []struct {
		mode              int64
		captured          bool
		logical, physical string
		reject            bool
	}{
		{0, false, "wap_albumSubject", "wap_albumSubject", false},
		{0, true, "ClassSystypeView", "ClassSystypeView", false},
		{0, true, "classsystypeview", "classsystypeview", false},
		{1, true, "wap_albumSubject", "wap_albumsubject", false},
		{1, true, "ClassSystypeView", "classsystypeview", false},
		{1, true, "wap_album_view", "wap_album_view", false},
		{1, false, "wap_albumSubject", "", true},
		{2, true, "wap_albumSubject", "", true},
		{0, true, "wap_albumsubject", "", true},
		{1, true, "WAP_ALBUMSUBJECT", "", true},
	} {
		r := NativeMemberAlbumRepository{LowerCaseTableNames: item.mode, NameModeCaptured: item.captured}
		actual, e := r.physicalName(item.logical)
		if item.reject {
			if e == nil {
				t.Fatal("uncaptured mode or new alias admitted", item)
			}
		} else if e != nil || actual != item.physical {
			t.Fatalf("case=%+v physical=%q error=%v", item, actual, e)
		}
	}
}

func TestNativeMemberAlbumCaptureModeOneKeepsLogicalKeysAndActualPhysicalDDL(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 1)
	nativeAlbumNameModeTestTables(m, 1, false)
	nativeAlbumCaptureTestView(m, "wap_album_view", "fixture album view", "utf8mb4", "utf8mb4_bin", nil)
	nativeAlbumCaptureTestView(m, "classsystypeview", "fixture actual lower class view", "utf8mb4", "utf8mb4_bin", nil)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if e != nil || !r.NameModeCaptured || !c.NameModeCaptured || r.LowerCaseTableNames != 1 || c.LowerCaseTableNames != 1 || c.NameModeStatement != nativeAlbumNameModeSQL || len(c.Tables) != 11 || len(r.Schema) != 11 || r.ClassViewName != "classsystypeview" || len(c.ClassViewAttempts) != 1 {
		t.Fatalf("repository=%+v capture=%+v error=%v", r, c, e)
	}
	if r.Schema["wap_albumsubject"] != "" || !strings.HasPrefix(r.Schema["wap_albumSubject"], "CREATE TABLE `wap_albumsubject` (") {
		t.Fatal("logical schema key changed or physical DDL rejected")
	}
	for _, row := range c.Tables {
		if row.RequestedName == "wap_albumSubject" && (row.PhysicalName != "wap_albumsubject" || row.ActualName != row.PhysicalName || row.Statement != "SHOW CREATE TABLE `album_test`.`wap_albumsubject`") {
			t.Fatal(row)
		}
	}
	if e := r.ValidateNativeAlbumConfiguration(); e != nil {
		t.Fatal(e)
	}
}

func TestNativeMemberAlbumCaptureModeZeroStillRejectsDifferentPhysicalCase(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 0)
	nativeAlbumNameModeTestTables(m, 0, true)
	nativeAlbumCaptureTestView(m, "wap_album_view", "fixture album view", "utf8mb4", "utf8mb4_bin", nil)
	nativeAlbumCaptureTestView(m, "ClassSystypeView", "fixture exact class view", "utf8mb4", "utf8mb4_bin", nil)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if !errors.Is(e, auth.ErrNativeMemberAlbum) || c.CoreError == nil || len(c.Tables) != 11 || r.Schema["wap_albumSubject"] != "" {
		t.Fatalf("mode0 stopped requiring exact metadata: %+v %v", c, e)
	}
}

func TestNativeMemberAlbumNameModeReadFailureAndUnsupportedModeCannotGuess(t *testing.T) {
	for _, mode := range []int64{-1, 2} {
		pool, m := nativeAlbumCaptureTestPool(t)
		nativeAlbumCaptureTestBinding(m)
		nativeAlbumCaptureTestNameMode(m, mode)
		r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
		if !errors.Is(e, auth.ErrNativeMemberAlbum) || r.NameModeCaptured || c.NameModeCaptured || len(c.Tables) != 0 {
			t.Fatal("unsupported mode guessed names", c, e)
		}
	}
	pool, m := nativeAlbumCaptureTestPool(t)
	nativeAlbumCaptureTestBinding(m)
	cause := errors.New("fixture name-mode query denied")
	m.ExpectQuery(regexp.QuoteMeta(nativeAlbumNameModeSQL)).WillReturnError(cause)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if !errors.Is(e, cause) || !errors.Is(c.CoreError, cause) || r.NameModeCaptured || len(c.Tables) != 0 {
		t.Fatal("mode failure hidden", c, e)
	}
}

func TestNativeMemberAlbumModeOne1146DoesNotStartNewSpellingFallback(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumCaptureTestNameMode(m, 1)
	nativeAlbumNameModeTestTables(m, 1, false)
	nativeAlbumCaptureTestView(m, "wap_album_view", "fixture album view", "utf8mb4", "utf8mb4_bin", nil)
	missing := &mysql.MySQLError{Number: 1146, Message: "fixture lower physical class view missing"}
	nativeAlbumCaptureTestView(m, "classsystypeview", "", "", "", missing)
	r, c, e := CaptureNativeMemberAlbumRepository(context.Background(), pool)
	if e != nil || r.ClassViewName != "classsystypeview" || len(c.ClassViewAttempts) != 1 || !errors.Is(c.ViewError, missing) {
		t.Fatal("physical mode1 missing error widened spelling attempts", c, e)
	}
}

func TestNativeMemberAlbumModeOneOpenRechecksPhysicalNameExactly(t *testing.T) {
	for _, actual := range []string{"wap_albumsubject", "wap_albumSubject"} {
		pool, m := nativeAlbumCaptureTestPool(t)
		ddl := "CREATE TABLE `wap_albumsubject` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"
		r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, Schema: map[string]string{"wap_albumSubject": ddl}}
		nativeAlbumCaptureTestBinding(m)
		m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `album_test`.`wap_albumsubject`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(actual, ddl))
		conn, _, close, e := r.open(context.Background(), false, "wap_albumSubject")
		if actual == "wap_albumsubject" {
			if e != nil || conn == nil {
				t.Fatal(e)
			}
			if e := close(); e != nil {
				t.Fatal(e)
			}
		} else if !errors.Is(e, auth.ErrNativeMemberAlbum) {
			t.Fatal("mode1 used EqualFold instead of exact physical comparison", e)
		}
	}
}

func TestNativeMemberAlbumModeOneCommandEffectsUseCapturedPhysicalName(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	pool.CommandDB = pool.ReadDB
	ddl := "CREATE TABLE `wap_albumsubject` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, Schema: map[string]string{"wap_albumSubject": ddl}}
	// The mock stays command-unqualified: reject its read-pool alias before SQL.
	if database.LegacyCommandUsesMatchedRows(pool.CommandDB) {
		t.Fatal("ordinary capture mock fabricated command qualification")
	}
	rejected, _, rejectedClose, rejectedError := r.open(context.Background(), true, "wap_albumSubject")
	if rejected != nil || rejectedError != ErrNativeAdminDirectPool {
		t.Fatal("read-pool alias reached command admission", rejectedError)
	}
	if e := rejectedClose(); e != nil {
		t.Fatal(e)
	}

	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestDDL(m, "wap_albumsubject", ddl)
	query := "SELECT (SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE EVENT_OBJECT_SCHEMA=? AND EVENT_OBJECT_TABLE=?) + (SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=? AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=? AND REFERENCED_TABLE_NAME=?))"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs("album_test", "wap_albumsubject", "album_test", "wap_albumsubject", "album_test", "wap_albumsubject").WillReturnRows(sqlmock.NewRows([]string{"effects"}).AddRow(0))
	// This leases the actual binding/SHOW-qualified mock for metadata only.
	conn, ctx, close, e := r.open(context.Background(), false, "wap_albumSubject")
	if e != nil || conn == nil {
		t.Fatal(e)
	}
	if e := r.guardCommandEffects(ctx, conn, "wap_albumSubject"); e != nil {
		t.Fatal(errors.Join(e, close()))
	}
	if e := close(); e != nil {
		t.Fatal(e)
	}
}

func nativeAlbumNameModeTestClassMetadata(t *testing.T, m sqlmock.Sqlmock) {
	t.Helper()
	table := "classsystypeview"
	witness, e := nativeUserInfoSchema(table)
	if e != nil {
		t.Fatal("actual parent lower-class witness is required", e)
	}
	if _, e := nativeAlbumCapturedViewProjection(table); e != nil {
		t.Fatal(e)
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow("VIEW"))
	rows := sqlmock.NewRows(witness.Columns)
	for _, row := range witness.Rows {
		cells := make([]driver.Value, len(row))
		for i, cell := range row {
			if cell.Valid {
				cells[i] = cell.Text
			}
		}
		rows.AddRow(cells...)
	}
	query := "SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(table).WillReturnRows(rows)
}

func TestNativeMemberAlbumModeOne1142ClassUsesActualLowerWitness(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture lower class SHOW denied"}
	var observed []NativeMemberAlbumViewReadAdmission
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview", ObserveViewReadAdmission: func(v NativeMemberAlbumViewReadAdmission) { observed = append(observed, v) }}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestShowDenied(m, "classsystypeview", denied)
	nativeAlbumNameModeTestClassMetadata(t, m)
	conn, _, close, e := r.open(context.Background(), false, "ClassSystypeView")
	if e != nil || conn == nil {
		t.Fatal(e)
	}
	if e := close(); e != nil {
		t.Fatal(e)
	}
	if len(observed) != 1 || observed[0].View != "classsystypeview" || observed[0].ShowCreateError != denied || observed[0].MetadataError != nil || r.ClassView != "" {
		t.Fatal("physical witness or actual denial was fabricated", observed)
	}
}

func TestNativeMemberAlbumModeOneClassOptionsKeepOriginalSelectAndArguments(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	ddl := "CREATE TABLE `class` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview", Schema: map[string]string{"class": ddl}}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestDDL(m, "class", ddl)
	nativeAlbumViewTestShowDenied(m, "classsystypeview", &mysql.MySQLError{Number: 1142, Message: "fixture actual SHOW denied"})
	nativeAlbumNameModeTestClassMetadata(t, m)
	query := "SELECT `classid`,`classname`,`typeid`,`typename`,`typepath`,`rank`,`total` FROM `album_test`.`classsystypeview` WHERE `userid`=? AND `typepath`=? ORDER BY `rank` ASC"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(1000, "album/index.aspx").WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "typeid", "typename", "typepath", "rank", "total"}))
	rows, e := r.ReadAlbumClassOptions(context.Background(), auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001, ClassID: 0})
	if e != nil || len(rows) != 0 {
		t.Fatal("original class SELECT/scope changed", rows, e)
	}
}
