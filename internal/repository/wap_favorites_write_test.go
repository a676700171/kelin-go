package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const favoritesWriteTestSessionSQL = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset"

const favoritesWriteTestDetailDDL = "CREATE TABLE `favdetail` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL DEFAULT '0',\n" +
	"  `userid` bigint NOT NULL DEFAULT '0',\n" +
	"  `favtypeid` int DEFAULT '0',\n" +
	"  `title` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `url` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `adddate` datetime DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_userid` (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const favoritesWriteTestSubjectDDL = "CREATE TABLE `favsubject` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint DEFAULT '0',\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `subjectname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `subjectlognum` int DEFAULT '0',\n" +
	"  `ordernum` int DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`),\n" +
	"  KEY `PK_userid` (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const favoritesWriteTestDetailInsert = "INSERT INTO `favdetail` (`siteid`,`userid`,`favtypeid`,`title`,`url`,`adddate`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?)"
const favoritesWriteTestSubjectInsert = "INSERT INTO `favsubject` (`siteid`,`userid`,`subjectname`,`subjectlognum`,`ordernum`,`HangBiaoShi`) VALUES (?,?,?,?,?,?)"
const favoritesWriteTestDetailUpdate = "UPDATE `favdetail` SET `siteid`=?,`userid`=?,`favtypeid`=?,`title`=?,`url`=?,`adddate`=?,`HangBiaoShi`=? WHERE `id`=?"
const favoritesWriteTestSubjectUpdate = "UPDATE `favsubject` SET `siteid`=?,`userid`=?,`subjectname`=?,`subjectlognum`=?,`ordernum`=?,`HangBiaoShi`=? WHERE `id`=?"

func favoritesWriteTestDate(t *testing.T, ns int) legacy.CLRDateTimeValue {
	t.Helper()
	// CLRBusinessDateTime normalizes to Shanghai; construct the intended wall time there.
	d, err := legacy.CLRBusinessDateTime(time.Date(2026, 11, 10, 12, 34, 29, ns, legacy.Shanghai()), 2)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func favoritesWriteTestDetail(t *testing.T) *auth.WAPFavoriteDetail {
	return &auth.WAPFavoriteDetail{ID: 887, SiteID: math.MinInt64 + 7, UserID: math.MaxInt64 - 9,
		FavoriteTypeID: 5, Title: legacy.TextFromString("<b>\u4e2d&\x00\U0001f600"),
		URL: legacy.TextFromString("https://example.test/a?x=1&y=%25"), AddDate: favoritesWriteTestDate(t, 998333300), HangBiaoShi: -7}
}

func favoritesWriteTestSubject() *auth.WAPFavoriteSubject {
	return &auth.WAPFavoriteSubject{ID: 991, SiteID: 610, UserID: 720,
		SubjectName: legacy.TextFromString("\u5206\u7c7b <&\x00"), SubjectLogNum: -9, OrderNum: 13, HangBiaoShi: 19}
}

func favoritesWriteTestDetailArgs() []driver.Value {
	return []driver.Value{int64(math.MinInt64 + 7), int64(math.MaxInt64 - 9), int64(5), "<b>\u4e2d&\x00\U0001f600", "https://example.test/a?x=1&y=%25", "2026-11-10 12:34:00", int64(-7)}
}

func favoritesWriteTestSubjectArgs() []driver.Value {
	return []driver.Value{int64(610), int64(720), "\u5206\u7c7b <&\x00", int64(-9), int64(13), int64(19)}
}

func favoritesWriteTestSessionRow() []driver.Value {
	return []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", int64(67108864), int64(1), int64(1)}
}

func favoritesWriteTestSession(mock sqlmock.Sqlmock, values []driver.Value) {
	if values == nil {
		values = favoritesWriteTestSessionRow()
	}
	mock.ExpectQuery(favoritesWriteTestSessionSQL).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow(values...))
}

func favoritesWriteTestMetadata(mock sqlmock.Sqlmock, subject bool, ddl, grant string, triggers int64) {
	table := "favdetail"
	if subject {
		table = "favsubject"
	}
	if ddl == "" {
		ddl = favoritesWriteTestDetailDDL
		if subject {
			ddl = favoritesWriteTestSubjectDDL
		}
	}
	if grant == "" {
		grant = "GRANT SELECT, INSERT, UPDATE, DELETE, TRIGGER ON `fixture`.* TO `actor`@`localhost`"
	}
	mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant)).RowsWillBeClosed()
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(triggers))
}

