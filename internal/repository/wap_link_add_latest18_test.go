package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkAddLatest18TestModel() *auth.WAPLinkModel {
	m := linkAddTestModel()
	m.RedirectURL = legacy.TextFromString("/link/book_list.html?siteid=1000")
	m.Image = legacy.TextFromString("upload/1000/logo.png")
	m.File = legacy.TextFromString("upload/1000/qr.png|upload/1000/other.png|")
	return m
}

func linkAddLatest18ExpectedArgs(m *auth.WAPLinkModel) []driver.Value {
	text := func(v legacy.Text) driver.Value {
		if v == nil {
			return nil
		}
		return v.String()
	}
	return []driver.Value{m.UserID, m.ClassID, text(m.Title), text(m.Author), text(m.Pub), text(m.Content), m.Re, m.Click,
		"2026-11-12 00:01:00", m.Good, m.Top, m.Hidden, m.SmallType, m.MakerID, m.HangBiaoShi, text(m.RedirectURL), text(m.Image), text(m.File)}
}

func linkAddLatest18TestPlan(t *testing.T, m *auth.WAPLinkModel) linkAddPlan {
	t.Helper()
	values, err := snapshotWAPLinkAddLatest18(m)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := planWAPLinkAddLatest18(values)
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func expectLinkAddLatest18Write(mock sqlmock.Sqlmock, m *auth.WAPLinkModel, id driver.Value) {
	mock.ExpectExec(regexp.QuoteMeta(linkAddLatest18InsertSQL)).WithArgs(linkAddLatest18ExpectedArgs(m)...).WillReturnResult(sqlmock.NewResult(999, 1))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(id))
}

func TestWAPLinkAddLatest18SnapshotAndExactSQL(t *testing.T) {
	m := linkAddLatest18TestModel()
	before := *m
	values, err := snapshotWAPLinkAddLatest18(m)
	if err != nil || len(values) != 18 {
		t.Fatal(values, err)
	}
	plan := linkAddLatest18TestPlan(t, m)
	want := linkAddLatest18ExpectedArgs(m)
	args := make([]any, len(want))
	for i, v := range want {
		args[i] = v
	}
	if !reflect.DeepEqual(plan.args, args) || !reflect.DeepEqual(*m, before) {
		t.Fatal(plan, m, before)
	}
	columns := "`userid`,`book_classid`,`book_title`,`book_author`,`book_pub`,`book_content`,`book_re`,`book_click`,`book_date`,`book_good`,`book_top`,`ishidden`,`smalltype`,`makerid`,`HangBiaoShi`,`redirectURL`,`book_img`,`book_file`"
	if !strings.Contains(linkAddLatest18InsertSQL, "("+columns+") VALUES (") || strings.Count(linkAddLatest18InsertSQL, "?") != 18 || strings.Contains(linkAddLatest18InsertSQL, "`id`") || strings.Contains(linkAddLatest18InsertSQL, "last_time") {
		t.Fatal(linkAddLatest18InsertSQL)
	}
	if strings.Count(linkAddInsertSQL, "?") != 15 || strings.Contains(linkAddInsertSQL, "redirectURL") || strings.Contains(linkAddInsertSQL, "book_img") || strings.Contains(linkAddInsertSQL, "book_file") {
		t.Fatal("legacy Add15 changed", linkAddInsertSQL)
	}
	// The boxed CLR strings are immutable values, not aliases into mutable Go
	// UTF16 backing arrays, and all property reads precede connection.Open.
	m.Title[0] = 'X'
	m.RedirectURL[0] = 'X'
	m.Image[0] = 'X'
	m.File[0] = 'X'
	m.UserID = 5
	after, err := planWAPLinkAddLatest18(values)
	if err != nil || !reflect.DeepEqual(after.args, args) {
		t.Fatal("snapshot changed after model mutation", after, err)
	}
}

