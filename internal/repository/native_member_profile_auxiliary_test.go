package repository

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func nativeMemberProfileAuxiliaryTestSnapshot(t *testing.T, kind string, exists bool) NativeMemberProfileAuxiliarySnapshot {
	t.Helper()
	_, columns, err := nativeMemberProfileAuxiliaryLayout(kind)
	if err != nil {
		t.Fatal(err)
	}
	s := NativeMemberProfileAuxiliarySnapshot{owner: nativeMemberProfileTestSnapshot(t), kind: kind, exists: exists, cells: make([]sql.NullString, len(columns))}
	if exists {
		s.cells[0] = sql.NullString{String: "1001", Valid: true}
		if kind == "friends" {
			s.cells[1] = sql.NullString{String: "1000", Valid: true}
		}
	}
	return s
}

func nativeMemberProfileAuxiliaryTestInputs(kind string) map[string]legacy.Text {
	_, columns, _ := nativeMemberProfileAuxiliaryLayout(kind)
	inputs := map[string]legacy.Text{}
	for _, name := range columns {
		inputs[strings.ToLower(name)] = legacy.TextFromString("")
	}
	for _, name := range []string{"y", "m", "d"} {
		inputs[name] = legacy.TextFromString("")
	}
	return inputs
}

func TestNativeMemberProfileAuxiliaryConstructorRequiresExactCurrentSchema(t *testing.T) {
	owner := &NativeMemberProfileRepository{}
	good := NativeMemberProfileAuxiliarySchema{CardDDL: nativeMemberProfileCardDDL, FriendsDDL: nativeMemberProfileFriendsDDL}
	if _, err := NewNativeMemberProfileAuxiliaryRepository(nil, good); err == nil {
		t.Fatal("nil owner enabled auxiliary")
	}
	for _, changed := range []NativeMemberProfileAuxiliarySchema{{}, {CardDDL: good.CardDDL, FriendsDDL: strings.Replace(good.FriendsDDL, "UNIQUE KEY", "KEY", 1)}, {CardDDL: strings.Replace(good.CardDDL, "varchar(500)", "varchar(501)", 1), FriendsDDL: good.FriendsDDL}} {
		if _, err := NewNativeMemberProfileAuxiliaryRepository(owner, changed); err == nil {
			t.Fatal("unproven key/layout enabled auxiliary")
		}
	}
	if _, err := NewNativeMemberProfileAuxiliaryRepository(owner, good); err != nil {
		t.Fatal(err)
	}
	good.CardDDL, good.FriendsDDL = strings.ReplaceAll(good.CardDDL, "\n", "\r\n"), strings.ReplaceAll(good.FriendsDDL, "\n", "\r\n")
	if _, err := NewNativeMemberProfileAuxiliaryRepository(owner, good); err != nil {
		t.Fatal("metadata CRLF not accepted", err)
	}
}

func TestNativeMemberProfileCardOriginal16ParametersClockAndHangPreservation(t *testing.T) {
	for _, exists := range []bool{false, true} {
		s := nativeMemberProfileAuxiliaryTestSnapshot(t, "card", exists)
		if exists {
			s.cells[15] = sql.NullString{String: "42", Valid: true}
		}
		inputs := nativeMemberProfileAuxiliaryTestInputs("card")
		inputs["ishidden"] = legacy.TextFromString("invalid")
		inputs["ltd"] = legacy.TextFromString(strings.Repeat("c", 151))
		m, err := PlanNativeMemberProfileCard(s, inputs, time.Date(2026, 11, 17, 5, 0, 0, 123600000, time.UTC))
		if err != nil || m.cells[14].String != "2026-11-17 13:00:00.124" || m.cells[16].String != "0" || m.cells[15] != s.cells[15] || len(m.cells[1].String) != 151 {
			t.Fatal("original time, numeric fallback, DAL unsized text or extra preservation changed", err)
		}
		query, _, _, err := nativeMemberProfileAuxiliarySQL(s, m)
		if err != nil {
			t.Fatal(err)
		}
		if exists {
			if strings.Contains(strings.Split(query, " WHERE ")[0], "HangBiaoShi`=") {
				t.Fatal("card DAL began writing extra")
			}
		} else if strings.Contains(strings.Split(query, ") SELECT ")[0], "HangBiaoShi") {
			t.Fatal("card INSERT did not preserve actual NULL default")
		}
	}
}

