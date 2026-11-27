package repository

import (
	"context"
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

const uploadAddTestDDL = "CREATE TABLE `wap_album` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n  `userid` bigint DEFAULT NULL,\n  `book_classid` bigint DEFAULT NULL,\n" +
	"  `book_title` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n  `book_author` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_ext` varchar(10) COLLATE utf8mb4_bin DEFAULT NULL,\n  `book_size` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_img` longtext COLLATE utf8mb4_bin,\n  `book_file` longtext COLLATE utf8mb4_bin,\n  `book_content` longtext COLLATE utf8mb4_bin,\n" +
	"  `book_re` bigint DEFAULT '0',\n  `book_click` bigint DEFAULT '0',\n  `book_date` datetime(3) DEFAULT NULL,\n" +
	"  `isCheck` smallint DEFAULT '0',\n  `ishidden` smallint DEFAULT '0',\n  `smalltype` bigint DEFAULT NULL,\n" +
	"  `MakerID` bigint DEFAULT NULL,\n  `HangBiaoShi` int DEFAULT NULL,\n  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func uploadAddTestModel() *auth.WAPAlbumBook {
	x := legacy.TextFromString
	return &auth.WAPAlbumBook{ID: 999, UserID: 1000, ClassID: 886, Title: x("title"), Author: x("author"),
		Ext: x("jpg"), Size: x("1"), Image: x("image"), File: x("file"), Content: x("content"), Replies: 2, Clicks: 3,
		Date: legacy.CLRDateTimeValue{Ticks: replyCivilTicks(2026, 11, 11) + 35000}, IsCheck: 4, IsHidden: 5,
		SmallType: 6, MakerID: 7, HangBiaoShi: 8}
}

func uploadAddTestValues() []driver.Value {
	return []driver.Value{int64(1000), int64(886), "title", "author", "jpg", "1", "image", "file", "content", int64(2), int64(3), "2026-11-11 00:00:00.003", int64(4), int64(5), int64(6), int64(7), int64(8)}
}

func uploadAddTestSession() []driver.Value {
	return []driver.Value{"STRICT_TRANS_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", int64(65536), int64(1), int64(1)}
}