func TestWAPLinkAddLatest18NullEmptyAndLongText(t *testing.T) {
	for _, null := range []bool{false, true} {
		t.Run(fmt.Sprint("null=", null), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			m := linkAddLatest18TestModel()
			fields := []*legacy.Text{&m.Title, &m.Author, &m.Pub, &m.Content, &m.RedirectURL, &m.Image, &m.File}
			for _, field := range fields {
				*field = legacy.Text{}
				if null {
					*field = nil
				}
			}
			expectLinkBLLGuard(mock, 731)
			expectLinkAddLatest18Write(mock, m, int64(731))
			id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m)
			if err != nil || id != 731 {
				t.Fatal(id, err)
			}
		})
	}
	m := linkAddLatest18TestModel()
	m.File = legacy.TextFromString(strings.Repeat("image.png|", 1000))
	plan := linkAddLatest18TestPlan(t, m)
	if plan.args[17] != m.File.String() || len(m.File) <= 4000 {
		t.Fatal("LONGTEXT silently capped or omitted", plan)
	}
}

func TestWAPLinkAddLatest18UTF16BoundsAndBindings(t *testing.T) {
	for _, tc := range []struct{ slot, limit int }{{2, 255}, {3, 50}, {4, 1000}, {5, 2000}, {15, 200}, {16, 200}, {17, 0}} {
		t.Run(fmt.Sprint("slot=", tc.slot), func(t *testing.T) {
			m := linkAddLatest18TestModel()
			fields := map[int]*legacy.Text{2: &m.Title, 3: &m.Author, 4: &m.Pub, 5: &m.Content, 15: &m.RedirectURL, 16: &m.Image, 17: &m.File}
			if tc.limit != 0 {
				*fields[tc.slot] = legacy.TextFromString(strings.Repeat("x", tc.limit-2) + "\U0001f600")
				_ = linkAddLatest18TestPlan(t, m)
				*fields[tc.slot] = append(*fields[tc.slot], 'x')
				values, _ := snapshotWAPLinkAddLatest18(m)
				if _, err := planWAPLinkAddLatest18(values); !errors.Is(err, auth.ErrWAPLinkPending) {
					t.Fatal("UTF16 boundary", tc, err)
				}
			}
			*fields[tc.slot] = legacy.Text{0xd800}
			values, _ := snapshotWAPLinkAddLatest18(m)
			if _, err := planWAPLinkAddLatest18(values); !errors.Is(err, auth.ErrWAPLinkPending) || !strings.Contains(err.Error(), fmt.Sprint("parameter", tc.slot)) {
				t.Fatal("unpaired UTF16 admitted", tc, err)
			}
		})
	}
	c, mock := userVisitReadTestConnection(t)
	m := linkAddLatest18TestModel()
	m.RedirectURL = legacy.TextFromString("/a?'\x00\u4e2d\U0001f600")
	m.Image = legacy.TextFromString("logo'\x00\U0001f600.png")
	m.File = legacy.TextFromString("one'\x00.png|\u4e2d\U0001f600.png|")
	expectLinkBLLGuard(mock, 731)
	expectLinkAddLatest18Write(mock, m, int64(731))
	if id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m); err != nil || id != 731 {
		t.Fatal(id, err)
	}
	for _, value := range []string{m.RedirectURL.String(), m.Image.String(), m.File.String()} {
		if strings.Contains(linkAddLatest18InsertSQL, value) {
			t.Fatal("text was interpolated into command")
		}
	}
}