func TestNativeMemberProfileCardNumericParsingAndMalformedInputs(t *testing.T) {
	s := nativeMemberProfileAuxiliaryTestSnapshot(t, "card", false)
	now := time.Now()
	for _, value := range []string{"1.5", "9223372036854775808", "-1", "-0", "  -0  "} {
		inputs := nativeMemberProfileAuxiliaryTestInputs("card")
		inputs["ishidden"] = legacy.TextFromString(value)
		mutation, err := PlanNativeMemberProfileCard(s, inputs, now)
		if err != nil || mutation.cells[16].String != "0" {
			t.Fatal("latest nonnumeric-to-zero branch changed", value, err)
		}
	}
	inputs := nativeMemberProfileAuxiliaryTestInputs("card")
	inputs["ltd"] = legacy.Text{0xD800}
	if _, err := PlanNativeMemberProfileCard(s, inputs, now); err == nil {
		t.Fatal("malformed text accepted")
	}
	if _, err := PlanNativeMemberProfileCard(s, nativeMemberProfileAuxiliaryTestInputs("card"), time.Time{}); err == nil {
		t.Fatal("missing server clock accepted")
	}
}

func TestNativeMemberProfileFriendsOriginal36ParametersTextBirthdayAndModelExtras(t *testing.T) {
	for _, exists := range []bool{false, true} {
		s := nativeMemberProfileAuxiliaryTestSnapshot(t, "friends", exists)
		inputs := nativeMemberProfileAuxiliaryTestInputs("friends")
		inputs["y"], inputs["m"], inputs["d"] = legacy.TextFromString("text-year"), legacy.TextFromString("99"), legacy.TextFromString("not-a-day")
		inputs["age"], inputs["sex"] = legacy.TextFromString("text-age"), legacy.TextFromString("text-sex")
		m, err := PlanNativeMemberProfileFriends(s, inputs)
		if err != nil || m.cells[9].String != "text-year-99-not-a-day" || m.cells[5].String != "text-age" || m.cells[4].String != "text-sex" || m.cells[33].Valid != exists || m.cells[34].String != "0" || m.cells[35].String != "0" {
			t.Fatal("invented date/numeric validation or lost original model defaults", err)
		}
		query, _, _, err := nativeMemberProfileAuxiliarySQL(s, m)
		if err != nil || !strings.Contains(query, "`bgimage`") || !strings.Contains(query, "`ding`") || !strings.Contains(query, "`HangBiaoShi`") {
			t.Fatal("latest DAL parameters omitted", err)
		}
	}
	s := nativeMemberProfileAuxiliaryTestSnapshot(t, "friends", true)
	s.cells[33] = sql.NullString{String: "bg.gif", Valid: true}
	s.cells[34] = sql.NullString{String: "9", Valid: true}
	s.cells[35] = sql.NullString{String: "8", Valid: true}
	m, err := PlanNativeMemberProfileFriends(s, nativeMemberProfileAuxiliaryTestInputs("friends"))
	if err != nil || !slices.Equal(m.cells[33:], s.cells[33:]) {
		t.Fatal("non-null model extras were not retained", err)
	}
}

