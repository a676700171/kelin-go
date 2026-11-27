package httpapp

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Controlled sqlmock DDL fixture matching the already witnessed Link shape;
// this is not a new source-database capture or native SQL acceptance.
const desktopSaveMockDDL = "CREATE TABLE `wap_link` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `userid` bigint DEFAULT '0',\n" +
	"  `book_classid` bigint DEFAULT NULL,\n" +
	"  `book_title` varchar(255) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_author` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_pub` varchar(1000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_content` varchar(2000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_re` bigint DEFAULT '0',\n" +
	"  `book_click` bigint DEFAULT '0',\n" +
	"  `book_date` datetime DEFAULT NULL,\n" +
	"  `book_good` int DEFAULT '0',\n" +
	"  `book_top` int DEFAULT '0',\n" +
	"  `ishidden` smallint DEFAULT '0',\n" +
	"  `last_time` datetime(3) DEFAULT NULL,\n" +
	"  `smalltype` bigint DEFAULT NULL,\n" +
	"  `MakerID` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `redirectURL` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_img` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `book_file` longtext COLLATE utf8mb4_bin,\n" +
	"  UNIQUE KEY `PK_wap_link` (`id`),\n" +
	"  KEY `PK_userid` (`userid`),\n" +
	"  KEY `PK_book_classid` (`book_classid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const desktopSaveModelQuery = "SELECT `id`,`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`last_time`,`smalltype`,`MakerID` AS `makerid`,`HangBiaoShi` FROM `wap_link` WHERE `id`=? LIMIT 1"
const desktopSaveInsertQuery = "INSERT INTO `wap_link` (`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`) VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)"
const desktopSaveUpdateQuery = "UPDATE `wap_link` SET `userid`=?,`book_classid`=?,`book_title`=?,`book_author`=?,`book_pub`=?,`book_content`=?,`book_re`=?,`book_click`=?,`book_date`=?,`book_good`=?,`book_top`=?,`ishidden`=?,`smalltype`=?,`makerid`=?,`HangBiaoShi`=? WHERE `id`=?"

func desktopSaveFixture(t *testing.T) (*LegacySiteRuntime, *basePageHTTP, *auth.LinkDesktopAddUserPageState, sqlmock.Sqlmock) {
	t.Helper()
	f, mock := basePageRuntimeFixture(t)
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8080/link/addUser.aspx?bookid=wrong", nil), WAPHomepageHTTPOptions{})
	p, state, unlock, err := f.newLinkDesktopAddUserHTTP(h.context)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(unlock)
	p.session.SetString("Cache:UserID", "1000")
	p.session.SetString("Cache:UserName", "current user")
	p.session.SetString("Cache:SiteId", "9000")
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return f, p, state, mock
}

func desktopSaveReadGuard(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),CURRENT_TIMESTAMP(6)").WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "clock"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", "2026-11-13 12:34:00.000000"))
	mock.ExpectQuery("SHOW CREATE TABLE `wap_link`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", desktopSaveMockDDL))
}

func desktopSaveRows() *sqlmock.Rows {
	return sqlmock.NewRows([]string{"id", "userid", "book_classid", "book_title", "book_author", "book_pub", "book_content", "book_re", "book_click", "book_date", "book_good", "book_top", "ishidden", "last_time", "smalltype", "makerid", "HangBiaoShi"})
}

func desktopSaveLoadRow(mock sqlmock.Sqlmock, id int64, title, pub, content string) {
	desktopSaveReadGuard(mock)
	mock.ExpectQuery(desktopSaveModelQuery).WithArgs(id).WillReturnRows(desktopSaveRows().AddRow(id, 2000, 42, title, "previous author", pub, content, 2, 3, "2026-11-13 12:34:00", 4, 5, -1, "2026-10-31 01:23:45.123", 6, 7, 8)).RowsWillBeClosed()
}

func desktopSaveWriteMetadata(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SHOW CREATE TABLE `wap_link`").WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", desktopSaveMockDDL))
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"Grants"}).AddRow("GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`"))
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='wap_link'").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
}