func TestWAPLinkAddLatest18IntegerProviderWidths(t *testing.T) {
	for _, slot := range []int{9, 10, 11, 14} {
		t.Run(fmt.Sprint(slot), func(t *testing.T) {
			m := linkAddLatest18TestModel()
			fields := map[int]*int64{9: &m.Good, 10: &m.Top, 11: &m.Hidden, 14: &m.HangBiaoShi}
			min, max := int64(math.MinInt32), int64(math.MaxInt32)
			if slot == 11 {
				min, max = math.MinInt16, math.MaxInt16
			}
			for _, value := range []int64{min, max, min - 1, max + 1} {
				*fields[slot] = value
				values, _ := snapshotWAPLinkAddLatest18(m)
				_, err := planWAPLinkAddLatest18(values)
				if value >= min && value <= max && err != nil || (value < min || value > max) && !errors.Is(err, legacy.ErrCLROverflow) {
					t.Fatal(slot, value, err)
				}
			}
		})
	}
	m := linkAddLatest18TestModel()
	m.UserID, m.ClassID, m.Re, m.Click, m.SmallType, m.MakerID = math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64, math.MinInt64, math.MaxInt64
	_ = linkAddLatest18TestPlan(t, m)
}

func TestWAPLinkAddLatest18SmallDateTimeRounding(t *testing.T) {
	base := replyCivilTicks(2026, 11, 12) + 12*36000000000 + 34*600000000
	for _, tc := range []struct {
		ticks int64
		want  string
	}{{base + 299980000, "2026-11-12 12:34:00"}, {base + 299990000, "2026-11-12 12:35:00"}, {replyCivilTicks(2026, 11, 12) + 863999990000, "2026-11-13 00:00:00"}, {replyCivilTicks(1900, 1, 1), "1900-01-01 00:00:00"}} {
		m := linkAddLatest18TestModel()
		m.BookDate = legacy.CLRDateTimeValue{Ticks: tc.ticks, Kind: 2}
		plan := linkAddLatest18TestPlan(t, m)
		if plan.args[8] != tc.want {
			t.Fatal(tc, plan.args[8])
		}
	}
	for _, ticks := range []int64{replyCivilTicks(1800, 1, 1), replyCivilTicks(2079, 6, 7)} {
		m := linkAddLatest18TestModel()
		m.BookDate = legacy.CLRDateTimeValue{Ticks: ticks, Kind: 2}
		values, _ := snapshotWAPLinkAddLatest18(m)
		if _, err := planWAPLinkAddLatest18(values); !errors.Is(err, auth.ErrWAPLinkPending) || !strings.Contains(err.Error(), "SMALLDATETIME") {
			t.Fatal(ticks, err)
		}
	}
}

func TestWAPLinkAddLatest18OrderedProvidersBeforeDestination(t *testing.T) {
	m := linkAddLatest18TestModel()
	m.BookDate = legacy.CLRDateTimeValue{Ticks: replyCivilTicks(1800, 1, 1), Kind: 2}
	m.File = legacy.Text{0xd800}
	values, _ := snapshotWAPLinkAddLatest18(m)
	if _, err := planWAPLinkAddLatest18(values); err == nil || !strings.Contains(err.Error(), "parameter17") {
		t.Fatal("new provider must precede destination failure", err)
	}
	m.Good = math.MaxInt32 + 1
	values, _ = snapshotWAPLinkAddLatest18(m)
	if _, err := planWAPLinkAddLatest18(values); !errors.Is(err, legacy.ErrCLROverflow) || !strings.Contains(err.Error(), "parameter9") {
		t.Fatal("Int32 provider order", err)
	}
	m.BookDate.Ticks = replyCivilTicks(1700, 1, 1)
	values, _ = snapshotWAPLinkAddLatest18(m)
	var provider *replyDateSqlTypeError
	if _, err := planWAPLinkAddLatest18(values); !errors.As(err, &provider) || !strings.Contains(err.Error(), "parameter8") {
		t.Fatal("DateTime provider must precede later integers/text", err)
	}
	m.Good = 4
	m.File = legacy.Text{}
	m.BookDate.Ticks = replyCivilTicks(1800, 1, 1)
	values, _ = snapshotWAPLinkAddLatest18(m)
	if _, err := planWAPLinkAddLatest18(values); !errors.Is(err, auth.ErrWAPLinkPending) || !strings.Contains(err.Error(), "SMALLDATETIME") {
		t.Fatal("destination domain widened", err)
	}
}