func TestNativeMemberProfileAuxiliarySQLFullOwnerAndRawCASOrUniqueInsert(t *testing.T) {
	for _, kind := range []string{"card", "friends"} {
		for _, exists := range []bool{false, true} {
			s := nativeMemberProfileAuxiliaryTestSnapshot(t, kind, exists)
			inputs := nativeMemberProfileAuxiliaryTestInputs(kind)
			var m NativeMemberProfileAuxiliaryMutation
			var err error
			if kind == "card" {
				m, err = PlanNativeMemberProfileCard(s, inputs, time.Now())
			} else {
				m, err = PlanNativeMemberProfileFriends(s, inputs)
			}
			if err != nil {
				t.Fatal(err)
			}
			query, args, packet, err := nativeMemberProfileAuxiliarySQL(s, m)
			expectedCAS := len(s.owner.columns)
			if exists {
				expectedCAS += len(s.cells)
			}
			if err != nil || len(args) == 0 || packet <= 8192 || strings.Count(query, " <=> BINARY ?") != expectedCAS || !strings.Contains(query, "u.`siteid`=?") || !strings.Contains(query, "u.`LockUser`<>1") {
				t.Fatal("auxiliary omitted full owner/raw CAS", err)
			}
			if exists != strings.HasPrefix(query, "UPDATE ") || !exists && !strings.Contains(query, "NOT EXISTS") {
				t.Fatal("original add/update split lost")
			}
			for _, forbidden := range []string{"password`=", "SidTimeOut`=", "money`=", "managerlvl`="} {
				if strings.Contains(strings.Split(query, " WHERE ")[0], forbidden) {
					t.Fatal("auxiliary touched user state")
				}
			}
		}
	}
}

func TestNativeMemberProfileAuxiliaryValuesCannotLeakIdentityOrExtras(t *testing.T) {
	for _, kind := range []string{"card", "friends"} {
		s := nativeMemberProfileAuxiliaryTestSnapshot(t, kind, false)
		for _, name := range []string{"userid", "USERID", "HangBiaoShi", "HANGBIAOSHI", "bgimage", "ding", "password"} {
			if _, err := s.Value(name); err == nil {
				t.Fatal("forbidden auxiliary value escaped", kind, name)
			}
		}
		if _, err := s.Value("email"); err != nil {
			t.Fatal("public value rejected", err)
		}
	}
}

func nativeMemberProfileAuxiliaryGuardExpectation(mock sqlmock.Sqlmock, owner *NativeMemberProfileRepository, schema NativeMemberProfileAuxiliarySchema, kind string) {
	nativeBulkRepositoryGuard(mock, owner.schema.UserDDL)
	table, _, _ := nativeMemberProfileAuxiliaryLayout(kind)
	ddl := schema.CardDDL
	if kind == "friends" {
		ddl = schema.FriendsDDL
	}
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow(table, ddl))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE=?")).WithArgs(table).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM information_schema.REFERENTIAL_CONSTRAINTS WHERE (CONSTRAINT_SCHEMA=DATABASE() AND TABLE_NAME=?) OR (UNIQUE_CONSTRAINT_SCHEMA=DATABASE() AND REFERENCED_TABLE_NAME=?)")).WithArgs(table, table).WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(0))
}

func nativeMemberProfileAuxiliaryRowsExpectation(mock sqlmock.Sqlmock, s NativeMemberProfileAuxiliarySnapshot, cells []sql.NullString, exists bool) {
	table, columns, _ := nativeMemberProfileAuxiliaryLayout(s.kind)
	query := "SELECT " + nativeAdminDirectAccountProjection(columns) + " FROM `" + table + "` WHERE `userid`=?"
	args := []driver.Value{int64(1001)}
	if s.kind == "friends" {
		query += " AND `siteid`=?"
		args = append(args, int64(1000))
	}
	rows := sqlmock.NewRows(columns)
	if exists {
		v := make([]driver.Value, len(cells))
		for i, cell := range cells {
			if cell.Valid {
				v[i] = cell.String
			}
		}
		rows.AddRow(v...)
	}
	mock.ExpectQuery(regexp.QuoteMeta(query + " LIMIT 2")).WithArgs(args...).WillReturnRows(rows)
}