func favoritesWriteTestGuard(mock sqlmock.Sqlmock, subject bool) {
	favoritesWriteTestSession(mock, nil)
	favoritesWriteTestMetadata(mock, subject, "", "", 0)
}

func favoritesWriteTestBLLs(db *sql.DB, ctx context.Context) (*WAPFavoriteDetailBLL, *WAPFavoriteSubjectBLL) {
	c := &WAPBLLConnection{CommandDB: db}
	return &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{connection: c, ctx: ctx}},
		&WAPFavoriteSubjectBLL{dal: &wapFavoritesDAL{connection: c, ctx: ctx, subject: true}}
}

type favoritesWriteTestResult struct {
	idCalls, rowCalls int
	rows              int64
	rowError          error
}

func (r *favoritesWriteTestResult) LastInsertId() (int64, error) {
	r.idCalls++
	return 0, errors.New("must query identity on the saved connection")
}

func (r *favoritesWriteTestResult) RowsAffected() (int64, error) {
	r.rowCalls++
	return r.rows, r.rowError
}

func TestWAPFavoritesWriteSnapshotsAndPlans(t *testing.T) {
	detail, subject := favoritesWriteTestDetail(t), favoritesWriteTestSubject()
	for _, update := range []bool{false, true} {
		for _, isSubject := range []bool{false, true} {
			var values favoritesWriteValues
			var err error
			var want []any
			query := favoritesWriteTestDetailInsert
			id := int64(887)
			if isSubject {
				values, err = snapshotFavoriteSubjectWrite(subject, update)
				want = []any{int64(610), int64(720), legacy.TextFromString("\u5206\u7c7b <&\x00"), int64(-9), int64(13), int64(19)}
				query, id = favoritesWriteTestSubjectInsert, 991
			} else {
				values, err = snapshotFavoriteDetailWrite(detail, update)
				want = []any{int64(math.MinInt64 + 7), int64(math.MaxInt64 - 9), int64(5), legacy.TextFromString("<b>\u4e2d&\x00\U0001f600"), legacy.TextFromString("https://example.test/a?x=1&y=%25"), favoritesWriteTestDate(t, 998333300), int64(-7)}
			}
			if update {
				want = append([]any{id}, want...)
				query = favoritesWriteTestDetailUpdate
				if isSubject {
					query = favoritesWriteTestSubjectUpdate
				}
			}
			if err != nil || !reflect.DeepEqual([]any(values), want) {
				t.Fatal("original parameter snapshot order", values, want, err)
			}
			p, err := planFavoritesWrite(values, isSubject, update)
			args := favoritesWriteTestDetailArgs()
			if isSubject {
				args = favoritesWriteTestSubjectArgs()
			}
			if update {
				args = append(args, id)
			}
			wantArgs := make([]any, len(args))
			for i := range args {
				wantArgs[i] = args[i]
			}
			if err != nil || p.query != query || !reflect.DeepEqual(p.args, wantArgs) {
				t.Fatal("full SQL/args, id conversion then final placeholder", p, wantArgs, err)
			}
		}
	}
	values, err := snapshotFavoriteDetailWrite(detail, false)
	if err != nil {
		t.Fatal(err)
	}
	detail.Title, detail.FavoriteTypeID = legacy.TextFromString("replacement"), 999
	if !reflect.DeepEqual(values[3], legacy.TextFromString("<b>\u4e2d&\x00\U0001f600")) || values[2] != int64(5) {
		t.Fatal("later property replacement changed the snapshot", values)
	}
	detail.Title, detail.URL = nil, legacy.Text{}
	values, err = snapshotFavoriteDetailWrite(detail, false)
	if err != nil {
		t.Fatal(err)
	}
	p, err := planFavoritesWrite(values, false, false)
	if err != nil || p.args[3] != nil || p.args[4] != "" || detail.Title != nil || detail.URL == nil {
		t.Fatal("helper null-to-DBNull is not empty text or model mutation", p, err)
	}
}