func TestWAPLinkAddLatest18SavedPoolAndIdentityLease(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if instance.String() == "saved" {
			return c, nil
		}
		return decoy, nil
	}}
	b, err := r.NewLinkBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.NewLinkBLL(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	m := linkAddLatest18TestModel()
	before := *m
	expectLinkBLLGuard(mock, 731)
	expectLinkAddLatest18Write(mock, m, int64(731))
	id, err := b.AddLatest18(context.Background(), m)
	if err != nil || id != 731 || !reflect.DeepEqual(*m, before) || r.LastLinkInstance().String() != "later" {
		t.Fatal(id, err, m)
	}
	// The INSERT result carries 999; only SELECT LAST_INSERT_ID() supplies 731.
}

func TestWAPLinkAddLatest18NullAndOpenPrecedence(t *testing.T) {
	var nilBLL *WAPLinkBLL
	if _, err := nilBLL.AddLatest18(context.Background(), linkAddLatest18TestModel()); err != legacy.ErrCLRNullString {
		t.Fatal(err)
	}
	b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
	before := userVisitReadOpenCalls.Load()
	if _, err := b.AddLatest18(context.Background(), nil); err != legacy.ErrCLRNullString || userVisitReadOpenCalls.Load() != before {
		t.Fatal(err)
	}
	m := linkAddLatest18TestModel()
	m.BookDate.Ticks = 0
	m.Good = math.MaxInt32 + 1
	m.File = legacy.Text{0xd800}
	if _, err := b.AddLatest18(context.Background(), m); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
		t.Fatal(err)
	}
	if _, err := (&WAPLinkBLL{}).AddLatest18(context.Background(), m); !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(err)
	}
	c, _ := userVisitReadTestConnection(t)
	m = linkAddLatest18TestModel()
	m.Good = math.MaxInt32 + 1
	if _, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m); !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal(err)
	}
}

func TestWAPLinkAddLatest18SessionGuardsBeforeWrite(t *testing.T) {
	for _, index := range []int{0, 1, 2, 3, 4, 5, 7, 8, 9, 10} {
		t.Run(fmt.Sprint(index), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			values := linkBLLTestSession()
			switch index {
			case 0:
				values[index] = ""
			case 1:
				values[index] = "+00:00"
			case 3, 4, 5:
				values[index] = "latin1"
			case 7:
				values[index] = "active_role"
			default:
				values[index] = int64(0)
			}
			expectLinkBLLSession(mock, values)
			if _, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), linkAddLatest18TestModel()); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(index, err)
			}
		})
	}
}

func TestWAPLinkAddLatest18LongTextPacketEnvelope(t *testing.T) {
	m := linkAddLatest18TestModel()
	m.File = legacy.TextFromString(strings.Repeat("\u4e2d\U0001f600'\x00.png|", 1000))
	plan := linkAddLatest18TestPlan(t, m)
	want := int64(4096)
	for _, i := range []int{2, 3, 4, 5, 15, 16, 17} {
		want += int64(len(plan.args[i].(string)))*2 + 32
	}
	if plan.packetBytes != want {
		t.Fatal(plan.packetBytes, want)
	}
	for _, extra := range []int64{0, 1} {
		t.Run(fmt.Sprint("extra=", extra), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			session := linkBLLTestSession()
			session[8] = plan.packetBytes + extra
			expectLinkBLLSession(mock, session)
			if extra == 1 {
				expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
				expectLinkBLLAllocator(mock, 731)
				expectLinkAddLatest18Write(mock, m, int64(731))
			}
			id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m)
			if extra == 0 && !errors.Is(err, auth.ErrWAPLinkPending) || extra == 1 && (err != nil || id != 731) {
				t.Fatal(extra, id, err)
			}
		})
	}
}