// Detached leaf mocks do not establish production command matched-row proof.
func TestNativeMemberProfileAuxiliaryLeaseBothAddAndUpdateFullReadback(t *testing.T) {
	for _, kind := range []string{"card", "friends"} {
		for _, exists := range []bool{false, true} {
			t.Run(kind+"/"+map[bool]string{true: "update", false: "add"}[exists], func(t *testing.T) {
				owner, mock, conn, user := nativeMemberProfileCommandFixture(t)
				schema := NativeMemberProfileAuxiliarySchema{CardDDL: nativeMemberProfileCardDDL, FriendsDDL: nativeMemberProfileFriendsDDL}
				r, err := NewNativeMemberProfileAuxiliaryRepository(owner, schema)
				if err != nil {
					t.Fatal(err)
				}
				s := nativeMemberProfileAuxiliaryTestSnapshot(t, kind, exists)
				s.owner = user
				inputs := nativeMemberProfileAuxiliaryTestInputs(kind)
				var m NativeMemberProfileAuxiliaryMutation
				if kind == "card" {
					m, err = PlanNativeMemberProfileCard(s, inputs, time.Now())
				} else {
					m, err = PlanNativeMemberProfileFriends(s, inputs)
				}
				if err != nil {
					t.Fatal(err)
				}
				query, args, _, err := nativeMemberProfileAuxiliarySQL(s, m)
				if err != nil {
					t.Fatal(err)
				}
				nativeMemberProfileAuxiliaryGuardExpectation(mock, owner, schema, kind)
				nativeBulkRepositorySnapshot(mock, owner.columns, 1000, 1001, user.cells)
				nativeMemberProfileAuxiliaryRowsExpectation(mock, s, s.cells, exists)
				mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...).WillReturnResult(sqlmock.NewResult(0, 1))
				nativeMemberProfileAuxiliaryRowsExpectation(mock, s, m.cells, true)
				nativeBulkRepositorySnapshot(mock, owner.columns, 1000, 1001, user.cells)
				nativeMemberProfileAuxiliaryGuardExpectation(mock, owner, schema, kind)
				receipt, err := r.writeAuxiliaryOnLease(context.Background(), conn, s, m)
				if err != nil || !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified || receipt.Affected != 1 || receipt.Kind != kind {
					t.Fatal("auxiliary receipt not exact", receipt, err)
				}
			})
		}
	}
}

func TestNativeMemberProfileAuxiliaryLeaseMissAndFailedReadbackStickyReceipt(t *testing.T) {
	for _, stage := range []string{"zero", "exec", "readback"} {
		t.Run(stage, func(t *testing.T) {
			owner, mock, conn, user := nativeMemberProfileCommandFixture(t)
			schema := NativeMemberProfileAuxiliarySchema{CardDDL: nativeMemberProfileCardDDL, FriendsDDL: nativeMemberProfileFriendsDDL}
			r, err := NewNativeMemberProfileAuxiliaryRepository(owner, schema)
			if err != nil {
				t.Fatal(err)
			}
			s := nativeMemberProfileAuxiliaryTestSnapshot(t, "card", true)
			s.owner = user
			m, err := PlanNativeMemberProfileCard(s, nativeMemberProfileAuxiliaryTestInputs("card"), time.Now())
			if err != nil {
				t.Fatal(err)
			}
			query, args, _, err := nativeMemberProfileAuxiliarySQL(s, m)
			if err != nil {
				t.Fatal(err)
			}
			nativeMemberProfileAuxiliaryGuardExpectation(mock, owner, schema, "card")
			nativeBulkRepositorySnapshot(mock, owner.columns, 1000, 1001, user.cells)
			nativeMemberProfileAuxiliaryRowsExpectation(mock, s, s.cells, true)
			exec := mock.ExpectExec(regexp.QuoteMeta(query)).WithArgs(nativeDirectAccountArgs(args)...)
			if stage == "zero" {
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			} else if stage == "exec" {
				exec.WillReturnError(errors.New("interrupted"))
			} else {
				exec.WillReturnResult(sqlmock.NewResult(0, 1))
				after := slices.Clone(m.cells)
				after[15] = sql.NullString{String: "unexpected-extra", Valid: true}
				nativeMemberProfileAuxiliaryRowsExpectation(mock, s, after, true)
			}
			receipt, err := r.writeAuxiliaryOnLease(context.Background(), conn, s, m)
			if err == nil || !receipt.Attempted || receipt.ReadBackVerified {
				t.Fatal("failed attempt called confirmed", receipt, err)
			}
			if stage == "zero" {
				if receipt.State != "not_matched" || receipt.Committed {
					t.Fatal("zero-match called committed")
				}
			} else if !errors.Is(err, ErrNativeMemberProfileUnconfirmed) {
				t.Fatal("uncertain attempt lost sticky failure", err)
			}
			if stage == "readback" && !receipt.Committed {
				t.Fatal("actual completed command evidence lost")
			}
		})
	}
}
