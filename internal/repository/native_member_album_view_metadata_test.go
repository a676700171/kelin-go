package repository

// NOTRUN source-only test overlay. Callback metadata is not live SQL evidence.

import (
	"context"
	"database/sql/driver"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeAlbumViewTestMetadata(t *testing.T, m sqlmock.Sqlmock, typ string, changedCell int) {
	t.Helper()
	table := "wap_album_view"
	witness, e := nativeUserInfoSchema(table)
	if e != nil {
		t.Fatal(e)
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow(typ))
	if typ != "VIEW" {
		return
	}
	rows := sqlmock.NewRows(witness.Columns)
	for i, source := range witness.Rows {
		values := make([]driver.Value, len(source))
		for j, cell := range source {
			if cell.Valid {
				values[j] = cell.Text
			}
			if i == 0 && j == changedCell {
				values[j] = "fixture metadata drift"
			}
		}
		rows.AddRow(values...)
	}
	query := "SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(table).WillReturnRows(rows)
}
func nativeAlbumViewTestShowDenied(m sqlmock.Sqlmock, table string, cause error) {
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE VIEW `album_test`.`" + table + "`")).WillReturnError(cause)
}
func nativeAlbumViewTestDDL(m sqlmock.Sqlmock, name, ddl string) {
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `album_test`.`" + name + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(name, ddl))
}

func TestNativeMemberAlbum1142ReadUsesExistingFullMetadataGuardian(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual SHOW VIEW privilege denial"}
	var observed []NativeMemberAlbumViewReadAdmission
	r := NativeMemberAlbumRepository{Pool: pool, ObserveViewReadAdmission: func(v NativeMemberAlbumViewReadAdmission) { observed = append(observed, v) }}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestShowDenied(m, "wap_album_view", denied)
	nativeAlbumViewTestMetadata(t, m, "VIEW", -1)
	conn, _, close, e := r.open(context.Background(), false, "wap_album_view")
	if e != nil || conn == nil {
		t.Fatal(e)
	}
	if e := close(); e != nil {
		t.Fatal(e)
	}
	if r.AlbumView != "" || len(observed) != 1 || observed[0].ShowCreateError != denied || observed[0].MetadataError != nil || observed[0].WitnessSource != "native-member-userinfo-schema-capture" {
		t.Fatalf("SHOW was fabricated or lost: %+v", observed)
	}
}

func TestNativeMemberAlbumMetadataReadFallbackRejectsTypeAndAllNineCellDrifts(t *testing.T) {
	for _, item := range []struct {
		name, typ string
		cell      int
	}{{"not-view", "BASE TABLE", -1}, {"ordinal", "VIEW", 0}, {"name", "VIEW", 1}, {"type", "VIEW", 2}, {"nullable", "VIEW", 3}, {"default", "VIEW", 4}, {"extra", "VIEW", 5}, {"charset", "VIEW", 6}, {"collation", "VIEW", 7}, {"generation", "VIEW", 8}} {
		t.Run(item.name, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			denied := &mysql.MySQLError{Number: 1142, Message: "fixture SHOW denied"}
			r := NativeMemberAlbumRepository{Pool: pool}
			nativeAlbumCaptureTestBinding(m)
			nativeAlbumViewTestShowDenied(m, "wap_album_view", denied)
			nativeAlbumViewTestMetadata(t, m, item.typ, item.cell)
			_, _, _, e := r.open(context.Background(), false, "wap_album_view")
			if !errors.Is(e, denied) || !errors.Is(e, ErrNativeMemberUserInfo) {
				t.Fatal("metadata drift hid original denial or was admitted", e)
			}
		})
	}
}

func TestNativeMemberAlbumOnlyTyped1142EntersReadMetadataPath(t *testing.T) {
	for _, cause := range []error{&mysql.MySQLError{Number: 1064, Message: "fixture syntax"}, &mysql.MySQLError{Number: 1146, Message: "fixture missing album view"}, errors.New("fixture network failure"), errors.New("Error 1142: fixture lookalike")} {
		pool, m := nativeAlbumCaptureTestPool(t)
		observed := false
		r := NativeMemberAlbumRepository{Pool: pool, ObserveViewReadAdmission: func(NativeMemberAlbumViewReadAdmission) { observed = true }}
		nativeAlbumCaptureTestBinding(m)
		nativeAlbumViewTestShowDenied(m, "wap_album_view", cause)
		_, _, _, e := r.open(context.Background(), false, "wap_album_view")
		if !errors.Is(e, cause) || observed {
			t.Fatal("nonprivilege error entered metadata fallback", e)
		}
	}
}

func TestNativeMemberAlbumMetadataFallbackCannotAuthorizeCommand(t *testing.T) {
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture SHOW denied"}
	wrapped := errors.Join(errors.New("fixture wrapper"), denied)
	if nativeAlbumViewReadFallbackAllowed(true, denied) || nativeAlbumViewReadFallbackAllowed(true, wrapped) || !nativeAlbumViewReadFallbackAllowed(false, wrapped) {
		t.Fatal("read-only typed1142 boundary changed")
	}
}

// This serial-only fixture changes a copied schema map, not the sealed JSON,
// sync.Once or production policy. Cleanup restores the exact original map,
// including after Fatal/FailNow. Do not use Parallel in this helper or test.
func nativeAlbumViewTestWithoutCapturedClass(t *testing.T) {
	t.Helper()
	if _, e := nativeUserInfoSchema("classsystypeview"); e != nil {
		t.Fatal("actual parent lower-class21 witness is required before removing it", e)
	}
	before := nativeUserInfoSchemaTables
	without := maps.Clone(before)
	delete(without, "ClassSystypeView")
	delete(without, "classsystypeview")
	t.Cleanup(func() { nativeUserInfoSchemaTables = before })
	nativeUserInfoSchemaTables = without
}

func TestNativeMemberAlbumClassViewWithoutCapturedWitnessKeepsRealDenial(t *testing.T) {
	nativeAlbumViewTestWithoutCapturedClass(t)
	for _, name := range []string{"ClassSystypeView", "classsystypeview"} {
		if _, e := nativeUserInfoSchema(name); e == nil {
			t.Fatal("controlled missing-class fixture still admits a class witness", name)
		}
	}
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture class SHOW denied"}
	var observed []NativeMemberAlbumViewReadAdmission
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview", ObserveViewReadAdmission: func(v NativeMemberAlbumViewReadAdmission) { observed = append(observed, v) }}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestShowDenied(m, "classsystypeview", denied)
	_, _, _, e := r.open(context.Background(), false, "ClassSystypeView")
	if !errors.Is(e, denied) || !errors.Is(e, ErrNativeMemberAlbumViewWitnessRequired) || !errors.Is(e, ErrNativeMemberUserInfo) {
		t.Fatal("uncaptured class witness guessed or denial lost", e)
	}
	if len(observed) != 1 || observed[0].View != "classsystypeview" || observed[0].ShowCreateError != denied || !errors.Is(observed[0].MetadataError, ErrNativeMemberAlbumViewWitnessRequired) {
		t.Fatal("missing witness was hidden or spelling was guessed", observed)
	}
}

func nativeAlbumViewTestCapturedClassMetadata(t *testing.T, m sqlmock.Sqlmock, typ string, changedCell int) {
	t.Helper()
	table := "classsystypeview"
	witness, e := nativeUserInfoSchema(table)
	if e != nil {
		t.Fatal("actual lower-class21 metadata is required", e)
	}
	if witness.Type != "VIEW" || len(witness.Columns) != 9 || len(witness.Rows) != 32 || witness.DDL != "" {
		t.Fatal("captured32-column class witness became an invented definition")
	}
	m.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow(typ))
	if typ != "VIEW" {
		return
	}
	rows := sqlmock.NewRows(witness.Columns)
	for i, source := range witness.Rows {
		values := make([]driver.Value, len(source))
		for j, cell := range source {
			if cell.Valid {
				values[j] = cell.Text
			}
			if i == 0 && j == changedCell {
				values[j] = "fixture captured-class metadata drift"
			}
		}
		rows.AddRow(values...)
	}
	query := "SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(table).WillReturnRows(rows)
}

func TestNativeMemberAlbumCapturedLowerClass32ColumnsUsesActualMetadataAfter1142(t *testing.T) {
	projection, e := nativeAlbumCapturedViewProjection("classsystypeview")
	if e != nil || len(projection) != 32 {
		t.Fatal("actual captured lower class32 projection is missing", projection, e)
	}
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual lower class SHOW denied"}
	var observed []NativeMemberAlbumViewReadAdmission
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview", ObserveViewReadAdmission: func(v NativeMemberAlbumViewReadAdmission) { observed = append(observed, v) }}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestShowDenied(m, "classsystypeview", denied)
	nativeAlbumViewTestCapturedClassMetadata(t, m, "VIEW", -1)
	conn, _, close, e := r.open(context.Background(), false, "ClassSystypeView")
	if e != nil || conn == nil {
		t.Fatal(e)
	}
	if e := close(); e != nil {
		t.Fatal(e)
	}
	if r.ClassView != "" || len(observed) != 1 || observed[0].View != "classsystypeview" || observed[0].ShowCreateError != denied || observed[0].MetadataError != nil || observed[0].WitnessSource != "native-member-userinfo-schema-capture" {
		t.Fatal("actual32 metadata or original SHOW error was fabricated", observed)
	}
}

func TestNativeMemberAlbumCapturedLowerClassRejectsTypeAndAllNineMetadataDrifts(t *testing.T) {
	for _, item := range []struct {
		name, typ string
		cell      int
	}{{"not-view", "BASE TABLE", -1}, {"ordinal", "VIEW", 0}, {"name", "VIEW", 1}, {"type", "VIEW", 2}, {"nullable", "VIEW", 3}, {"default", "VIEW", 4}, {"extra", "VIEW", 5}, {"charset", "VIEW", 6}, {"collation", "VIEW", 7}, {"generation", "VIEW", 8}} {
		t.Run(item.name, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual class SHOW denied"}
			r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview"}
			nativeAlbumCaptureTestBinding(m)
			nativeAlbumViewTestShowDenied(m, "classsystypeview", denied)
			nativeAlbumViewTestCapturedClassMetadata(t, m, item.typ, item.cell)
			_, _, _, e := r.open(context.Background(), false, "ClassSystypeView")
			if !errors.Is(e, denied) || !errors.Is(e, ErrNativeMemberUserInfo) {
				t.Fatal("captured class type/cell drift was admitted or original denial lost", e)
			}
		})
	}
}

func TestNativeMemberAlbumCapturedClassMetadataFailureKeepsBothActualCauses(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual class SHOW denied"}
	cause := errors.New("fixture actual class metadata SELECT failed")
	var observed []NativeMemberAlbumViewReadAdmission
	r := NativeMemberAlbumRepository{Pool: pool, LowerCaseTableNames: 1, NameModeCaptured: true, ClassViewName: "classsystypeview", ObserveViewReadAdmission: func(v NativeMemberAlbumViewReadAdmission) { observed = append(observed, v) }}
	if _, e := nativeAlbumCapturedViewProjection("classsystypeview"); e != nil {
		t.Fatal(e)
	}
	nativeAlbumCaptureTestBinding(m)
	nativeAlbumViewTestShowDenied(m, "classsystypeview", denied)
	m.ExpectQuery(regexp.QuoteMeta("SELECT TABLE_TYPE FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=?")).WithArgs("classsystypeview").WillReturnRows(sqlmock.NewRows([]string{"TABLE_TYPE"}).AddRow("VIEW"))
	query := "SELECT ORDINAL_POSITION,COLUMN_NAME,COLUMN_TYPE,IS_NULLABLE,COLUMN_DEFAULT,EXTRA,CHARACTER_SET_NAME,COLLATION_NAME,GENERATION_EXPRESSION FROM information_schema.COLUMNS WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME=? ORDER BY ORDINAL_POSITION"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs("classsystypeview").WillReturnError(cause)
	conn, _, _, e := r.open(context.Background(), false, "ClassSystypeView")
	if conn != nil || !errors.Is(e, denied) || !errors.Is(e, cause) || len(observed) != 1 || observed[0].ShowCreateError != denied || !errors.Is(observed[0].MetadataError, cause) {
		t.Fatal("actual metadata error became empty success or SHOW cause was lost", e, observed)
	}
}

func nativeAlbumViewTestPhoto(t *testing.T) ([]string, []driver.Value) {
	t.Helper()
	names, e := nativeAlbumCapturedViewProjection("wap_album_view")
	if e != nil {
		t.Fatal(e)
	}
	values := make([]driver.Value, len(names))
	fields := map[string]string{"id": "7", "userid": "1000", "makerid": "1001", "book_classid": "9", "classname": "original class", "book_title": "original photo", "book_author": "member", "book_img": "upload/1000/a.png", "book_file": "upload/1000/a.png", "book_date": "2026-11-17 11:00:00"}
	for i, name := range names {
		value, ok := fields[strings.ToLower(name)]
		if !ok {
			value = "0"
		}
		values[i] = value
	}
	return names, values
}

func TestNativeMemberAlbumActualPersonalAndPublicViewSelectAfter1142(t *testing.T) {
	for _, public := range []bool{false, true} {
		name := "personal"
		if public {
			name = "public"
		}
		t.Run(name, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			denied := &mysql.MySQLError{Number: 1142, Message: "fixture SHOW denied"}
			ddl := "CREATE TABLE `wap_album` (\n  `id` bigint NOT NULL\n) ENGINE=InnoDB"
			classDDL := "CREATE TABLE `class` (\n  `classid` bigint NOT NULL\n) ENGINE=InnoDB"
			r := NativeMemberAlbumRepository{Pool: pool, Schema: map[string]string{"wap_album": ddl, "class": classDDL}, ClassViewName: "ClassSystypeView"}
			nativeAlbumCaptureTestBinding(m)
			nativeAlbumViewTestDDL(m, "wap_album", ddl)
			nativeAlbumViewTestShowDenied(m, "wap_album_view", denied)
			nativeAlbumViewTestMetadata(t, m, "VIEW", -1)
			if public {
				nativeAlbumViewTestDDL(m, "class", classDDL)
			}
			q := auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 10, PageIndex: 1, TotalCount: 1, OrderType: 1, Fields: legacy.TextFromString("*"), OrderField: legacy.TextFromString("id"), Where: legacy.TextFromString("userid=1000 and makerid=1001")}
			var query string
			var args []any
			var e error
			if public {
				q.Where = legacy.TextFromString("userid=1000 and ishidden=0 and ischeck=0 and book_classid=9")
				plan, err := planPublicAlbumList(q)
				e = err
				query, args = plan.query, plan.args
			} else {
				plan, err := planAlbumList(q)
				e = err
				query, args = plan.query, plan.args
			}
			if e != nil {
				t.Fatal(e)
			}
			query, e = r.qualifyAlbumQuery(query)
			if e != nil {
				t.Fatal(e)
			}
			values := make([]driver.Value, len(args))
			for i, value := range args {
				values[i] = value
			}
			columns, photo := nativeAlbumViewTestPhoto(t)
			m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(values...).WillReturnRows(sqlmock.NewRows(columns).AddRow(photo...))
			got, e := r.ListAlbumPhotos(context.Background(), auth.NativeAlbumScope{SiteID: 1000, ActorID: 1001, ClassID: 9}, q, public)
			if e != nil || len(got) != 1 || got[0].ID != 7 || got[0].UserID != 1000 || got[0].Title.String() != "original photo" {
				t.Fatalf("got=%+v error=%v", got, e)
			}
			if !strings.Contains(query, "`album_test`.`wap_album_view`") || strings.Contains(query, "JOIN") {
				t.Fatal("actual original view SELECT was replaced", query)
			}
		})
	}
}

func TestNativeMemberAlbumActualViewProjectionDriftEvenWithZeroRowsFails(t *testing.T) {
	for _, change := range []string{"missing", "extra", "order", "case"} {
		t.Run(change, func(t *testing.T) {
			pool, m := nativeAlbumCaptureTestPool(t)
			conn, e := pool.ReadDB.Conn(context.Background())
			if e != nil {
				t.Fatal(e)
			}
			defer conn.Close()
			expected, e := nativeAlbumCapturedViewProjection("wap_album_view")
			if e != nil {
				t.Fatal(e)
			}
			columns := slices.Clone(expected)
			switch change {
			case "missing":
				columns = columns[:len(columns)-1]
			case "extra":
				columns = append(columns, "fixture_extra")
			case "order":
				columns[0], columns[1] = columns[1], columns[0]
			case "case":
				columns[0] = strings.ToUpper(columns[0])
			}
			query := "SELECT * FROM `album_test`.`wap_album_view` WHERE `userid`=? LIMIT 0"
			m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(1000).WillReturnRows(sqlmock.NewRows(columns))
			_, e = readNativeAlbumViewRows(context.Background(), conn, query, 1000)
			if !errors.Is(e, auth.ErrNativeMemberAlbum) {
				t.Fatal("empty result bypassed projection guard", e)
			}
		})
	}
}

func TestNativeMemberAlbumActualViewSelectDenialKeepsItsCause(t *testing.T) {
	pool, m := nativeAlbumCaptureTestPool(t)
	conn, e := pool.ReadDB.Conn(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	defer conn.Close()
	denied := &mysql.MySQLError{Number: 1142, Message: "fixture actual SELECT denied"}
	query := "SELECT * FROM `album_test`.`wap_album_view` WHERE `userid`=?"
	m.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(1000).WillReturnError(denied)
	_, e = readNativeAlbumViewRows(context.Background(), conn, query, 1000)
	if !errors.Is(e, denied) {
		t.Fatal(e)
	}
}