func TestWAPFavoritesWriteParameterBoundaries(t *testing.T) {
	for _, isSubject := range []bool{false, true} {
		var base favoritesWriteValues
		var err error
		if isSubject {
			base, err = snapshotFavoriteSubjectWrite(favoritesWriteTestSubject(), false)
		} else {
			base, err = snapshotFavoriteDetailWrite(favoritesWriteTestDetail(t), false)
		}
		if err != nil {
			t.Fatal(err)
		}
		indexes, names := []int{2, 6}, []string{"@favtypeid", "@HangBiaoShi"}
		if isSubject {
			indexes, names = []int{3, 4, 5}, []string{"@subjectlognum", "@ordernum", "@HangBiaoShi"}
		}
		for i, index := range indexes {
			for _, value := range []int64{math.MinInt32 - 1, math.MaxInt32 + 1} {
				values := append(favoritesWriteValues(nil), base...)
				values[index] = value
				_, err := planFavoritesWrite(values, isSubject, false)
				var parameter *WAPFavoritesParameterError
				if !errors.As(err, &parameter) || parameter.Parameter != names[i] || !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal("typed Int parameter must fail at its original slot", names[i], err)
				}
			}
			for _, value := range []int64{math.MinInt32, math.MaxInt32} {
				values := append(favoritesWriteValues(nil), base...)
				values[index] = value
				if _, err := planFavoritesWrite(values, isSubject, false); err != nil {
					t.Fatal("Int parameter endpoint", names[i], err)
				}
			}
		}
		for _, values := range []favoritesWriteValues{nil, append(append(favoritesWriteValues(nil), base...), int64(1))} {
			if _, err := planFavoritesWrite(values, isSubject, false); !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal("wrong parameter count", err)
			}
		}
		values := append(favoritesWriteValues{int32(887)}, base...)
		values[len(values)-1] = int64(math.MaxInt32) + 1
		if _, err := planFavoritesWrite(values, isSubject, true); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal("id is converted before later Int overflow", err)
		}
	}
	base, _ := snapshotFavoriteDetailWrite(favoritesWriteTestDetail(t), false)
	base[2], base[6] = int64(math.MaxInt32)+1, int64(math.MinInt32)-1
	base[3] = legacy.Text{0xd800}
	_, err := planFavoritesWrite(base, false, false)
	var parameter *WAPFavoritesParameterError
	if !errors.As(err, &parameter) || parameter.Parameter != "@favtypeid" {
		t.Fatal("favtypeid must precede title and Hang", err)
	}
	for _, tc := range []struct {
		name    string
		subject bool
		index   int
		text    legacy.Text
		pending bool
	}{
		{"detail255units", false, 3, append(legacy.TextFromString(strings.Repeat("x", 253)), 0xd83d, 0xde00), false},
		{"detail256units", false, 3, append(legacy.TextFromString(strings.Repeat("x", 254)), 0xd83d, 0xde00), true},
		{"url255", false, 4, legacy.TextFromString(strings.Repeat("u", 255)), false},
		{"url256", false, 4, legacy.TextFromString(strings.Repeat("u", 256)), true},
		{"isolatedHigh", false, 3, legacy.Text{0xd800}, true},
		{"isolatedLow", false, 4, legacy.Text{0xdc00}, true},
		{"subject50units", true, 2, append(legacy.TextFromString(strings.Repeat("s", 48)), 0xd83d, 0xde00), false},
		{"subject51units", true, 2, append(legacy.TextFromString(strings.Repeat("s", 49)), 0xd83d, 0xde00), true},
		{"detailNull", false, 3, nil, false},
		{"subjectNull", true, 2, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			values, _ := snapshotFavoriteDetailWrite(favoritesWriteTestDetail(t), false)
			if tc.subject {
				values, _ = snapshotFavoriteSubjectWrite(favoritesWriteTestSubject(), false)
			}
			values[tc.index] = tc.text
			p, err := planFavoritesWrite(values, tc.subject, false)
			if tc.pending {
				if !errors.Is(err, ErrWAPFavoritesStoragePending) {
					t.Fatal(err)
				}
			} else if err != nil || tc.text == nil && p.args[tc.index] != nil || tc.text != nil && p.args[tc.index] != tc.text.String() {
				t.Fatal("UTF16 width/raw text/typed NULL", p, err)
			}
		})
	}
}

func TestWAPFavoritesWriteDateBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name string
		ns   int
		want string
	}{
		{"belowSQL300Half", 998333300, "2026-11-10 12:34:00"},
		{"aboveSQL300Half", 998333400, "2026-11-10 12:35:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, kind := range []int32{0, 1, 2} {
				m := favoritesWriteTestDetail(t)
				m.AddDate = favoritesWriteTestDate(t, tc.ns)
				m.AddDate.Kind = kind
				values, _ := snapshotFavoriteDetailWrite(m, false)
				p, err := planFavoritesWrite(values, false, false)
				if err != nil || p.args[5] != tc.want {
					t.Fatal("DATETIME300 then minute rounding, no Kind timezone shift", kind, p, err)
				}
			}
		})
	}
	for _, tc := range []struct {
		name      string
		date      legacy.CLRDateTimeValue
		parameter bool
	}{
		{"modelMinValue", legacy.CLRDateTimeValue{}, true},
		{"sqlClockOverflow", legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks - 1}, true},
		{"sql242MaxValue", legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks}, false},
		{"invalidKind", legacy.CLRDateTimeValue{Ticks: favoritesWriteTestDate(t, 0).Ticks, Kind: 3}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := favoritesWriteTestDetail(t)
			m.AddDate, m.HangBiaoShi = tc.date, math.MaxInt32+1
			values, _ := snapshotFavoriteDetailWrite(m, false)
			_, err := planFavoritesWrite(values, false, false)
			if tc.parameter {
				var p *WAPFavoritesParameterError
				if !errors.As(err, &p) || p.Parameter != "@adddate" {
					t.Fatal("provider date error precedes Hang overflow", err)
				}
			} else if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal("unverified SQL242/invalid CLR value remains pending", err)
			}
		})
	}
}