func desktopSaveInsertGuard(mock sqlmock.Sqlmock, id int64) {
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet,@@session.auto_increment_increment,@@session.auto_increment_offset").WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet", "increment", "offset"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 67108864, 1, 1))
	desktopSaveWriteMetadata(mock)
	mock.ExpectExec("SET SESSION information_schema_stats_expiry=0").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'").WillReturnRows(sqlmock.NewRows([]string{"allocator"}).AddRow(id))
}

func desktopSaveUpdateGuard(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE(),@@session.max_allowed_packet").WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "packet"}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "kelin", "NONE", 67108864))
	desktopSaveWriteMetadata(mock)
}

func desktopSaveControls(t *testing.T, title, url, category, text string) (linkDesktopAddUserSaveControls, *int) {
	t.Helper()
	x := legacy.TextFromString
	editor := auth.NewLinkDesktopFreeTextBoxControl(x("FreeTextBox1"))
	if err := editor.SetText(x(text)); err != nil {
		t.Fatal(err)
	}
	regexCalls := new(int)
	return linkDesktopAddUserSaveControls{
		Title: func() (*auth.LinkDesktopAddUserTextControl, error) {
			return &auth.LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) { return x(title), nil }}, nil
		},
		URL: func() (*auth.LinkDesktopAddUserTextControl, error) {
			return &auth.LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) { return x(url), nil }}, nil
		},
		Category: func() (*auth.LinkDesktopAddUserCategoryControl, error) {
			return &auth.LinkDesktopAddUserCategoryControl{SelectedValue: func() (legacy.Text, error) { return x(category), nil }}, nil
		},
		Editor: func() (*auth.LinkDesktopFreeTextBoxControl, error) { return editor, nil },
		EditorText: auth.LinkDesktopFreeTextBoxGetTextSteps{
			ServerVariable: func(key legacy.Text) (legacy.Text, error) {
				if key.String() == "HTTP_HOST" {
					return x("127.0.0.1:8080"), nil
				}
				return x("/link/addUser.aspx"), nil
			},
			QueryStringToString: func() (legacy.Text, error) { return x("bookid=wrong"), nil },
			DefaultProcessor: auth.LinkDesktopFreeTextBoxPostProcessorSteps{
				TraceWrite: func(legacy.Text, legacy.Text) error { return nil },
				// Every fixture text has no host URL: only the exact no-match
				// boundary is modeled, not arbitrary CLR Regex behavior.
				RegexReplace: func(input, pattern, replacement legacy.Text, options int32) (legacy.Text, error) {
					*regexCalls++
					if options != 1 {
						t.Fatal("original Regex options changed")
					}
					return input, nil
				},
			},
		},
	}, regexCalls
}

func TestLinkDesktopSaveBindingIncrementCLR2TextAndConvert(t *testing.T) {
	input := legacy.Text{0x200b, ' ', 'X', 0, 0xd800, 0xfeff}
	got, err := linkDesktopAddUserTrim(input)
	if err != nil || !reflect.DeepEqual(got, legacy.Text{'X', 0, 0xd800}) {
		t.Fatal("CLR2 Trim/UTF16 materialization changed", got, err)
	}
	got[0] = 'Y'
	if input[2] != 'X' {
		t.Fatal("trimmed mutable alias changed source")
	}
	for _, text := range []legacy.Text{{0x202f, 'X', 0x205f}, {}, {0x200b, 0xfeff}} {
		value, err := linkDesktopAddUserTrim(text)
		if err != nil || (len(text) > 0 && text[0] == 0x202f && !reflect.DeepEqual(value, text)) || (len(text) == 0 || text[0] == 0x200b) && (value == nil || len(value) != 0) {
			t.Fatal(value, err)
		}
	}
	if n, err := linkDesktopAddUserConvertToInt64(nil); n != 0 || err != nil {
		t.Fatal("Convert null must be zero", n, err)
	}
	if n, err := linkDesktopAddUserConvertToInt64(legacy.TextFromString(" \t-9223372036854775808\r\n\x00")); n != -1<<63 || err != nil {
		t.Fatal(n, err)
	}
	for _, value := range []struct{ text, kind string }{{"", "System.FormatException"}, {"9223372036854775808", "System.OverflowException"}} {
		_, err := linkDesktopAddUserConvertToInt64(legacy.TextFromString(value.text))
		var original *auth.LinkDesktopAddUserSaveException
		if !errors.As(err, &original) || original.TypeName != value.kind {
			t.Fatal("native catch classification lost", err)
		}
	}
}