func TestWAPLinkAddLatest18MetadataTriggerAndAllocatorGuards(t *testing.T) {
	for _, ddl := range []string{strings.Replace(linkAddDDL, "`book_img` varchar(200)", "`book_img` varchar(201)", 1), strings.Replace(linkAddDDL, "`book_file` longtext", "`book_file` text", 1)} {
		t.Run("ddl-"+fmt.Sprint(len(ddl)), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			expectLinkBLLSession(mock, linkBLLTestSession())
			expectLinkBLLMetadata(mock, ddl, "", -1)
			if _, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), linkAddLatest18TestModel()); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
				t.Fatal(err)
			}
		})
	}
	for _, trigger := range []int{-1, 1} {
		t.Run(fmt.Sprint("trigger=", trigger), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			expectLinkBLLSession(mock, linkBLLTestSession())
			grant := "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`"
			if trigger < 0 {
				grant = "GRANT SELECT ON `kelin`.`wap_link` TO `fixture`@`localhost`"
			}
			expectLinkBLLMetadata(mock, linkAddDDL, grant, trigger)
			if _, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), linkAddLatest18TestModel()); err == nil {
				t.Fatal("unqualified trigger visibility accepted")
			}
		})
	}
	for _, allocator := range []driver.Value{nil, int64(0), int64(-1), int64(math.MaxInt64)} {
		t.Run(fmt.Sprint("allocator=", allocator), func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			expectLinkBLLSession(mock, linkBLLTestSession())
			expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
			expectLinkBLLAllocator(mock, allocator)
			if _, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), linkAddLatest18TestModel()); !errors.Is(err, auth.ErrWAPLinkPending) {
				t.Fatal(allocator, err)
			}
		})
	}
}

func TestWAPLinkAddLatest18GuardDriverFailures(t *testing.T) {
	fault := errors.New("controlled AddLatest18 guard failure")
	for _, stage := range []string{"session", "metadata", "expiry", "allocator"} {
		t.Run(stage, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			if stage == "session" {
				mock.ExpectQuery(regexp.QuoteMeta(linkAddSessionSQL)).WillReturnError(fault)
			} else {
				expectLinkBLLSession(mock, linkBLLTestSession())
				if stage == "metadata" {
					mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).WillReturnError(fault)
				} else {
					expectLinkBLLMetadata(mock, linkAddDDL, "GRANT TRIGGER ON `kelin`.`wap_link` TO `fixture`@`localhost`", 0)
					e := mock.ExpectExec(regexp.QuoteMeta("SET SESSION information_schema_stats_expiry=0"))
					if stage == "expiry" {
						e.WillReturnError(fault)
					} else {
						e.WillReturnResult(sqlmock.NewResult(0, 0))
						mock.ExpectQuery(regexp.QuoteMeta("SELECT AUTO_INCREMENT FROM information_schema.TABLES WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='wap_link' AND TABLE_TYPE='BASE TABLE'")).WillReturnError(fault)
					}
				}
			}
			if id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), linkAddLatest18TestModel()); id != 0 || err != fault {
				t.Fatal(id, err)
			}
		})
	}
}

func TestWAPLinkAddLatest18IdentityNullNoRowAndInt32(t *testing.T) {
	for _, tc := range []struct {
		name              string
		value             driver.Value
		row               bool
		want              int32
		overflow, pending bool
	}{
		{"no-row", nil, false, 1, false, false}, {"dbnull", nil, true, 0, false, true}, {"min", int64(math.MinInt32), true, math.MinInt32, false, false}, {"max", int64(math.MaxInt32), true, math.MaxInt32, false, false}, {"zero", int64(0), true, 0, false, false}, {"overflow", int64(math.MaxInt32) + 1, true, 0, true, false}, {"underflow", int64(math.MinInt32) - 1, true, 0, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			conn, mock := linkAddTestConnection(t)
			m := linkAddLatest18TestModel()
			plan := linkAddLatest18TestPlan(t, m)
			mock.ExpectExec(regexp.QuoteMeta(linkAddLatest18InsertSQL)).WithArgs(linkAddLatest18ExpectedArgs(m)...).WillReturnResult(sqlmock.NewResult(999, 1))
			rows := sqlmock.NewRows([]string{"identity"})
			if tc.row {
				rows.AddRow(tc.value)
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()")).WillReturnRows(rows)
			id, err := executeWAPLinkAddLatest18(context.Background(), conn, plan)
			if id != tc.want || tc.overflow && !errors.Is(err, legacy.ErrCLROverflow) || tc.pending && !errors.Is(err, auth.ErrWAPLinkPending) || !tc.overflow && !tc.pending && err != nil {
				t.Fatal(tc, id, err)
			}
		})
	}
}

