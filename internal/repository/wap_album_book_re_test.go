package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// These provider fakes verify binding and failure order, not native MySQL parity.
const albumReTestPredicate = " FROM `wap_albumre` WHERE `ischeck`=CAST(? AS DECIMAL(38,0)) AND `bookid`=CAST(? AS DECIMAL(38,0))"
const albumReTestInsert = "INSERT INTO `wap_albumre` (`devid`,`userid`,`nickname`,`classid`,`bookid`,`content`,`redate`,`ischeck`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?)"
const albumReTestTriggerSQL = "SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_albumre'"

// Fixed full declaration from the current comment-table source map; the
// expected signature must not be obtained by calling the validator under test.
const albumReTestDDL = "CREATE TABLE `wap_albumre` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `devid` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `userid` bigint DEFAULT NULL,\n" +
	"  `nickname` varchar(100) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `classid` bigint DEFAULT NULL,\n" +
	"  `bookid` bigint DEFAULT NULL,\n" +
	"  `content` longtext COLLATE utf8mb4_bin,\n" +
	"  `redate` datetime DEFAULT NULL,\n" +
	"  `isCheck` smallint DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func albumReTestModel() *auth.WAPAlbumReply {
	x := legacy.TextFromString
	return &auth.WAPAlbumReply{DeviceID: x("1000"), UserID: 42, Nickname: x("member"), ClassID: 886, BookID: 3, Content: x("comment"), Date: legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2026, 11, 10)}, IsCheck: 0, HangBiaoShi: -7}
}

func albumReTestSession() []driver.Value {
	return []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(65536)}
}

func expectAlbumReTestSession(m sqlmock.Sqlmock, values []driver.Value) {
	m.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow(values...))
}

func expectAlbumReTestDDL(m sqlmock.Sqlmock, table, ddl string) {
	m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_albumre`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, ddl))
}

func expectAlbumReTestGuard(m sqlmock.Sqlmock) {
	expectAlbumReTestSession(m, albumReTestSession())
	expectAlbumReTestDDL(m, "wap_albumre", albumReTestDDL)
	m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`"))
	m.ExpectQuery(regexp.QuoteMeta(albumReTestTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func albumReTestGuardCall(t *testing.T, c *WAPBLLConnection, bytes int64) error {
	t.Helper()
	conn, err := c.CommandDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	return guardAlbumComment(context.Background(), conn, bytes)
}

func TestWAPAlbumBookReStorageCountDoesNotUseProcedureTruncation(t *testing.T) {
	x := legacy.TextFromString
	where := x(strings.Repeat(" ", 1001) + "devid='1000' and ischeck=0 and bookid=3")
	c, m := userVisitReadTestConnection(t)
	b := &WAPAlbumBookViewBLL{connection: c, replies: true, reference: true}
	m.ExpectQuery(regexp.QuoteMeta("SELECT `devid`"+albumReTestPredicate)).WithArgs("0", "3").WillReturnRows(sqlmock.NewRows([]string{"devid"}).AddRow(nil).AddRow("9999").AddRow("1000 ").AddRow("1000")).RowsWillBeClosed()
	if n, err := b.CommentCount(context.Background(), where); err != nil || n != 2 {
		t.Fatal("Count truncated WHERE or lost original site comparison", n, err)
	}
	q := auth.WAPMyAlbumQuery{ReferenceTemplate: true, PageSize: 1, PageIndex: 1, TotalCount: 2, Fields: x("*"), OrderField: x("id"), OrderType: 1, Where: where}
	if _, err := b.CommentList(context.Background(), q); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
		t.Fatal("comment List bypassed varchar(1000) procedure conversion", err)
	}
	if _, err := b.Replies(context.Background(), q); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
		t.Fatal("old detail List bypassed varchar(1000) procedure conversion", err)
	}
	// In the opposite direction, List discards a suffix beyond byte 1000,
	// while Count must still reject that unsupported full predicate.
	prefix := "devid='1000' and ischeck=0 and bookid=3"
	q.Where = x(prefix + strings.Repeat(" ", 1000-len(prefix)) + " OR 1=1")
	if _, err := planAlbumReplies(q); err != nil {
		t.Fatal("List did not truncate its suffix", err)
	}
	if _, err := b.CommentCount(context.Background(), q.Where); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
		t.Fatal("Count silently dropped the predicate suffix", err)
	}
}