func TestWAPFavoritesWriteDDLAdmission(t *testing.T) {
	for _, subject := range []bool{false, true} {
		ddl := favoritesWriteTestDetailDDL
		if subject {
			ddl = favoritesWriteTestSubjectDDL
		}
		allocator := strings.Replace(ddl, ") ENGINE=InnoDB DEFAULT", ") ENGINE=InnoDB AUTO_INCREMENT=73 DEFAULT", 1)
		if !favoritesWriteDDLProven(ddl, subject) || !favoritesWriteDDLProven(allocator, subject) {
			t.Fatal("independently transcribed restored DDL/allocator", subject)
		}
		for _, bad := range []string{
			strings.Replace(ddl, "utf8mb4_bin", "utf8mb4_general_ci", 1),
			strings.Replace(ddl, "KEY `PK_userid` (`userid`)", "KEY `PK_userid` (`siteid`)", 1),
			strings.Replace(ddl, "bigint NOT NULL AUTO_INCREMENT", "bigint NOT NULL AUTO_INCREMENT=73", 1),
			strings.Replace(ddl, "DEFAULT NULL", "NOT NULL", 1),
			ddl + " ",
		} {
			if favoritesWriteDDLProven(bad, subject) {
				t.Fatal("only final allocator may differ", bad)
			}
		}
		if favoritesWriteDDLProven(ddl, !subject) {
			t.Fatal("wrong mapped table")
		}
	}
}

func TestWAPFavoritesWriteNilAndOpenPrecedence(t *testing.T) {
	var detail *WAPFavoriteDetailBLL
	var subject *WAPFavoriteSubjectBLL
	var user *WAPUserBLL
	for _, call := range []func() error{
		func() error { _, err := detail.Add(nil); return err }, func() error { return detail.Update(nil) },
		func() error { _, err := subject.Add(nil); return err }, func() error { return subject.Update(nil) },
		func() error { return user.UpdateSQLFavorites(context.Background(), nil) },
		func() error { _, err := (&WAPFavoriteDetailBLL{}).Add(nil); return err },
		func() error { return (&WAPFavoriteSubjectBLL{}).Update(nil) },
	} {
		if err := call(); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal(err)
		}
	}
	db, _ := favoritesMock(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	detail, subject = favoritesWriteTestBLLs(db, ctx)
	for _, call := range []func() error{
		func() error { _, err := detail.Add(nil); return err }, func() error { return detail.Update(nil) },
		func() error { _, err := subject.Add(nil); return err }, func() error { return subject.Update(nil) },
	} {
		if err := call(); !errors.Is(err, legacy.ErrCLRNullString) {
			t.Fatal("model snapshot must precede Open", err)
		}
	}
	m := favoritesWriteTestDetail(t)
	m.FavoriteTypeID = math.MaxInt32 + 1
	s := favoritesWriteTestSubject()
	s.OrderNum = math.MaxInt32 + 1
	user = &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: db}}}
	for _, call := range []func() error{
		func() error { _, err := detail.Add(m); return err }, func() error { return detail.Update(m) },
		func() error { _, err := subject.Add(s); return err }, func() error { return subject.Update(s) },
		func() error { return user.UpdateSQLFavorites(ctx, legacy.TextFromString("not SQL")) },
	} {
		if err := call(); !errors.Is(err, context.Canceled) {
			t.Fatal("Open must precede provider coercion/delete planning", err)
		}
	}
	missingDetail := &WAPFavoriteDetailBLL{dal: &wapFavoritesDAL{ctx: ctx}}
	missingSubject := &WAPFavoriteSubjectBLL{dal: &wapFavoritesDAL{ctx: ctx, subject: true, connection: &WAPBLLConnection{}}}
	missingUser := &WAPUserBLL{dal: &wapUserDAL{}}
	for _, call := range []func() error{
		func() error { _, err := missingDetail.Add(m); return err },
		func() error { return missingSubject.Update(s) },
		func() error { return missingUser.UpdateSQLFavorites(ctx, nil) },
	} {
		if err := call(); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal("missing saved pool cannot perform a command", err)
		}
	}
}