func TestLinkDesktopSaveBindingIncrementFullExistingControls(t *testing.T) {
	f, p, state, mock := desktopSaveFixture(t)
	state.Statics.WriteBookID(legacy.TextFromString("7"))
	desktopSaveLoadRow(mock, 7, "stored title", "stored URL", "stored <b>raw</b>")
	fields := map[string]legacy.Text{}
	controls := auth.LinkDesktopAddUserPageControls{
		Title: func() (any, error) { return "title", nil }, URL: func() (any, error) { return "url", nil }, Editor: func() (any, error) { return "editor", nil }, Dropdown: func() (any, error) { return "dropdown", nil },
		SetText: func(control any, text legacy.Text) error { fields[control.(string)] = text; return nil },
		Items:   func(any) (any, error) { return "items", nil }, ItemCount: func(any) (int32, error) { return 2, nil },
		SetSelectedValue: func(_ any, text legacy.Text) error { fields["selected"] = text; return nil },
	}
	message, err := auth.LoadLinkDesktopAddUserExisting(state, f.linkDesktopAddUserExistingSteps(p, controls, nil))
	if err != nil || len(message) != 0 || fields["title"].String() != "stored title" || fields["url"].String() != "stored URL" || fields["editor"].String() != "stored <b>raw</b>" || fields["selected"].String() != "42" {
		t.Fatal("complete GetModel/control setters not wired", fields, message, err)
	}
}

func TestLinkDesktopSaveBindingIncrementAddDefaultsAndIgnoredIdentity(t *testing.T) {
	f, p, state, mock := desktopSaveFixture(t)
	controls, regexCalls := desktopSaveControls(t, "\u200b TITLE \ufeff", " http://target.test/ ", "12", "raw\u00a0\u00b7\r\n<b>content</b>")
	var shown legacy.Text
	controls.MessageBox = func(text legacy.Text) error { shown = text; return nil }
	desktopSaveInsertGuard(mock, 17)
	mock.ExpectExec(desktopSaveInsertQuery).WithArgs(int64(1000), int64(12), "TITLE", "current user", "http://target.test/", "raw\u00a0&#183;\r\n<b>content</b>", int64(0), int64(0), "2026-11-01 01:01:00", int64(0), int64(0), int64(0), int64(0), int64(0), int64(0)).WillReturnResult(sqlmock.NewResult(17, 1))
	mock.ExpectQuery("SELECT LAST_INSERT_ID()").WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(17))
	if err := auth.ClickLinkDesktopAddUserSave(&state.LinkDesktopAddUserSaveState, f.linkDesktopAddUserSaveSteps(p, controls)); err != nil {
		t.Fatal(err)
	}
	book, err := state.Statics.ReadBookID()
	if err != nil || book.String() != "" || shown.String() != "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01" || *regexCalls != 4 || p.http.ended {
		t.Fatal("identity/defaults/get_Text/event tail changed", book, shown, *regexCalls, err)
	}
}