func TestWAPAlbumBookReStorageCountProjectionFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows *sqlmock.Rows
	}{
		{"missing-devid", sqlmock.NewRows([]string{"other"}).AddRow("1000")},
		{"invalid-text", sqlmock.NewRows([]string{"devid"}).AddRow("\xff")},
		{"duplicate-column", sqlmock.NewRows([]string{"devid", "DEVID"}).AddRow("1000", "1000")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			m.ExpectQuery(regexp.QuoteMeta("SELECT `devid`"+albumReTestPredicate)).WithArgs("0", "3").WillReturnRows(tc.rows).RowsWillBeClosed()
			b := &WAPAlbumBookViewBLL{connection: c, replies: true}
			if n, err := b.CommentCount(context.Background(), legacy.TextFromString("devid='1000' and ischeck=0 and bookid=3")); err == nil || n != 0 {
				t.Fatal(n, err)
			}
		})
	}
}

func albumReTestRow() referenceUserInfoRow {
	r := referenceUserInfoRow{}
	for _, n := range []string{"id", "userid", "classid", "bookid", "ischeck"} {
		r[n] = sql.NullString{String: "1", Valid: true}
	}
	for n, v := range map[string]string{"devid": "1000", "nickname": "member", "content": "comment", "redate": "2026-11-10 12:00:00"} {
		r[n] = sql.NullString{String: v, Valid: true}
	}
	return r
}

func TestWAPAlbumBookReStorageMapperProfilesAndReadOrder(t *testing.T) {
	for _, tc := range []struct {
		name    string
		check   sql.NullString
		want    int64
		wantErr error
	}{
		{"long-max", sql.NullString{String: "9223372036854775807", Valid: true}, math.MaxInt64, nil},
		{"null", sql.NullString{}, 0, legacy.ErrCLRFormat},
		{"malformed", sql.NullString{String: "bad", Valid: true}, 0, legacy.ErrCLRFormat},
		{"overflow", sql.NullString{String: "9223372036854775808", Valid: true}, 0, legacy.ErrCLROverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := albumReTestRow()
			r["ischeck"] = tc.check
			old, err := mapAlbumReply(r)
			if err != nil || old.IsCheck != 0 || old.HangBiaoShi != 0 {
				t.Fatal("old mapper read new fields", old, err)
			}
			got, err := mapAlbumReplyProfile(r, true)
			if tc.wantErr != nil {
				if got != nil || !errors.Is(err, tc.wantErr) {
					t.Fatal(got, err)
				}
			} else if err != nil || got.IsCheck != tc.want || got.HangBiaoShi != 0 {
				t.Fatal(got, err)
			}
		})
	}
	r := albumReTestRow()
	delete(r, "ischeck")
	if _, err := mapAlbumReply(r); err != nil {
		t.Fatal("legacy eight-field mapper changed", err)
	}
	delete(r, "content")
	_, err := mapAlbumReplyProfile(r, true)
	var column *auth.WAPCounterDataColumnError
	if !errors.As(err, &column) || column.Name.String() != "ischeck" {
		t.Fatal("content accessed before ischeck", err)
	}
	r["bookid"] = sql.NullString{String: "bad", Valid: true}
	if _, err := mapAlbumReplyProfile(r, true); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("ischeck accessed before bookid", err)
	}
	r = albumReTestRow()
	r["ischeck"] = sql.NullString{String: "bad", Valid: true}
	r["content"] = sql.NullString{String: "\xff", Valid: true}
	if _, err := mapAlbumReplyProfile(r, true); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("content error overtook ischeck parse", err)
	}
}