func expectUploadAddTestSession(mock sqlmock.Sqlmock, values []driver.Value) {
	mock.ExpectQuery(regexp.QuoteMeta(albumUploadAddSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow(values...))
}

func expectUploadAddTestMetadata(mock sqlmock.Sqlmock, ddl, grant string, triggers int) {
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_album`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_album", ddl))
	if grant == "" {
		return
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW GRANTS")).WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow(grant)).RowsWillBeClosed()
	if triggers >= 0 {
		mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_album'")).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(triggers))
	}
}

func expectUploadAddTestGuard(mock sqlmock.Sqlmock) {
	expectUploadAddTestSession(mock, uploadAddTestSession())
	expectUploadAddTestMetadata(mock, uploadAddTestDDL, "GRANT TRIGGER ON `kelin`.`wap_album` TO `fixture`@`localhost`", 0)
}

func TestWAPAlbumUploadAddParameterOrderAndNulls(t *testing.T) {
	item := uploadAddTestModel()
	args, bytes, err := albumUploadAddParameters(item)
	want := make([]any, len(uploadAddTestValues()))
	for i, value := range uploadAddTestValues() {
		want[i] = value
	}
	if err != nil || !reflect.DeepEqual(args, want) || bytes != 4096+int64(len("titleauthorjpg1imagefilecontent"))*2+7*32 || strings.Contains(albumUploadInsertSQL, "`id`") || strings.Count(albumUploadInsertSQL, "?") != 17 {
		t.Fatal(args, bytes, err)
	}
	for _, null := range []bool{false, true} {
		item := uploadAddTestModel()
		item.Title, item.Author, item.Ext, item.Size, item.Image, item.File, item.Content = legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}, legacy.Text{}
		if null {
			item.Title, item.Author, item.Ext, item.Size, item.Image, item.File, item.Content = nil, nil, nil, nil, nil, nil, nil
		}
		args, _, err := albumUploadAddParameters(item)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range args[2:9] {
			if null && value != nil || !null && value != "" {
				t.Fatal("NULL merged with empty", null, args)
			}
		}
	}
	item.Title, item.Author, item.Content = legacy.TextFromString("\U0001f600'\x00"), legacy.TextFromString("a'b"), legacy.TextFromString("a\x00'b")
	args, _, err = albumUploadAddParameters(item)
	if err != nil || args[2] != "\U0001f600'\x00" || args[3] != "a'b" || args[8] != "a\x00'b" {
		t.Fatal("text rewritten", args, err)
	}
}

func TestWAPAlbumUploadAddProviderFailureOrder(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*auth.WAPAlbumBook)
		want string
	}{
		{"title", func(m *auth.WAPAlbumBook) {
			m.Title = legacy.TextFromString(strings.Repeat("x", 501))
			m.Date.Ticks = 0
		}, "parameter 2"},
		{"author-utf16", func(m *auth.WAPAlbumBook) { m.Author = legacy.TextFromString(strings.Repeat("\U0001f600", 26)) }, "parameter 3"},
		{"extension", func(m *auth.WAPAlbumBook) { m.Ext = legacy.TextFromString(strings.Repeat("x", 11)) }, "parameter 4"},
		{"size", func(m *auth.WAPAlbumBook) { m.Size = legacy.TextFromString(strings.Repeat("x", 51)) }, "parameter 5"},
		{"image-surrogate", func(m *auth.WAPAlbumBook) { m.Image = legacy.Text{0xd800}; m.Content = legacy.Text{0xdc00} }, "parameter 6"},
		{"file-surrogate", func(m *auth.WAPAlbumBook) { m.File = legacy.Text{0xdc00} }, "parameter 7"},
		{"content-surrogate", func(m *auth.WAPAlbumBook) { m.Content = legacy.Text{0xd800} }, "parameter 8"},
		{"check-before-hang-hidden", func(m *auth.WAPAlbumBook) {
			m.IsCheck = math.MaxInt16 + 1
			m.HangBiaoShi = math.MaxInt32 + 1
			m.IsHidden = math.MaxInt16 + 1
		}, "parameter 12"},
		{"hang-before-hidden", func(m *auth.WAPAlbumBook) { m.HangBiaoShi = math.MaxInt32 + 1; m.IsHidden = math.MaxInt16 + 1 }, "parameter 15"},
		{"hidden", func(m *auth.WAPAlbumBook) { m.IsHidden = math.MinInt16 - 1 }, "parameter 16"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := uploadAddTestModel()
			tc.edit(item)
			args, _, err := albumUploadAddParameters(item)
			ordinary := strings.HasPrefix(tc.want, "parameter 1")
			if args != nil || err == nil || !strings.Contains(err.Error(), tc.want) || ordinary && (!errors.Is(err, legacy.ErrCLROverflow) || errors.Is(err, auth.ErrWAPAlbumUploadPending)) || !ordinary && !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
				t.Fatal(args, err)
			}
		})
	}
	item := uploadAddTestModel()
	item.Date.Ticks, item.IsCheck = 0, math.MaxInt16+1
	var dateError *replyDateSqlTypeError
	if _, _, err := albumUploadAddParameters(item); !errors.As(err, &dateError) {
		t.Fatal("integer provider overtook DateTime", err)
	}
	item = uploadAddTestModel()
	item.UserID, item.ClassID, item.Replies, item.Clicks, item.SmallType, item.MakerID = math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64
	item.IsCheck, item.IsHidden, item.HangBiaoShi = math.MinInt16, math.MaxInt16, math.MinInt32
	if _, _, err := albumUploadAddParameters(item); err != nil {
		t.Fatal("valid full-width provider limits", err)
	}
}

func TestWAPAlbumUploadAddLargeNTEXTBelowPacket(t *testing.T) {
	text := strings.Repeat("x", (1<<20)+1)
	for _, tc := range []struct {
		name  string
		index int
		set   func(*auth.WAPAlbumBook, legacy.Text)
	}{
		{"image", 6, func(m *auth.WAPAlbumBook, v legacy.Text) { m.Image = v }},
		{"file", 7, func(m *auth.WAPAlbumBook, v legacy.Text) { m.File = v }},
		{"content", 8, func(m *auth.WAPAlbumBook, v legacy.Text) { m.Content = v }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			item := uploadAddTestModel()
			tc.set(item, legacy.TextFromString(text))
			args, bytes, err := albumUploadAddParameters(item)
			if err != nil || args[tc.index] != text || bytes >= 64<<20 {
				t.Fatal("NTEXT inherited another module's arbitrary limit", bytes, err)
			}
		})
	}
}

func TestWAPAlbumUploadAddDateTimeKeepsCivil300Hz(t *testing.T) {
	for _, tc := range []struct {
		name  string
		ticks int64
		want  string
	}{
		{"lower", replyCivilTicks(1753, 1, 1), "1753-01-01 00:00:00.000"},
		{"zero", replyCivilTicks(2026, 11, 11), "2026-11-11 00:00:00.000"},
		{"three", replyCivilTicks(2026, 11, 11) + 35000, "2026-11-11 00:00:00.003"},
		{"seven", replyCivilTicks(2026, 11, 11) + 70000, "2026-11-11 00:00:00.007"},
		{"not-small-minute", replyCivilTicks(2026, 11, 11) + 300000000, "2026-11-11 00:00:30.000"},
		{"day-carry", replyCivilTicks(2026, 11, 11) + replyCLRTicksPerDay - 1, "2026-11-12 00:00:00.000"},
		{"max", legacy.CLRDateTimeMaxTicks, "9999-12-31 23:59:59.997"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for kind := int32(0); kind <= 2; kind++ {
				item := uploadAddTestModel()
				item.Date = legacy.CLRDateTimeValue{Ticks: tc.ticks, Kind: kind}
				args, _, err := albumUploadAddParameters(item)
				if err != nil || args[11] != tc.want {
					t.Fatal(kind, args, err)
				}
			}
		})
	}
}

func TestWAPAlbumUploadAddOwnerAndOpenPriority(t *testing.T) {
	if _, err := (*WAPAlbumBookViewBLL)(nil).AddUpload(context.Background(), nil); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
	if _, err := (&WAPAlbumBookViewBLL{replies: true}).AddUpload(context.Background(), uploadAddTestModel()); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
		t.Fatal(err)
	}
	if _, err := (&WAPAlbumBookViewBLL{}).AddUpload(context.Background(), nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal(err)
	}
	item := uploadAddTestModel()
	item.Title = make(legacy.Text, 501)
	if _, err := (&WAPAlbumBookViewBLL{}).AddUpload(context.Background(), item); !errors.Is(err, auth.ErrWAPReferenceUserInfoPending) {
		t.Fatal("Open must precede provider conversion", err)
	}
}

func TestWAPAlbumUploadAddFullDDLWitness(t *testing.T) {
	if !albumUploadDDLProven(uploadAddTestDDL) || !albumUploadDDLProven(strings.Replace(uploadAddTestDDL, "ENGINE=InnoDB ", "ENGINE=InnoDB AUTO_INCREMENT=13 ", 1)) {
		t.Fatal("current witnessed declaration rejected")
	}
	for name, changed := range map[string]string{
		"table":              strings.Replace(uploadAddTestDDL, "`wap_album`", "`wap_albumre`", 1),
		"identity":           strings.Replace(uploadAddTestDDL, " NOT NULL AUTO_INCREMENT", " NOT NULL", 1),
		"precision":          strings.Replace(uploadAddTestDDL, "datetime(3)", "datetime", 1),
		"width":              strings.Replace(uploadAddTestDDL, "varchar(500)", "varchar(501)", 1),
		"nullable":           strings.Replace(uploadAddTestDDL, "`userid` bigint DEFAULT NULL", "`userid` bigint NOT NULL", 1),
		"default":            strings.Replace(uploadAddTestDDL, "DEFAULT '0'", "DEFAULT '1'", 1),
		"ischeck":            strings.Replace(uploadAddTestDDL, "`isCheck` smallint", "`isCheck` int", 1),
		"hidden":             strings.Replace(uploadAddTestDDL, "`ishidden` smallint", "`ishidden` bigint", 1),
		"key":                strings.Replace(uploadAddTestDDL, "PRIMARY KEY", "UNIQUE KEY `id`", 1),
		"extra-key":          strings.Replace(uploadAddTestDDL, "PRIMARY KEY (`id`)", "PRIMARY KEY (`id`),\n  KEY `book` (`book_classid`)", 1),
		"engine":             strings.Replace(uploadAddTestDDL, "InnoDB", "MyISAM", 1),
		"collation":          strings.ReplaceAll(uploadAddTestDDL, "utf8mb4_bin", "utf8mb4_general_ci"),
		"row-format":         strings.Replace(uploadAddTestDDL, "DYNAMIC", "COMPACT", 1),
		"counter-in-default": strings.Replace(uploadAddTestDDL, "DEFAULT '0'", "DEFAULT 'AUTO_INCREMENT=13'", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if changed == uploadAddTestDDL || albumUploadDDLProven(changed) {
				t.Fatal("different full DDL admitted")
			}
		})
	}
}

func TestWAPAlbumUploadAddSessionAndMetadataGuards(t *testing.T) {
	for _, tc := range []struct {
		name  string
		index int
		value driver.Value
	}{
		{"strict", 0, "NOT_STRICT_TRANS_TABLES"}, {"zone", 1, "+00:00"}, {"autocommit", 2, int64(0)},
		{"client", 3, "utf8mb3"}, {"connection", 4, "latin1"}, {"results", 5, "utf8mb3"},
		{"roles", 7, "writer"}, {"packet", 8, int64(4096)}, {"increment", 9, int64(2)}, {"offset", 10, int64(2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			values := uploadAddTestSession()
			values[tc.index] = tc.value
			expectUploadAddTestSession(mock, values)
			conn, err := connection.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if err := guardAlbumUploadAdd(context.Background(), conn, 4096); !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
				t.Fatal(err)
			}
		})
	}
	for _, tc := range []struct {
		name, ddl, grant string
		triggers         int
		allowed          bool
	}{
		{"valid", uploadAddTestDDL, "GRANT TRIGGER ON `kelin`.`wap_album` TO `fixture`@`localhost`", 0, true},
		{"changed-ddl", strings.Replace(uploadAddTestDDL, "datetime(3)", "datetime", 1), "", -1, false},
		{"no-visibility", uploadAddTestDDL, "GRANT INSERT ON `kelin`.`wap_album` TO `fixture`@`localhost`", -1, false},
		{"wrong-table", uploadAddTestDDL, "GRANT TRIGGER ON `kelin`.`wap_albumre` TO `fixture`@`localhost`", -1, false},
		{"trigger", uploadAddTestDDL, "GRANT TRIGGER ON `kelin`.`wap_album` TO `fixture`@`localhost`", 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			expectUploadAddTestSession(mock, uploadAddTestSession())
			expectUploadAddTestMetadata(mock, tc.ddl, tc.grant, tc.triggers)
			conn, err := connection.CommandDB.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			err = guardAlbumUploadAdd(context.Background(), conn, 4096)
			if tc.allowed && err != nil || !tc.allowed && !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPAlbumUploadAddIdentityAfterCommittedInsert(t *testing.T) {
	for _, tc := range []struct {
		name    string
		id      driver.Value
		want    int32
		wantErr error
	}{
		{"normal", int64(13), 13, nil}, {"max", int64(math.MaxInt32), math.MaxInt32, nil},
		{"min", int64(math.MinInt32), math.MinInt32, nil}, {"upper-overflow", int64(math.MaxInt32) + 1, 0, legacy.ErrCLROverflow},
		{"lower-overflow", int64(math.MinInt32) - 1, 0, legacy.ErrCLROverflow}, {"DBNull", nil, 0, auth.ErrWAPAlbumUploadPending},
		{"null-object", nil, 1, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			calls := 0
			runtime := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
				calls++
				if instance.String() != "saved-controller" {
					t.Fatal(instance)
				}
				return connection, nil
			}}
			owner, err := runtime.NewAlbumBookViewBLL(legacy.TextFromString("saved-controller"), false, true)
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) { t.Fatal("owner re-resolved"); return nil, nil }
			expectUploadAddTestGuard(mock)
			mock.ExpectExec(regexp.QuoteMeta(albumUploadInsertSQL)).WithArgs(uploadAddTestValues()...).WillReturnResult(sqlmock.NewResult(999, 0))
			rows := sqlmock.NewRows([]string{"identity"})
			if tc.name != "null-object" {
				rows.AddRow(tc.id)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(rows).RowsWillBeClosed()
			got, err := owner.AddUpload(context.Background(), uploadAddTestModel())
			if got != tc.want || !errors.Is(err, tc.wantErr) || calls != 1 {
				t.Fatal(got, err, calls)
			}
		})
	}
}

func TestWAPAlbumUploadAddFailuresStopWithoutRollback(t *testing.T) {
	for _, stage := range []string{"parameters", "guard", "insert", "identity"} {
		t.Run(stage, func(t *testing.T) {
			connection, mock := userVisitReadTestConnection(t)
			owner := &WAPAlbumBookViewBLL{connection: connection}
			item := uploadAddTestModel()
			failure := errors.New("injected " + stage)
			if stage == "parameters" {
				item.Ext = make(legacy.Text, 11)
			} else if stage == "guard" {
				mock.ExpectQuery(regexp.QuoteMeta(albumUploadAddSessionSQL)).WillReturnError(failure)
			} else {
				expectUploadAddTestGuard(mock)
				expect := mock.ExpectExec(regexp.QuoteMeta(albumUploadInsertSQL)).WithArgs(uploadAddTestValues()...)
				if stage == "insert" {
					expect.WillReturnError(failure)
				} else {
					expect.WillReturnResult(sqlmock.NewResult(999, 1))
					mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnError(failure)
				}
			}
			got, err := owner.AddUpload(context.Background(), item)
			if got != 0 || err == nil || (stage == "parameters" && !errors.Is(err, auth.ErrWAPAlbumUploadPending)) || (stage != "parameters" && !errors.Is(err, failure)) {
				t.Fatal(got, err)
			}
		})
	}
}
