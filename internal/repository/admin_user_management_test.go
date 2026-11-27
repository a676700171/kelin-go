package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAdminUserManagementSearchSiteRoleAndApprovalState(t *testing.T) {
	id, days := int64(72), int64(3)
	where, args, err := adminUserSearchSQL(AdminUserSearch{SiteID: 7, Role: "03", State: "1", UserID: &id, ExpiredDays: &days, Username: "name", Nickname: "nick"}, nil)
	if err != nil || where != "1=1 AND u.siteid=? AND u.managerlvl=? AND u.siteid=? AND u.LockUser=? AND u.userid=? AND (u.username=? OR u.username=?) AND u.nickname LIKE ? AND DATEDIFF(CURRENT_DATE,u.endTime)=?" || !reflect.DeepEqual(args, []any{int64(7), "03", int64(7), "1", id, "name", "7name", "%nick%", days}) {
		t.Fatalf("where=%s args=%v err=%v", where, args, err)
	}
	where, args, err = adminUserSearchSQL(AdminUserSearch{SiteID: 7, Super: true, Role: "00_01"}, nil)
	if err != nil || strings.Contains(where, "siteid") || len(args) != 0 {
		t.Fatalf("super scope differs: %s %v %v", where, args, err)
	}
	where, args, err = adminUserSearchSQL(AdminUserSearch{SiteID: 7, Super: true, Role: "classadmin"}, []int64{72, 73})
	if err != nil || !strings.Contains(where, "u.userid IN (?,?)") || !reflect.DeepEqual(args, []any{int64(7), int64(72), int64(73)}) {
		t.Fatalf("class managers: %s %v %v", where, args, err)
	}
	if _, _, err = adminUserSearchSQL(AdminUserSearch{Role: "invented"}, nil); !errors.Is(err, ErrAdminUserManagementPending) {
		t.Fatal(err)
	}
}