func TestWAPLinkAddLatest18ExecutionFailureDoesNotRollbackCommittedPrefix(t *testing.T) {
	fault := errors.New("controlled latest Add execution failure")
	for _, stage := range []string{"insert", "identity-query", "identity-scan", "unused-result"} {
		t.Run(stage, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			m := linkAddLatest18TestModel()
			expectLinkBLLGuard(mock, 731)
			e := mock.ExpectExec(regexp.QuoteMeta(linkAddLatest18InsertSQL)).WithArgs(linkAddLatest18ExpectedArgs(m)...)
			if stage == "insert" {
				e.WillReturnError(fault)
			} else {
				if stage == "unused-result" {
					e.WillReturnResult(sqlmock.NewErrorResult(fault))
				} else {
					e.WillReturnResult(sqlmock.NewResult(999, 1))
				}
				q := mock.ExpectQuery(regexp.QuoteMeta("SELECT LAST_INSERT_ID()"))
				switch stage {
				case "identity-query":
					q.WillReturnError(fault)
				case "identity-scan":
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow("not-an-integer"))
				default:
					q.WillReturnRows(sqlmock.NewRows([]string{"identity"}).AddRow(int64(731)))
				}
			}
			id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m)
			if stage == "unused-result" {
				if err != nil || id != 731 {
					t.Fatal(id, err)
				}
			} else if id != 0 || err == nil || stage != "identity-scan" && err != fault {
				t.Fatal(id, err)
			}
			// No Begin/Commit/Rollback/DELETE or retry expectations: every call is
			// ordered on the original command lease, and INSERT failure stops here.
		})
	}
}

func TestWAPLinkAddLatest18BLLIdentityOverflowKeepsAutocommitPrefix(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	m := linkAddLatest18TestModel()
	expectLinkBLLGuard(mock, math.MaxInt32+1)
	expectLinkAddLatest18Write(mock, m, int64(math.MaxInt32)+1)
	if id, err := (&WAPLinkBLL{connection: c}).AddLatest18(context.Background(), m); id != 0 || !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal(id, err)
	}
}

func TestWAPLinkAddLatest18RejectsMissingOrWrongTypedPlans(t *testing.T) {
	if _, err := snapshotWAPLinkAddLatest18(nil); err != legacy.ErrCLRNullString {
		t.Fatal(err)
	}
	if _, err := executeWAPLinkAddLatest18(context.Background(), nil, linkAddPlan{}); err != legacy.ErrCLRNullString {
		t.Fatal(err)
	}
	for _, n := range []int{0, 15, 17, 19} {
		conn, _ := linkAddTestConnection(t)
		if _, err := executeWAPLinkAddLatest18(context.Background(), conn, linkAddPlan{args: make([]any, n)}); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(n, err)
		}
	}
	values, _ := snapshotWAPLinkAddLatest18(linkAddLatest18TestModel())
	for _, slot := range []int{0, 2, 8, 17} {
		v := values
		v[slot] = nil
		if _, err := planWAPLinkAddLatest18(v); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(slot, err)
		}
	}
	for _, slot := range []int{0, 2, 8} {
		v := values
		if slot == 2 || slot == 8 {
			v[slot] = int64(1)
		} else {
			v[slot] = legacy.TextFromString("1")
		}
		if _, err := planWAPLinkAddLatest18(v); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(slot, err)
		}
	}
	if !slices.Equal(values[17].(legacy.Text), linkAddLatest18TestModel().File) {
		t.Fatal("rejected plans mutated source snapshot")
	}
}