func TestWAPAlbumBookReStorageListChoosesOnlyCommentLongMapper(t *testing.T) {
	for _, tc := range []struct {
		name               string
		reference, comment bool
		want               int64
	}{
		{"first-comment", false, true, 0}, {"second-comment", true, true, 7}, {"second-detail", true, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := legacy.TextFromString
			c, m := userVisitReadTestConnection(t)
			b := &WAPAlbumBookViewBLL{connection: c, replies: true, reference: tc.reference}
			q := auth.WAPMyAlbumQuery{ReferenceTemplate: tc.reference, PageSize: 1, PageIndex: 2, TotalCount: 2, Fields: x("*"), OrderField: x("id"), OrderType: 1, Where: x("devid='1000' and ischeck=7 and bookid=3")}
			rows := sqlmock.NewRows([]string{"id", "devid", "userid", "nickname", "classid", "bookid", "content", "redate", "ischeck", "HangBiaoShi"}).
				AddRow(9, "9999", "bad", "excluded", 886, 3, "ignored", "bad", 7, "bad").
				AddRow(8, "1000 ", 42, "first", 886, 3, "discarded", "bad", 7, "bad").
				AddRow(7, "1000", 42, "second", 886, 3, "kept", "2026-11-10 12:00:00", 7, "not mapped")
			m.ExpectQuery(regexp.QuoteMeta("SELECT *"+albumReTestPredicate+" ORDER BY `id` DESC,`HangBiaoShi` ASC")).WithArgs("7", "3").WillReturnRows(rows).RowsWillBeClosed()
			var got []*auth.WAPAlbumReply
			var err error
			if tc.comment {
				got, err = b.CommentList(context.Background(), q)
			} else {
				got, err = b.Replies(context.Background(), q)
			}
			if err != nil || len(got) != 1 || got[0].ID != 7 || got[0].IsCheck != tc.want || got[0].Content.String() != "kept" {
				t.Fatal(got, err)
			}
		})
	}
}

func TestWAPAlbumBookReStorageParametersAndSmallDateTime(t *testing.T) {
	item := albumReTestModel()
	item.DeviceID = legacy.TextFromString("1000'")
	item.Nickname = legacy.TextFromString("\u4e2d\U0001f600")
	item.Content = legacy.TextFromString("a\x00'b")
	item.IsCheck = math.MinInt16
	args, bytes, err := albumCommentParameters(item)
	want := []any{"1000'", int64(42), "\u4e2d\U0001f600", int64(886), int64(3), "a\x00'b", "2026-11-10 00:00:00", int64(math.MinInt16), int32(-7)}
	wantBytes := int64(4096 + (len("1000'")+len("\u4e2d\U0001f600")+len("a\x00'b"))*2 + 3*32)
	if err != nil || !reflect.DeepEqual(args, want) || bytes != wantBytes {
		t.Fatal(args, bytes, err)
	}
	for _, tc := range []struct {
		name  string
		ticks int64
		want  string
	}{
		{"before-300hz-boundary", 299983333, "2026-11-10 00:00:00"},
		{"at-300hz-boundary", 299983334, "2026-11-10 00:01:00"},
		{"thirty-seconds", 300000000, "2026-11-10 00:01:00"},
		{"day-carry", replyCLRTicksPerDay - 1, "2026-11-11 00:00:00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := albumReTestModel()
			v.Date.Ticks += tc.ticks
			args, _, err := albumCommentParameters(v)
			if err != nil || args[6] != tc.want {
				t.Fatal(args, err)
			}
		})
	}
	for _, tc := range []struct {
		name   string
		change func(*auth.WAPAlbumReply)
	}{
		{"nil-devid", func(v *auth.WAPAlbumReply) { v.DeviceID = nil }},
		{"nil-nickname", func(v *auth.WAPAlbumReply) { v.Nickname = nil }},
		{"nil-content", func(v *auth.WAPAlbumReply) { v.Content = nil }},
		{"devid-size", func(v *auth.WAPAlbumReply) { v.DeviceID = legacy.TextFromString(strings.Repeat("x", 256)) }},
		{"nickname-utf16-size", func(v *auth.WAPAlbumReply) { v.Nickname = legacy.TextFromString(strings.Repeat("\U0001f600", 51)) }},
		{"content-size", func(v *auth.WAPAlbumReply) { v.Content = make(legacy.Text, replyContentUTF16Limit+1) }},
		{"unpaired-surrogate", func(v *auth.WAPAlbumReply) { v.Content = legacy.Text{0xd800} }},
		{"smallint-low", func(v *auth.WAPAlbumReply) { v.IsCheck = math.MinInt16 - 1 }},
		{"smallint-high", func(v *auth.WAPAlbumReply) { v.IsCheck = math.MaxInt16 + 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := albumReTestModel()
			tc.change(v)
			if args, _, err := albumCommentParameters(v); args != nil || !errors.Is(err, auth.ErrWAPAlbumBookRePending) {
				t.Fatal(args, err)
			}
		})
	}
	item = albumReTestModel()
	item.DeviceID, item.Nickname, item.Content = legacy.Text{}, legacy.Text{}, legacy.Text{}
	item.IsCheck = math.MaxInt16
	if _, _, err := albumCommentParameters(item); err != nil {
		t.Fatal("empty is not null", err)
	}
	item.Date.Ticks = replyCivilTicks(1899, 12, 31) + replyCLRTicksPerDay - 100000
	if _, _, err := albumCommentParameters(item); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
		t.Fatal("lower range checked after minute rounding", err)
	}
	item.Date.Ticks = replyCivilTicks(2079, 6, 6) + replyCLRTicksPerDay - 1
	if _, _, err := albumCommentParameters(item); !errors.Is(err, auth.ErrWAPBBSReplyAddPending) {
		t.Fatal("upper day carry accepted", err)
	}
	item.Date.Ticks = replyCivilTicks(1752, 12, 31)
	item.IsCheck = math.MaxInt16 + 1
	var dateError *replyDateSqlTypeError
	if _, _, err := albumCommentParameters(item); !errors.As(err, &dateError) {
		t.Fatal("SMALLINT checked before DateTime provider", err)
	}
	if _, _, err := albumCommentParameters(nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
}