func TestLinkDesktopSaveBindingIncrementUpdateRetainsLoadedFieldsAndOwner(t *testing.T) {
	f, p, state, mock := desktopSaveFixture(t)
	state.Statics.WriteBookID(legacy.TextFromString("7"))
	desktopSaveLoadRow(mock, 7, "old title", "old URL", "old content")
	db, decoy, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	resolve := f.WAPBLL.Resolve
	f.WAPBLL.Resolve = func(name legacy.Text) (*repository.WAPBLLConnection, error) {
		if name.String() == "decoy" {
			return &repository.WAPBLLConnection{CommandDB: db, Identity: name}, nil
		}
		return resolve(name)
	}
	controls, _ := desktopSaveControls(t, "new title", " \t", "", "edited <b>raw</b>")
	controls.Title = func() (*auth.LinkDesktopAddUserTextControl, error) {
		return &auth.LinkDesktopAddUserTextControl{Text: func() (legacy.Text, error) {
			_, err := f.WAPBLL.NewLinkBLL(legacy.TextFromString("decoy"))
			return legacy.TextFromString("new title"), err
		}}, nil
	}
	desktopSaveUpdateGuard(mock)
	mock.ExpectExec(desktopSaveUpdateQuery).WithArgs(int64(1000), int64(42), "new title", "current user", "old URL", "edited <b>raw</b>", int64(2), int64(3), "2026-11-01 01:01:00", int64(4), int64(5), int64(-1), int64(6), int64(7), int64(8), int64(7)).WillReturnResult(sqlmock.NewResult(0, 0))
	message, err := auth.SaveLinkDesktopAddUser(&state.LinkDesktopAddUserSaveState, f.linkDesktopAddUserSaveSteps(p, controls))
	if err != nil || message.String() != "\u6210\u529f\u4fdd\u5b58\u6570\u636e\uff01" || f.WAPBLL.LastLinkInstance().String() != "decoy" {
		t.Fatal("loaded16/zero-update/saved DAL changed", message, err)
	}
	if err := decoy.ExpectationsWereMet(); err != nil {
		t.Fatal("Update escaped to last global BLL instance", err)
	}
}

func TestLinkDesktopSaveBindingIncrementMissingModelStopsAtSetter(t *testing.T) {
	f, p, state, mock := desktopSaveFixture(t)
	state.Statics.WriteBookID(legacy.TextFromString("7"))
	desktopSaveReadGuard(mock)
	mock.ExpectQuery(desktopSaveModelQuery).WithArgs(int64(7)).WillReturnRows(desktopSaveRows())
	controls, regexCalls := desktopSaveControls(t, "title", "url", "12", "text")
	controls.ExceptionMessage = func(err error) (legacy.Text, error) {
		var original *auth.LinkDesktopAddUserSaveException
		if !errors.As(err, &original) || original.TypeName != "System.NullReferenceException" {
			t.Fatal(err)
		}
		return legacy.TextFromString("SOURCE native exception message marker"), nil
	}
	message, err := auth.SaveLinkDesktopAddUser(&state.LinkDesktopAddUserSaveState, f.linkDesktopAddUserSaveSteps(p, controls))
	if err != nil || message.String() != "SOURCE native exception message marker" || *regexCalls != 0 {
		t.Fatal("missing model was created/saved or error swallowed", message, err)
	}
}

func TestLinkDesktopSaveBindingIncrementBackAndMissingDependencies(t *testing.T) {
	f, p, state, _ := desktopSaveFixture(t)
	state.Statics.WriteClassID(legacy.TextFromString("42"))
	steps := f.linkDesktopAddUserSaveSteps(p, linkDesktopAddUserSaveControls{})
	if err := auth.ClickLinkDesktopAddUserBack(&state.LinkDesktopAddUserSaveState, steps); !errors.Is(err, ErrWAPHomepageResponseEnded) || p.http.context.Writer.Header().Get("Location") != "/link/userlist.aspx?classid=42" {
		t.Fatal("Back used request/selected class/SID instead of current type static", err, p.http.context.Writer.Header())
	}
	incomplete := f.linkDesktopAddUserSaveSteps(nil, linkDesktopAddUserSaveControls{})
	if _, err := incomplete.Response(); !errors.Is(err, auth.ErrLinkDesktopAddUserSavePending) {
		t.Fatal("nil transport manufactured a response", err)
	}
	model, err := incomplete.NewModel()
	if err != nil || !reflect.DeepEqual(model, &auth.WAPLinkModel{}) {
		t.Fatal("new model defaults changed", model, err)
	}
	if err := incomplete.SetModelText(model, "book_pub", nil); err != nil || model.(*auth.WAPLinkModel).Pub != nil {
		t.Fatal("null text changed", err)
	}
	var typedNil *auth.WAPLinkModel
	if _, err := linkDesktopAddUserModel(typedNil); err == nil {
		t.Fatal("typed null model became an initialized model")
	}
	if _, err := linkDesktopAddUserModel(sql.NullString{}); !errors.Is(err, auth.ErrLinkDesktopAddUserSavePending) {
		t.Fatal("unrelated provider object admitted", err)
	}
}