func TestAdminUserManagementLocksSetStateWithSuperAndSitePredicates(t *testing.T) {
	for _, super := range []bool{false, true} {
		for _, locked := range []bool{false, true} {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			users := Users{DB: db, Timeout: time.Second}
			state := int64(0)
			if locked {
				state = 1
			}
			predicate := "userid=?"
			if !super {
				predicate += " AND siteid=?"
				mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET LockUser=? WHERE "+predicate)).WithArgs(state, int64(72), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery(regexp.QuoteMeta("SELECT LockUser FROM `user` WHERE "+predicate)).WithArgs(int64(72), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(state))
			} else {
				mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET LockUser=? WHERE "+predicate)+"$").WithArgs(state, int64(72)).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectQuery(regexp.QuoteMeta("SELECT LockUser FROM `user` WHERE "+predicate) + "$").WithArgs(int64(72)).WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(state))
			}
			result, err := users.SetAdminManagedUserLocks(context.Background(), "72", 7, super, locked)
			if err != nil || result.FailedIndex != -1 || result.Unconfirmed || !reflect.DeepEqual(result.Entries, []AdminUserLockResult{{UserID: 72, Matched: true}}) {
				t.Fatalf("super=%v locked=%v result=%+v err=%v", super, locked, result, err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
			db.Close()
		}
	}
}

func TestAdminUserManagementNewContactSearchIsParameterized(t *testing.T) {
	where, args, err := adminUserSearchSQL(AdminUserSearch{SiteID: 7, Email: "x'@mail", Mobile: "13800138000", QQ: "12%_3"}, nil)
	if err != nil || where != "1=1 AND u.siteid=? AND u.email=? AND u.mobile=? AND u.aihao LIKE ?" || !reflect.DeepEqual(args, []any{int64(7), "x'@mail", "13800138000", "%12%_3"}) {
		t.Fatalf("where=%s args=%v err=%v", where, args, err)
	}
	if strings.Contains(where, "13800138000") || strings.Contains(where, "x'") {
		t.Fatal("contact input was interpolated as SQL")
	}
}

func TestAdminUserManagementLockBatchPreservesOrderAndStopsWithPartialState(t *testing.T) {
	for _, tc := range []struct {
		name, selected, failure string
		unconfirmed             bool
	}{
		{"parse second after first", "72,bad,74", "parse", false},
		{"empty second after first", "72,,74", "parse", false},
		{"overflow second after first", "72,9223372036854775808,74", "parse", false},
		{"exec second after first", "72,73,74", "exec", true},
		{"readback second after first", "72,73,74", "read", true},
		{"wrong state second after first", "72,73,74", "state", true},
		{"duplicate row second after first", "72,73,74", "duplicate", true},
		{"changed row disappeared", "72,73,74", "missing", true},
		{"unexpected affected count", "72,73,74", "affected", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			update := regexp.QuoteMeta("UPDATE `user` SET LockUser=? WHERE userid=? AND siteid=?")
			read := regexp.QuoteMeta("SELECT LockUser FROM `user` WHERE userid=? AND siteid=?")
			mock.ExpectExec(update).WithArgs(int64(1), int64(72), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectQuery(read).WithArgs(int64(72), int64(7)).WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(1))
			if tc.failure != "parse" {
				write := mock.ExpectExec(update).WithArgs(int64(1), int64(73), int64(7))
				if tc.failure == "exec" {
					write.WillReturnError(errors.New("write failed"))
				} else if tc.failure == "affected" {
					write.WillReturnResult(sqlmock.NewResult(0, 2))
				} else {
					write.WillReturnResult(sqlmock.NewResult(0, 1))
					query := mock.ExpectQuery(read).WithArgs(int64(73), int64(7))
					switch tc.failure {
					case "read":
						query.WillReturnError(errors.New("read failed"))
					case "state":
						query.WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(0))
					case "duplicate":
						query.WillReturnRows(sqlmock.NewRows([]string{"LockUser"}).AddRow(1).AddRow(1))
					case "missing":
						query.WillReturnRows(sqlmock.NewRows([]string{"LockUser"}))
					}
				}
			}
			result, err := (Users{DB: db, Timeout: time.Second}).SetAdminManagedUserLocks(context.Background(), tc.selected, 7, false, true)
			if err == nil || result.FailedIndex != 1 || result.Unconfirmed != tc.unconfirmed || !reflect.DeepEqual(result.Entries, []AdminUserLockResult{{UserID: 72, Matched: true}}) {
				t.Fatalf("result=%+v err=%v", result, err)
			}
			if tc.unconfirmed && !errors.Is(err, ErrAdminUserLockUnconfirmed) || !tc.unconfirmed && !errors.Is(err, ErrAdminUserLockInput) {
				t.Fatalf("wrong error classification: %v", err)
			}
			if err = mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAdminUserManagementLockNoMatchAndRepeatedStateAreNotToggles(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	update := regexp.QuoteMeta("UPDATE `user` SET LockUser=? WHERE userid=? AND siteid=?")
	read := regexp.QuoteMeta("SELECT LockUser FROM `user` WHERE userid=? AND siteid=?")
	for _, id := range []int64{82, 72, 72} {
		mock.ExpectExec(update).WithArgs(int64(0), id, int64(7)).WillReturnResult(sqlmock.NewResult(0, 0))
		rows := sqlmock.NewRows([]string{"LockUser"})
		if id == 72 {
			rows.AddRow(0)
		}
		mock.ExpectQuery(read).WithArgs(id, int64(7)).WillReturnRows(rows)
	}
	result, err := (Users{DB: db, Timeout: time.Second}).SetAdminManagedUserLocks(context.Background(), "82, +00072 ,72", 7, false, false)
	want := []AdminUserLockResult{{UserID: 82}, {UserID: 72, Matched: true}, {UserID: 72, Matched: true}}
	if err != nil || result.FailedIndex != -1 || !reflect.DeepEqual(result.Entries, want) {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserManagementUpdateWhitelistAndUnchangedPassword(t *testing.T) {
	q, args, err := adminUserUpdateSQL(72, map[string]any{"nickname": "new", "LockUser": int64(0)})
	if err != nil || q != "UPDATE `user` SET `nickname`=?,`LockUser`=? WHERE userid=?" || !reflect.DeepEqual(args, []any{"new", int64(0), int64(72)}) {
		t.Fatalf("%s %v %v", q, args, err)
	}
	for _, field := range []string{"username", "money", "RMB", "siteid", "password,LockUser"} {
		if _, _, err = adminUserUpdateSQL(72, map[string]any{field: "bad"}); !errors.Is(err, ErrAdminUserManagementPending) {
			t.Fatalf("accepted %s", field)
		}
	}
	if strings.Contains(q, "password") {
		t.Fatal("omitted password was rewritten")
	}
}

func TestAdminUserManagementListClampsPageAndUsesNativeDateAndCount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := Users{DB: db, Timeout: time.Second}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM `user` u WHERE 1=1 AND u.siteid=? AND u.LockUser=?")).WithArgs(int64(7), "1").WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	q := "SELECT " + strings.Join(adminUserListColumns, ",") + " FROM `user` u WHERE 1=1 AND u.siteid=? AND u.LockUser=? ORDER BY `userid` DESC LIMIT ? OFFSET ?"
	mock.ExpectQuery(regexp.QuoteMeta(q)).WithArgs(int64(7), "1", 15, int64(0)).WillReturnRows(sqlmock.NewRows(adminUserListColumns).AddRow(72, 7, "u", "n", "02", 1, 1, "0.00", 0, 0, "", "2026-11-15 00:00:00", 0, 0, "2026-12-01 00:00:00"))
	rows, total, page, err := users.AdminManagedUsers(context.Background(), AdminUserSearch{SiteID: 7, State: "1", Page: 999, PageSize: 15})
	if err != nil || total != 1 || page != 1 || len(rows) != 1 || rows[0].UserID != 72 {
		t.Fatalf("total=%d page=%d rows=%d err=%v", total, page, len(rows), err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserManagementExistingCardPreservesHiddenAndClock(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := Users{DB: db, Timeout: time.Second}
	now := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*) FROM wap_card WHERE userid=?")).WithArgs(int64(72)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectExec("UPDATE wap_card SET").WithArgs("", "new", "", "", "", "", "", "", "", "", "", "", "", now, "1", int64(72)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err = users.SaveAdminManagedUserCard(context.Background(), 72, map[string]string{"realname": "new", "ishidden": "1"}, now); err != nil {
		t.Fatal(err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminUserManagementExpiryUpdateRetainsBothIdentityPredicates(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	users := Users{DB: db, Timeout: time.Second}
	expiry := time.Date(2026, 11, 15, 0, 0, 0, 0, time.FixedZone("Shanghai", 8*60*60))
	mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET endTime=? WHERE userid=? AND siteid=?")).WithArgs(expiry, int64(72), int64(7)).WillReturnResult(sqlmock.NewResult(0, 1))
	if err = users.UpdateAdminManagedUserEndTime(context.Background(), 7, 72, expiry); err != nil {
		t.Fatal(err)
	}
	if err = mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