func TestWAPAlbumBookReStorageFullDDLGuard(t *testing.T) {
	for _, ddl := range []string{albumReTestDDL, strings.Replace(albumReTestDDL, "ENGINE=InnoDB ", "ENGINE=InnoDB AUTO_INCREMENT=123456 ", 1)} {
		if !albumCommentDDLProven(ddl) {
			t.Fatal("original declaration rejected")
		}
	}
	for name, ddl := range map[string]string{
		"table":                   strings.Replace(albumReTestDDL, "`wap_albumre`", "`wap_bbsre`", 1),
		"identity":                strings.Replace(albumReTestDDL, " NOT NULL AUTO_INCREMENT", " NOT NULL", 1),
		"width":                   strings.Replace(albumReTestDDL, "varchar(255)", "varchar(256)", 1),
		"null":                    strings.Replace(albumReTestDDL, "`userid` bigint DEFAULT NULL", "`userid` bigint NOT NULL", 1),
		"date":                    strings.Replace(albumReTestDDL, "`redate` datetime", "`redate` datetime(6)", 1),
		"default":                 strings.Replace(albumReTestDDL, "DEFAULT '0'", "DEFAULT '1'", 1),
		"type":                    strings.Replace(albumReTestDDL, "`isCheck` smallint", "`isCheck` int", 1),
		"index":                   strings.Replace(albumReTestDDL, "PRIMARY KEY (`id`)", "KEY `id` (`id`)", 1),
		"added-index":             strings.Replace(albumReTestDDL, "PRIMARY KEY (`id`)", "PRIMARY KEY (`id`),\n  KEY `book` (`bookid`)", 1),
		"missing-column":          strings.Replace(albumReTestDDL, "  `HangBiaoShi` int DEFAULT NULL,\n", "", 1),
		"engine":                  strings.Replace(albumReTestDDL, "ENGINE=InnoDB", "ENGINE=MyISAM", 1),
		"collation":               strings.Replace(albumReTestDDL, "utf8mb4_bin", "utf8mb4_general_ci", 1),
		"row-format":              strings.Replace(albumReTestDDL, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT", 1),
		"counter-looking-default": strings.Replace(albumReTestDDL, "DEFAULT '0'", "DEFAULT 'AUTO_INCREMENT=9'", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if ddl == albumReTestDDL || albumCommentDDLProven(ddl) {
				t.Fatal("changed full declaration accepted")
			}
		})
	}
}