func TestWAPFavoritesWriteSavedOwners(t *testing.T) {
	db1, mock1 := favoritesMock(t)
	db2, mock2 := favoritesMock(t)
	calls := 0
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		calls++
		db := db1
		if instance.String() == "second" {
			db = db2
		}
		return &WAPBLLConnection{CommandDB: db}, nil
	}}
	detail, err := r.NewFavoriteDetailBLL(context.Background(), legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	subject, err := r.NewFavoriteSubjectBLL(context.Background(), legacy.TextFromString("second"))
	if err != nil {
		t.Fatal(err)
	}
	user, err := r.NewUserBLL(legacy.TextFromString("first"))
	if err != nil {
		t.Fatal(err)
	}
	r.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
		t.Fatal("write re-resolved a saved owner")
		return nil, nil
	}
	favoritesWriteTestGuard(mock1, false)
	result := &favoritesWriteTestResult{rowError: errors.New("must not read affected rows")}
	mock1.ExpectExec(favoritesWriteTestDetailInsert).WithArgs(favoritesWriteTestDetailArgs()...).WillReturnResult(result)
	mock1.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(37))
	if id, err := detail.Add(favoritesWriteTestDetail(t)); err != nil || id != 37 {
		t.Fatal(id, err)
	}
	favoritesWriteTestGuard(mock2, true)
	mock2.ExpectExec(favoritesWriteTestSubjectInsert).WithArgs(favoritesWriteTestSubjectArgs()...).WillReturnResult(result)
	mock2.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(math.MaxInt64)))
	if id, err := subject.Add(favoritesWriteTestSubject()); err != nil || id != math.MaxInt64 {
		t.Fatal("Subject identity must not be narrowed to Int32", id, err)
	}
	favoritesWriteTestGuard(mock1, false)
	mock1.ExpectExec("DELETE FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000", "42").WillReturnResult(sqlmock.NewResult(0, 0))
	if err := user.UpdateSQLFavorites(context.Background(), legacy.TextFromString("delete from favdetail where siteid=1000 and userid=42")); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || result.idCalls != 0 || result.rowCalls != 0 {
		t.Fatal("wrong owner or forbidden Result method", calls, result)
	}
}

func TestWAPFavoritesWriteUpdateNoAffectedRowsGate(t *testing.T) {
	for _, subject := range []bool{false, true} {
		db, mock := favoritesMock(t)
		detail, sub := favoritesWriteTestBLLs(db, context.Background())
		favoritesWriteTestGuard(mock, subject)
		result := &favoritesWriteTestResult{rows: 0, rowError: errors.New("UPDATE must not read affected rows")}
		query, args := favoritesWriteTestDetailUpdate, favoritesWriteTestDetailArgs()
		id := int64(887)
		if subject {
			query, args, id = favoritesWriteTestSubjectUpdate, favoritesWriteTestSubjectArgs(), 991
		}
		mock.ExpectExec(query).WithArgs(append(args, id)...).WillReturnResult(result)
		var err error
		if subject {
			err = sub.Update(favoritesWriteTestSubject())
		} else {
			err = detail.Update(favoritesWriteTestDetail(t))
		}
		if err != nil || result.idCalls != 0 || result.rowCalls != 0 {
			t.Fatal("full UPDATE, no identity or affected-row read", err, result)
		}
	}
	for _, subject := range []bool{false, true} {
		db, mock := favoritesMock(t)
		detail, sub := favoritesWriteTestBLLs(db, context.Background())
		favoritesWriteTestGuard(mock, subject)
		if subject {
			m := favoritesWriteTestSubject()
			m.SubjectName = nil
			args := favoritesWriteTestSubjectArgs()
			args[2] = nil
			mock.ExpectExec(favoritesWriteTestSubjectUpdate).WithArgs(append(args, int64(991))...).WillReturnResult(sqlmock.NewResult(0, 0))
			if err := sub.Update(m); err != nil {
				t.Fatal(err)
			}
		} else {
			m := favoritesWriteTestDetail(t)
			m.Title, m.URL = nil, nil
			args := favoritesWriteTestDetailArgs()
			args[3], args[4] = nil, nil
			mock.ExpectExec(favoritesWriteTestDetailUpdate).WithArgs(append(args, int64(887))...).WillReturnResult(sqlmock.NewResult(0, 0))
			if err := detail.Update(m); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWAPFavoritesWriteIdentityAfterInsert(t *testing.T) {
	for _, kind := range []string{"zero", "negative", "int32Max", "int32Overflow", "int32Underflow", "nullObject", "DBNull", "scalarError", "scalarScan", "execError", "nativeExec"} {
		t.Run(kind, func(t *testing.T) {
			db, mock := favoritesMock(t)
			b, _ := favoritesWriteTestBLLs(db, context.Background())
			favoritesWriteTestGuard(mock, false)
			failure := errors.New("actual execution/scalar failure")
			result := &favoritesWriteTestResult{rowError: failure}
			exec := mock.ExpectExec(favoritesWriteTestDetailInsert).WithArgs(favoritesWriteTestDetailArgs()...)
			if kind == "execError" {
				exec.WillReturnError(failure)
			} else if kind == "nativeExec" {
				exec.WillReturnError(&mysql.MySQLError{Number: 1406, Message: "SQLMock native failure"})
			} else {
				exec.WillReturnResult(result)
				query := mock.ExpectQuery("SELECT LAST_INSERT_ID()")
				rows := sqlmock.NewRows([]string{"identity"})
				switch kind {
				case "zero":
					rows.AddRow(int64(0))
				case "negative":
					rows.AddRow(int64(-1))
				case "int32Max":
					rows.AddRow(int64(math.MaxInt32))
				case "int32Overflow":
					rows.AddRow(int64(math.MaxInt32) + 1)
				case "int32Underflow":
					rows.AddRow(int64(math.MinInt32) - 1)
				case "DBNull":
					rows.AddRow(nil)
				case "scalarScan":
					rows.AddRow("not an integer")
				}
				if kind == "scalarError" {
					query.WillReturnError(failure)
				} else {
					query.WillReturnRows(rows)
				}
			}
			id, err := b.Add(favoritesWriteTestDetail(t))
			switch kind {
			case "zero", "negative", "int32Max", "nullObject":
				want := int32(0)
				if kind == "negative" {
					want = -1
				}
				if kind == "int32Max" {
					want = math.MaxInt32
				}
				if kind == "nullObject" {
					want = 1
				}
				if err != nil || id != want {
					t.Fatal(kind, id, err)
				}
			case "int32Overflow", "int32Underflow":
				if !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(err)
				}
			case "DBNull", "nativeExec":
				if !errors.Is(err, ErrWAPFavoritesStoragePending) {
					t.Fatal(err)
				}
			case "execError", "scalarError":
				if err != failure {
					t.Fatal(err)
				}
			case "scalarScan":
				if err == nil {
					t.Fatal("invalid scalar scan was accepted")
				}
			}
			if result.idCalls != 0 || result.rowCalls != 0 {
				t.Fatal("INSERT Result methods are not the scalar", result)
			}
		})
	}
	for _, kind := range []string{"nullObject", "DBNull", "error"} {
		t.Run("subject-"+kind, func(t *testing.T) {
			db, mock := favoritesMock(t)
			_, b := favoritesWriteTestBLLs(db, context.Background())
			favoritesWriteTestGuard(mock, true)
			mock.ExpectExec(favoritesWriteTestSubjectInsert).WithArgs(favoritesWriteTestSubjectArgs()...).WillReturnResult(&favoritesWriteTestResult{})
			query := mock.ExpectQuery("SELECT LAST_INSERT_ID()")
			failure := errors.New("subject scalar failure after INSERT")
			if kind == "error" {
				query.WillReturnError(failure)
			} else {
				rows := sqlmock.NewRows([]string{"identity"})
				if kind == "DBNull" {
					rows.AddRow(nil)
				}
				query.WillReturnRows(rows)
			}
			id, err := b.Add(favoritesWriteTestSubject())
			switch kind {
			case "nullObject":
				if err != nil || id != 1 {
					t.Fatal(id, err)
				}
			case "DBNull":
				if !errors.Is(err, ErrWAPFavoritesStoragePending) {
					t.Fatal(err)
				}
			case "error":
				if err != failure {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestWAPFavoritesWriteSessionAndMetadataGuards(t *testing.T) {
	for _, extra := range []int64{0, 1} {
		t.Run("packet-extra-"+[]string{"zero", "one"}[extra], func(t *testing.T) {
			db, mock := favoritesMock(t)
			b, _ := favoritesWriteTestBLLs(db, context.Background())
			row := favoritesWriteTestSessionRow()
			row[8] = int64(4096+2*len("<b>\u4e2d&\x00\U0001f600")+32+2*len("https://example.test/a?x=1&y=%25")+32) + extra
			favoritesWriteTestSession(mock, row)
			if extra != 0 {
				favoritesWriteTestMetadata(mock, false, "", "", 0)
				mock.ExpectExec(favoritesWriteTestDetailInsert).WithArgs(favoritesWriteTestDetailArgs()...).WillReturnResult(&favoritesWriteTestResult{})
				mock.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(73))
			}
			id, err := b.Add(favoritesWriteTestDetail(t))
			if extra == 0 {
				if !errors.Is(err, ErrWAPFavoritesStoragePending) {
					t.Fatal("equal packet bound must stop before INSERT", err)
				}
			} else if err != nil || id != 73 {
				t.Fatal("packet just above planned bytes", id, err)
			}
		})
	}
	for _, tc := range []struct {
		name  string
		index int
		value driver.Value
	}{
		{"strictMode", 0, "NOT_STRICT_TRANS_TABLES"}, {"timezone", 1, "UTC"}, {"autocommit", 2, int64(0)},
		{"client", 3, "utf8"}, {"connection", 4, "latin1"}, {"results", 5, "binary"},
		{"catalog", 6, ""}, {"roles", 7, "actor"}, {"packet", 8, int64(4096)},
		{"increment", 9, int64(2)}, {"offset", 10, int64(2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock := favoritesMock(t)
			b, _ := favoritesWriteTestBLLs(db, context.Background())
			row := favoritesWriteTestSessionRow()
			row[tc.index] = tc.value
			favoritesWriteTestSession(mock, row)
			if _, err := b.Add(favoritesWriteTestDetail(t)); !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal("guard must stop before INSERT", err)
			}
		})
	}
	for _, kind := range []string{"strictAll", "sessionError", "ddlError", "ddlMismatch", "grantError", "noTriggerVisibility", "triggerError", "triggerPresent"} {
		t.Run(kind, func(t *testing.T) {
			db, mock := favoritesMock(t)
			_, b := favoritesWriteTestBLLs(db, context.Background())
			failure := errors.New("guard reader failure")
			if kind == "sessionError" {
				mock.ExpectQuery(favoritesWriteTestSessionSQL).WillReturnError(failure)
			} else {
				row := favoritesWriteTestSessionRow()
				if kind == "strictAll" {
					row[0] = "NO_ENGINE_SUBSTITUTION,STRICT_ALL_TABLES"
				}
				favoritesWriteTestSession(mock, row)
				create := mock.ExpectQuery("SHOW CREATE TABLE `favsubject`")
				if kind == "ddlError" {
					create.WillReturnError(failure)
				} else {
					ddl := favoritesWriteTestSubjectDDL
					if kind == "ddlMismatch" {
						ddl = strings.Replace(ddl, "varchar(50)", "varchar(51)", 1)
					}
					create.WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow("favsubject", ddl))
					if kind != "ddlMismatch" {
						grants := mock.ExpectQuery("SHOW GRANTS")
						if kind == "grantError" {
							grants.WillReturnError(failure)
						} else {
							grant := "GRANT TRIGGER ON `fixture`.`favsubject` TO `actor`@`localhost`"
							if kind == "noTriggerVisibility" {
								grant = "GRANT SELECT ON `fixture`.* TO `actor`@`localhost`"
							}
							grants.WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant)).RowsWillBeClosed()
							if kind != "noTriggerVisibility" {
								trigger := mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='favsubject'")
								if kind == "triggerError" {
									trigger.WillReturnError(failure)
								} else {
									count := int64(0)
									if kind == "triggerPresent" {
										count = 1
									}
									trigger.WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(count))
								}
							}
						}
					}
				}
			}
			if kind == "strictAll" {
				mock.ExpectExec(favoritesWriteTestSubjectInsert).WithArgs(favoritesWriteTestSubjectArgs()...).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(73))
			}
			id, err := b.Add(favoritesWriteTestSubject())
			if kind == "strictAll" {
				if err != nil || id != 73 {
					t.Fatal(id, err)
				}
			} else if strings.HasSuffix(kind, "Error") {
				if !errors.Is(err, failure) {
					t.Fatal("preserve guard reader error", err)
				}
			} else if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPFavoritesWriteScopedDeletePlans(t *testing.T) {
	for _, tc := range []struct {
		source, table, tail string
		args                []any
		subject             bool
	}{
		{"delete from favdetail where siteid=1000 and userid=42", "favdetail", "", []any{"1000", "42"}, false},
		{"delete from favdetail where siteid=1000 and userid=42 and id=7", "favdetail", " AND `id`=CAST(? AS DECIMAL(38,0))", []any{"1000", "42", "7"}, false},
		{"delete from favdetail where siteid=1000 and userid=42 and favtypeid=9223372036854775807", "favdetail", " AND `favtypeid`=CAST(? AS DECIMAL(38,0))", []any{"1000", "42", "9223372036854775807"}, false},
		{"delete from favsubject where siteid=1000 and userid=42", "favsubject", "", []any{"1000", "42"}, true},
		{"DELETE FROM [favsubject] WHERE [siteid]=-9223372036854775808 AND [userid]=42 AND [id]=-7", "favsubject", " AND `id`=CAST(? AS DECIMAL(38,0))", []any{"-9223372036854775808", "42", "-7"}, true},
	} {
		p, subject, err := planFavoritesDelete(legacy.TextFromString(tc.source))
		want := "DELETE FROM `" + tc.table + "` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))" + tc.tail
		if err != nil || subject != tc.subject || p.query != want || !reflect.DeepEqual(p.args, tc.args) {
			t.Fatal("five original scoped shapes, no Int32 category coercion", tc.source, p, subject, err)
		}
	}
	for _, source := range []string{
		"", "delete from favdetail", "delete from favdetail where id=7",
		"delete from favdetail where siteid=1000", "delete from favdetail where userid=42 and siteid=1000",
		"delete from favsubject where siteid=1000 and userid=42 and favtypeid=7",
		"delete from favdetail where siteid=1000 and userid=42 and id=7 and favtypeid=1",
		"delete from user where siteid=1000 and userid=42", "delete from favdetail where siteid=1000 or userid=42",
		"delete from favdetail where siteid=1000 and userid=42; delete from favsubject",
		"delete from favdetail where siteid='1000' and userid=42",
		"delete from favdetail where siteid=01000 and userid=42", "delete from favdetail where siteid=+1000 and userid=42",
		"delete from favdetail where siteid=1000 and userid=42 and id=9223372036854775808",
	} {
		if _, _, err := planFavoritesDelete(legacy.TextFromString(source)); !errors.Is(err, ErrWAPFavoritesStoragePending) {
			t.Fatal("unsupported command/literal must remain pending", source, err)
		}
	}
}

func TestWAPFavoritesWriteScopedDeleteExecution(t *testing.T) {
	for _, count := range []int64{0, -1, math.MaxInt32, math.MaxInt32 + 1, math.MinInt32 - 1} {
		db, mock := favoritesMock(t)
		b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: db}}}
		favoritesWriteTestGuard(mock, true)
		result := &favoritesWriteTestResult{rows: count}
		mock.ExpectExec("DELETE FROM `favsubject` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0)) AND `id`=CAST(? AS DECIMAL(38,0))").WithArgs("1000", "42", "7").WillReturnResult(result)
		err := b.UpdateSQLFavorites(context.Background(), legacy.TextFromString("delete from favsubject where siteid=1000 and userid=42 and id=7"))
		if count > math.MaxInt32 || count < math.MinInt32 {
			if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal(count, err)
			}
		} else if err != nil {
			t.Fatal("zero/negative affected count is not an extra success gate", count, err)
		}
		if result.idCalls != 0 || result.rowCalls != 1 {
			t.Fatal("Main ExecuteQuery result only, no cascade/identity", result)
		}
	}
	for _, kind := range []string{"exec", "native", "rows"} {
		db, mock := favoritesMock(t)
		b := &WAPUserBLL{dal: &wapUserDAL{connection: &WAPBLLConnection{CommandDB: db}}}
		favoritesWriteTestGuard(mock, false)
		failure := errors.New("delete result failure")
		exec := mock.ExpectExec("DELETE FROM `favdetail` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) AND `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000", "42")
		if kind == "exec" {
			exec.WillReturnError(failure)
		} else if kind == "native" {
			exec.WillReturnError(&mysql.MySQLError{Number: 1142, Message: "native denied"})
		} else {
			exec.WillReturnResult(&favoritesWriteTestResult{rowError: failure})
		}
		err := b.UpdateSQLFavorites(context.Background(), legacy.TextFromString("delete from favdetail where siteid=1000 and userid=42"))
		if kind == "native" {
			if !errors.Is(err, ErrWAPFavoritesStoragePending) {
				t.Fatal(err)
			}
		} else if err != failure {
			t.Fatal(err)
		}
	}
}