func TestWAPAlbumBookReStorageSessionGuard(t *testing.T) {
	for _, tc := range []struct {
		name   string
		column int
		value  driver.Value
	}{
		{"not-strict", 0, "NO_ENGINE_SUBSTITUTION"}, {"strict-substring", 0, "NOT_STRICT_TRANS_TABLES"},
		{"zone", 1, "+00:00"}, {"autocommit", 2, int64(0)},
		{"client", 3, "utf8mb3"}, {"connection", 4, "latin1"}, {"results", 5, "utf8mb3"},
		{"catalog", 6, ""}, {"roles", 7, "`writer`@`%`"}, {"packet-equal", 8, int64(4096)},
		{"packet-smaller", 8, int64(4095)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			values := albumReTestSession()
			values[tc.column] = tc.value
			expectAlbumReTestSession(m, values)
			want := auth.ErrWAPAlbumBookRePending
			if tc.name == "catalog" {
				want = auth.ErrWAPUserVisitDALPending
			}
			if err := albumReTestGuardCall(t, c, 4096); !errors.Is(err, want) {
				t.Fatal("invalid session did not stop at its guard", err)
			}
		})
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "NO_ENGINE_SUBSTITUTION,STRICT_ALL_TABLES"} {
		t.Run(mode, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			values := albumReTestSession()
			values[0] = mode
			values[8] = int64(4097)
			expectAlbumReTestSession(m, values)
			expectAlbumReTestDDL(m, "wap_albumre", albumReTestDDL)
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`"))
			m.ExpectQuery(regexp.QuoteMeta(albumReTestTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
			if err := albumReTestGuardCall(t, c, 4096); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumBookReStorageMetadataAndTriggerVisibility(t *testing.T) {
	for _, tc := range []struct {
		name, catalog, grant string
		triggers             int
		allowed              bool
	}{
		{"table-scope", "kelin", "GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`", 0, true},
		{"database-scope", "kelin", "GRANT TRIGGER ON `kelin`.* TO `fixture`@`localhost`", 0, true},
		{"global-scope", "kelin", "GRANT ALL PRIVILEGES ON *.* TO `fixture`@`localhost`", 0, true},
		{"wrong-table", "kelin", "GRANT TRIGGER ON `kelin`.`wap_bbsre` TO `fixture`@`localhost`", -1, false},
		{"wrong-database", "kelin", "GRANT TRIGGER ON `other`.* TO `fixture`@`localhost`", -1, false},
		{"insert-only", "kelin", "GRANT INSERT ON `kelin`.`wap_albumre` TO `fixture`@`localhost`", -1, false},
		{"revoke", "kelin", "REVOKE TRIGGER ON `kelin`.* FROM `fixture`@`localhost`", -1, false},
		{"trigger-present", "kelin", "GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			values := albumReTestSession()
			values[6] = tc.catalog
			expectAlbumReTestSession(m, values)
			expectAlbumReTestDDL(m, "wap_albumre", albumReTestDDL)
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(tc.grant)).RowsWillBeClosed()
			if tc.triggers >= 0 {
				m.ExpectQuery(regexp.QuoteMeta(albumReTestTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(tc.triggers))
			}
			err := albumReTestGuardCall(t, c, 4096)
			if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal(err)
			}
		})
	}
	for _, partial := range []int{0, 1} {
		t.Run([]string{"escaped-grant", "escaped-partial-revokes"}[partial], func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			values := albumReTestSession()
			values[6] = "kelin_fixture%"
			expectAlbumReTestSession(m, values)
			expectAlbumReTestDDL(m, "wap_albumre", albumReTestDDL)
			m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin\\_fixture\\%`.* TO `fixture`@`localhost`"))
			m.ExpectQuery(regexp.QuoteMeta("SELECT @@global.partial_revokes")).WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(partial))
			if partial == 0 {
				m.ExpectQuery(regexp.QuoteMeta(albumReTestTriggerSQL)).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
			}
			if err := albumReTestGuardCall(t, c, 4096); partial == 0 && err != nil || partial != 0 && !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal(err)
			}
		})
	}
	for _, tc := range []struct{ name, table, ddl string }{
		{"wrong-observed-table", "wap_bbsre", albumReTestDDL},
		{"changed-ddl", "wap_albumre", strings.Replace(albumReTestDDL, "smallint", "int", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			expectAlbumReTestSession(m, albumReTestSession())
			expectAlbumReTestDDL(m, tc.table, tc.ddl)
			if err := albumReTestGuardCall(t, c, 4096); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal("DDL mismatch did not stop at metadata guard", err)
			}
		})
	}
}

func TestWAPAlbumBookReStorageAddIdentityOnlyAfterInsert(t *testing.T) {
	for _, tc := range []struct {
		name     string
		identity driver.Value
		want     int32
		wantErr  error
	}{
		{"normal", int64(23), 23, nil}, {"null-scalar", nil, 1, nil}, {"max-int32", int64(math.MaxInt32), math.MaxInt32, nil},
		{"min-int32", int64(math.MinInt32), math.MinInt32, nil}, {"upper-overflow", int64(math.MaxInt32) + 1, 0, legacy.ErrCLROverflow},
		{"lower-overflow", int64(math.MinInt32) - 1, 0, legacy.ErrCLROverflow},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			b := &WAPAlbumBookViewBLL{connection: c, replies: true}
			expectAlbumReTestGuard(m)
			// The driver's insert-result identity is deliberately different.
			m.ExpectExec(regexp.QuoteMeta(albumReTestInsert)).WithArgs("1000", int64(42), "member", int64(886), int64(3), "comment", "2026-11-10 00:00:00", int64(0), int32(-7)).WillReturnResult(sqlmock.NewResult(999, 1))
			m.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(tc.identity))
			got, err := b.AddComment(context.Background(), albumReTestModel())
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatal("identity conversion/order changed", got, err)
			}
		})
	}
	for _, identityStage := range []bool{false, true} {
		t.Run(map[bool]string{false: "insert-failure", true: "identity-failure"}[identityStage], func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			b := &WAPAlbumBookViewBLL{connection: c, replies: true}
			sentinel := errors.New("controlled comment provider failure")
			expectAlbumReTestGuard(m)
			exec := m.ExpectExec(regexp.QuoteMeta(albumReTestInsert)).WithArgs("1000", int64(42), "member", int64(886), int64(3), "comment", "2026-11-10 00:00:00", int64(0), int32(-7))
			if identityStage {
				exec.WillReturnResult(sqlmock.NewResult(9, 1))
				m.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnError(sentinel)
			} else {
				exec.WillReturnError(sentinel)
			}
			if n, err := b.AddComment(context.Background(), albumReTestModel()); n != 0 || err != sentinel {
				t.Fatal(n, err)
			}
		})
	}
}

func TestWAPAlbumBookReStorageGuardFailurePreventsInsert(t *testing.T) {
	for _, stage := range []string{"session", "ddl", "grants", "grant-rows", "triggers"} {
		t.Run(stage, func(t *testing.T) {
			c, m := userVisitReadTestConnection(t)
			b := &WAPAlbumBookViewBLL{connection: c, replies: true}
			sentinel := errors.New("controlled " + stage + " failure")
			if stage == "session" {
				m.ExpectQuery(regexp.QuoteMeta(bbsUpdateSessionSQL)).WillReturnError(sentinel)
			} else {
				expectAlbumReTestSession(m, albumReTestSession())
				if stage == "ddl" {
					m.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_albumre`")).WillReturnError(sentinel)
				} else {
					expectAlbumReTestDDL(m, "wap_albumre", albumReTestDDL)
					grants := m.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS"))
					if stage == "grants" {
						grants.WillReturnError(sentinel)
					} else {
						rows := sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`")
						if stage == "grant-rows" {
							rows.RowError(0, sentinel)
						}
						grants.WillReturnRows(rows).RowsWillBeClosed()
						if stage == "triggers" {
							m.ExpectQuery(regexp.QuoteMeta(albumReTestTriggerSQL)).WillReturnError(sentinel)
						}
					}
				}
			}
			if n, err := b.AddComment(context.Background(), albumReTestModel()); n != 0 || err != sentinel {
				t.Fatal("guard failure replaced or INSERT attempted", n, err)
			}
		})
	}
}

func TestWAPAlbumBookReStorageOpenAndParameterFailureOrder(t *testing.T) {
	userVisitReadDriverOnce.Do(func() { sql.Register("wap-user-visit-test-fail-open", userVisitReadFailOpenDriver{}) })
	db, err := sql.Open("wap-user-visit-test-fail-open", "controlled")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	b := &WAPAlbumBookViewBLL{connection: &WAPBLLConnection{CommandDB: db}, replies: true}
	before := userVisitReadOpenCalls.Load()
	if _, err := b.AddComment(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) || userVisitReadOpenCalls.Load() != before {
		t.Fatal("nil model reached Open", err)
	}
	item := albumReTestModel()
	item.Content = nil
	if _, err := b.AddComment(context.Background(), item); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
		t.Fatal("provider conversion preceded Open", err)
	}
	if _, err := b.CommentCount(context.Background(), legacy.TextFromString("invalid WHERE")); err != userVisitReadOpenFailure {
		t.Fatal("Count predicate preceded Open", err)
	}
	c, _ := userVisitReadTestConnection(t)
	b.connection = c
	if _, err := b.AddComment(context.Background(), item); !errors.Is(err, auth.ErrWAPAlbumBookRePending) {
		t.Fatal("invalid parameter reached session guard", err)
	}
}

func TestWAPAlbumBookReStorageCounterIsIndependentOfClick(t *testing.T) {
	x := legacy.TextFromString
	c, m := userVisitReadTestConnection(t)
	b := &WAPAlbumBookViewBLL{connection: c}
	m.ExpectExec(regexp.QuoteMeta("UPDATE `wap_album` SET `book_re`=`book_re`+1 WHERE `userid`=? AND `id`=?")).WithArgs(int64(1000), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := b.CommentCounter(context.Background(), x("1000"), x("3"), x("1")); err != nil {
		t.Fatal(err)
	}
	// A later Add failure must not issue a compensating UPDATE or transaction.
	replies := &WAPAlbumBookViewBLL{connection: c, replies: true}
	if _, err := replies.AddComment(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	if err := b.Click(context.Background(), x("1000"), x("3"), x("1")); !errors.Is(err, auth.ErrWAPAlbumBookViewPending) {
		t.Fatal("old Click expanded to comment writes", err)
	}
	if err := b.CommentCounter(context.Background(), x("bad"), x("bad"), x("0")); !errors.Is(err, auth.ErrWAPAlbumBookRePending) {
		t.Fatal("type guard did not precede parsing", err)
	}
	if err := replies.CommentCounter(context.Background(), x("1000"), x("3"), x("1")); !errors.Is(err, auth.ErrWAPAlbumBookRePending) {
		t.Fatal("reply owner updated photo", err)
	}
	if err := b.CommentCounter(context.Background(), x("bad"), x("9223372036854775808"), x("1")); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("id parse preceded site", err)
	}
	if err := b.CommentCounter(context.Background(), x("1000"), x("9223372036854775808"), x("1")); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal(err)
	}
	m.ExpectExec(regexp.QuoteMeta("UPDATE `wap_album` SET `book_click`=`book_click`+1 WHERE `userid`=? AND `id`=?")).WithArgs(int64(1000), int64(3)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err := b.Click(context.Background(), x("1000"), x("3"), x("0")); err != nil {
		t.Fatal(err)
	}
}
