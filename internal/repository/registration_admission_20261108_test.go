package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

const registrationAdmissionReadonlySQL20261108 = "SELECT @@session.transaction_read_only,@@global.read_only,@@global.super_read_only"
const registrationAdmissionUpdateSessionSQL20261108 = "SELECT @@session.sql_mode,@@session.time_zone,@@session.autocommit,@@session.character_set_client,@@session.character_set_connection,@@session.character_set_results,DATABASE(),CURRENT_ROLE()"
const registrationAdmissionRewardSQL20261108 = "UPDATE `user` SET `money`=CAST(`money` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)),`expR`=CAST(`expR` AS DECIMAL(38,0))+CAST(? AS DECIMAL(38,0)) WHERE `userid`=CAST(? AS DECIMAL(38,0))"
const registrationAdmissionInviteLockSQL20261108 = "SELECT id,siteid,regcode FROM user_regcode FORCE INDEX (PRIMARY) ORDER BY id FOR UPDATE"

func registrationAdmissionInviteDDL20261108(t *testing.T) string {
	t.Helper()
	// XML.InnerText from profile.xml82E067AEFA050B0E55BB8E379013B5E17A610EB138E14BA8941885CEEDF5E0D4.
	// The checked-in text adds one LF; it is not a packet-byte capture.
	raw, err := os.ReadFile("testdata/registration_invite_show_create_20261108.sql")
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%X", sha256.Sum256(raw)); got != "E015AB9E2FD8162328F092487ADD14F1E701930E69A2D9DBAA2D28E3F59796AB" {
		t.Fatal("captured invitation fixture bytes changed", got)
	}
	return strings.TrimSuffix(string(raw), "\n")
}

func registrationAdmissionExpectWritable20261108(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(registrationAdmissionReadonlySQL20261108).WithoutArgs().
		WillReturnRows(sqlmock.NewRows([]string{"transaction", "server", "super"}).AddRow(0, 0, 0)).RowsWillBeClosed()
}

func registrationAdmissionExpectUpdate20261108(t *testing.T, mock sqlmock.Sqlmock, table, ddl, grant string, triggers int, last int) {
	t.Helper()
	registrationAdmissionExpectWritable20261108(mock)
	if last == 0 {
		return
	}
	mock.ExpectQuery(registrationAdmissionUpdateSessionSQL20261108).WithoutArgs().
		WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "autocommit", "client", "connection", "results", "catalog", "roles"}).
			AddRow("STRICT_ALL_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE")).RowsWillBeClosed()
	if last == 1 {
		return
	}
	mock.ExpectQuery("SHOW CREATE TABLE `" + table + "`").WithoutArgs().
		WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, ddl)).RowsWillBeClosed()
	if last == 2 {
		return
	}
	mock.ExpectQuery("SHOW GRANTS").WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"grant"}).AddRow(grant)).RowsWillBeClosed()
	if last == 3 {
		return
	}
	mock.ExpectQuery("SELECT COUNT(*) FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA=DATABASE() AND EVENT_OBJECT_TABLE='" + table + "'").WithoutArgs().
		WillReturnRows(sqlmock.NewRows([]string{"triggers"}).AddRow(triggers)).RowsWillBeClosed()
}

func registrationAdmissionGrant20261108(table string) string {
	return "GRANT SELECT, UPDATE, TRIGGER ON `owned`.`" + table + "` TO `fixture`@`localhost`"
}

func TestRegistrationAdmissionSelectedCapabilities20261108(t *testing.T) {
	if _, err := registrationNameResource(); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"user-only", "welcome", "reward", "invite", "all", "late-payload"} {
		conn, mock := registrationProfileConnection20261108(t)
		in, site := registrationSequenceFixture20261108()
		welcome := name == "welcome" || name == "all" || name == "late-payload"
		reward := name == "reward" || name == "all" || name == "late-payload"
		in.InviteMode = name == "invite" || name == "all" || name == "late-payload"
		if !welcome {
			site.MailServer = " "
		}
		if !reward {
			in.ReferrerID = nil
		}
		if name == "late-payload" {
			// Each selected capability is inspected using neutral shapes, not these late literals.
			site.MailServer, site.Nickname, in.RegCode = "unclosed'", strings.Repeat("x", 51), "unclosed'"
			literal := "42\x00"
			in.ReferrerLiteral = &literal
			if _, err := registrationReferrerIntegerLiteral(literal); !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatal("late referrer fixture no longer requires rejection", err)
			}
		}
		registrationAdmissionExpectWritable20261108(mock)
		registrationProfileExpectGuard20261108(t, mock, "user", registrationProfileFixture20261108(t, "user"), 7)
		mock.ExpectQuery("SELECT DATABASE()").WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("owned")).RowsWillBeClosed()
		mock.ExpectQuery("SHOW GRANTS").WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"grant"}).
			AddRow("GRANT SELECT, INSERT, UPDATE, TRIGGER ON `owned`.`user` TO `fixture`@`localhost`")).RowsWillBeClosed()
		if welcome || reward {
			registrationProfileExpectGuard20261108(t, mock, "wap_message", registrationProfileFixture20261108(t, "wap_message"), 7)
		}
		if reward {
			registrationProfileExpectGuard20261108(t, mock, "wap_friends", registrationProfileFixture20261108(t, "wap_friends"), 7)
		}
		if in.InviteMode {
			registrationAdmissionExpectUpdate20261108(t, mock, "user_regcode", registrationAdmissionInviteDDL20261108(t), registrationAdmissionGrant20261108("user_regcode"), 0, 4)
		}
		if err := guardRegistrationSQLSequence(context.Background(), conn, in, *site); err != nil {
			t.Fatalf("selected capability preflight %s: %v", name, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(name, err)
		}
	}
	conn, mock := registrationProfileConnection20261108(t)
	in, site := registrationSequenceFixture20261108()
	in.ReferrerID, in.InviteMode, site.MailServer = nil, false, ""
	stop := errors.New("admission sentinel")
	callbacks := registrationSQLContinuations{Admit: func(context.Context, *sql.Conn, RegistrationInput, auth.SiteInfo) error { return stop }}
	if id, err := executeRegistrationSQLSequence(context.Background(), conn, in, site, callbacks); id != 0 || !errors.Is(err, stop) {
		t.Fatalf("rejected admission advanced: id=%d err=%v", id, err)
	}
	if id, err := (Users{DB: nil}).RegisterManualAdmitted(context.Background(), in, site); id != 0 || !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("unqualified pool was admitted", id, err)
	}
	if id, err := (Users{}).RegisterManualAdmitted(context.Background(), in, nil); id != 0 || !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("nil site was admitted", id, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal("admission sentinel emitted SQL", err)
	}
	conn, mock = registrationProfileConnection20261108(t)
	in, site = registrationSequenceFixture20261108()
	registrationAdmissionExpectWritable20261108(mock)
	registrationProfileExpectGuard20261108(t, mock, "user", registrationProfileFixture20261108(t, "user"), 7)
	mock.ExpectQuery("SELECT DATABASE()").WillReturnRows(sqlmock.NewRows([]string{"catalog"}).AddRow("owned")).RowsWillBeClosed()
	mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).
		AddRow("GRANT SELECT, INSERT, TRIGGER ON `owned`.`user` TO `fixture`@`localhost`")).RowsWillBeClosed()
	if err := guardRegistrationSQLSequence(context.Background(), conn, in, *site); !errors.Is(err, ErrRegistrationWritePending) {
		t.Fatal("missing selected reward UPDATE capability was admitted", err)
	}
}

func TestRegistrationAdmissionPrivilegesAndWritableSession20261108(t *testing.T) {
	if !reflect.DeepEqual([]int{registrationPrivilegeInsert, registrationPrivilegeTrigger, registrationPrivilegeUpdate, registrationPrivilegeSelect}, []int{1, 2, 4, 8}) {
		t.Fatal("registration capability bits changed")
	}
	for _, required := range []int{3, 11, 15, 14} {
		for _, omit := range []int{0, 1, 2, 4, 8} {
			if omit != 0 && required&omit == 0 {
				continue
			}
			conn, mock := registrationProfileConnection20261108(t)
			var grants []string
			for _, bit := range []int{1, 2, 4, 8} {
				if required&bit != 0 && omit != bit {
					grants = append(grants, map[int]string{1: "INSERT", 2: "TRIGGER", 4: "UPDATE", 8: "SELECT"}[bit])
				}
			}
			mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).
				AddRow("GRANT " + strings.Join(grants, ", ") + " ON `owned`.`user` TO `fixture`@`localhost`")).RowsWillBeClosed()
			err := checkRegistrationSessionPrivileges(context.Background(), conn, "owned", "user", required)
			if omit == 0 && err != nil || omit != 0 && !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatalf("capability mask %d omit %d: %v", required, omit, err)
			}
		}
	}
	for _, partial := range []int{0, 1} {
		conn, mock := registrationProfileConnection20261108(t)
		mock.ExpectQuery("SHOW GRANTS").WillReturnRows(sqlmock.NewRows([]string{"grant"}).
			AddRow("GRANT SELECT, UPDATE, TRIGGER ON `owned\\_db`.* TO `fixture`@`localhost`")).RowsWillBeClosed()
		mock.ExpectQuery("SELECT @@global.partial_revokes").WillReturnRows(sqlmock.NewRows([]string{"partial"}).AddRow(partial)).RowsWillBeClosed()
		err := checkRegistrationSessionPrivileges(context.Background(), conn, "owned_db", "user_regcode", 14)
		if partial == 0 && err != nil || partial == 1 && !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatal("escaped database grant lacked current partial-revoke proof", partial, err)
		}
	}
	for index := 0; index < 3; index++ {
		conn, mock := registrationProfileConnection20261108(t)
		values := []driver.Value{int64(0), int64(0), int64(0)}
		values[index] = int64(1)
		mock.ExpectQuery(registrationAdmissionReadonlySQL20261108).WillReturnRows(sqlmock.NewRows([]string{"transaction", "server", "super"}).AddRow(values...)).RowsWillBeClosed()
		if !errors.Is(guardRegistrationWritableSession(context.Background(), conn), ErrRegistrationWritePending) {
			t.Fatal("readonly capability accepted", index)
		}
	}
	conn, mock := registrationProfileConnection20261108(t)
	mock.ExpectQuery(registrationAdmissionReadonlySQL20261108).WillReturnError(io.EOF)
	if !errors.Is(guardRegistrationWritableSession(context.Background(), conn), io.EOF) || !errors.Is(guardRegistrationWritableSession(context.Background(), nil), ErrRegistrationWritePending) {
		t.Fatal("writable-session failure was hidden")
	}
}

func TestRegistrationAdmissionUpdateProfileAndInviteDDL20261108(t *testing.T) {
	ddl := registrationAdmissionInviteDDL20261108(t)
	if got := fmt.Sprintf("%X", sha256.Sum256([]byte(registrationProfileAllocatorDDL20261108(ddl, "0")))); got != "722D223CC86737AE354E6A28B3F38873C75950245AF4555CD2E18E578F9DA0AF" {
		t.Fatal("full captured invitation DDL fingerprint differs", got)
	}
	for _, allocator := range []string{"", "1", "987"} {
		if !registrationInviteDDLProven(registrationProfileAllocatorDDL20261108(ddl, allocator)) {
			t.Fatal("identity-only invitation DDL rejected", allocator)
		}
	}
	for _, mutation := range []struct{ from, to string }{
		{"varchar(8)", "varchar(9)"}, {"`siteid` bigint NOT NULL", "`siteid` bigint DEFAULT NULL"},
		{"`userid` bigint NOT NULL", "`userid` bigint NOT NULL DEFAULT '0'"}, {"PRIMARY KEY (`id`)", "PRIMARY KEY (`siteid`)"},
		{"COLLATE=utf8mb4_bin", "COLLATE=utf8mb4_general_ci"}, {"ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPACT"},
	} {
		changed := strings.Replace(ddl, mutation.from, mutation.to, 1)
		if changed == ddl || registrationInviteDDLProven(changed) {
			t.Fatal("invitation DDL mutation was absent or admitted", mutation.from)
		}
		conn, mock := registrationProfileConnection20261108(t)
		registrationAdmissionExpectUpdate20261108(t, mock, "user_regcode", changed, "", 0, 2)
		if !errors.Is(guardRegistrationUpdateSession(context.Background(), conn, "user_regcode"), ErrRegistrationWritePending) {
			t.Fatal("UPDATE ignored complete invitation DDL")
		}
	}
	for _, table := range []string{"user", "user_regcode"} {
		fullDDL := ddl
		if table == "user" {
			fullDDL = registrationProfileDDL20261108(t, table)
		}
		for _, triggers := range []int{0, 1} {
			conn, mock := registrationProfileConnection20261108(t)
			registrationAdmissionExpectUpdate20261108(t, mock, table, fullDDL, registrationAdmissionGrant20261108(table), triggers, 4)
			err := guardRegistrationUpdateSession(context.Background(), conn, table)
			if triggers == 0 && err != nil || triggers == 1 && !errors.Is(err, ErrRegistrationWritePending) {
				t.Fatal("UPDATE trigger visibility/capability mismatch", table, triggers, err)
			}
		}
	}
	for index := 0; index < 8; index++ {
		conn, mock := registrationProfileConnection20261108(t)
		registrationAdmissionExpectWritable20261108(mock)
		values := []driver.Value{"STRICT_ALL_TABLES", "+08:00", int64(1), "utf8mb4", "utf8mb4", "utf8mb4", "owned", "NONE"}
		replacements := []driver.Value{"NO_ZERO_DATE", "+00:00", int64(0), "latin1", "latin1", "latin1", "", "`role`@`localhost`"}
		values[index] = replacements[index]
		mock.ExpectQuery(registrationAdmissionUpdateSessionSQL20261108).WithoutArgs().
			WillReturnRows(sqlmock.NewRows([]string{"mode", "zone", "autocommit", "client", "connection", "results", "catalog", "roles"}).AddRow(values...)).RowsWillBeClosed()
		if err := guardRegistrationUpdateSession(context.Background(), conn, "user_regcode"); !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatal("changed UPDATE session field admitted", index, err)
		}
	}
	conn, mock := registrationProfileConnection20261108(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(guardRegistrationUpdateSession(ctx, conn, "user"), context.Canceled) ||
		!errors.Is(guardRegistrationUpdateSession(context.Background(), conn, "wap_message"), ErrRegistrationWritePending) ||
		!errors.Is(guardRegistrationUpdateSession(context.Background(), nil, "user"), ErrRegistrationWritePending) {
		t.Fatal("UPDATE preflight advanced")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestRegistrationAdmissionRewardCommand20261108(t *testing.T) {
	for _, failure := range []error{nil, io.EOF} {
		conn, mock := registrationProfileConnection20261108(t)
		registrationAdmissionExpectUpdate20261108(t, mock, "user", registrationProfileDDL20261108(t, "user"), registrationAdmissionGrant20261108("user"), 0, 4)
		expect := mock.ExpectExec(registrationAdmissionRewardSQL20261108).WithArgs("-9223372036854775808", "9223372036854775807", "42")
		if failure == nil {
			expect.WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			expect.WillReturnError(failure)
		}
		err := executeRegistrationReward(context.Background(), conn, 42, math.MinInt64, math.MaxInt64)
		if !errors.Is(err, failure) {
			t.Fatal("single-statement reward result hidden", err)
		}
	}
	if !errors.Is(executeRegistrationReward(context.Background(), nil, 42, 1, 2), ErrRegistrationWritePending) {
		t.Fatal("nil reward connection admitted")
	}
}

func TestRegistrationAdmissionInvitationMatching20261108(t *testing.T) {
	if registrationInviteLockQuery != registrationAdmissionInviteLockSQL20261108 {
		t.Fatal("invitation lock gained a site/code/userid prefilter")
	}
	for _, zero := range []bool{false, true} {
		conn, mock, trace := registrationUserCommandFixture20261108(t)
		mock.ExpectBegin()
		rows := sqlmock.NewRows([]string{"id", "siteid", "regcode"})
		code := "AbC"
		if zero {
			rows.AddRow(1, 8, "abc").AddRow(2, 7, "other")
		} else {
			rows.AddRow(1, 7, "abc").AddRow(2, 8, "ABC").AddRow(3, 7, "AbC ").AddRow(4, 7, "other")
		}
		mock.ExpectQuery(registrationAdmissionInviteLockSQL20261108).WithoutArgs().WillReturnRows(rows).RowsWillBeClosed()
		registrationAdmissionExpectUpdate20261108(t, mock, "user_regcode", registrationAdmissionInviteDDL20261108(t), registrationAdmissionGrant20261108("user_regcode"), 0, 4)
		mock.ExpectQuery("SELECT @@session.max_allowed_packet").WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(1 << 20)).RowsWillBeClosed()
		if zero {
			mock.ExpectExec("UPDATE user_regcode SET userid=? WHERE 1=0").WithArgs(int64(501)).WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			mock.ExpectExec("UPDATE user_regcode SET userid=? WHERE id IN (?,?)").WithArgs(int64(501), int64(1), int64(3)).WillReturnResult(sqlmock.NewResult(0, 2))
		}
		mock.ExpectCommit()
		if err := executeRegistrationInvitation(context.Background(), conn, 7, 501, code); err != nil {
			t.Fatal("original invitation predicate/atomic update", zero, err)
		}
		events, options, beginCtx := trace.snapshot()
		if len(options) != 1 || options[0].Isolation != driver.IsolationLevel(sql.LevelSerializable) || options[0].ReadOnly || beginCtx.Err() != nil || events[0] != "begin" || events[len(events)-1] != "commit" {
			t.Fatal("invitation did not own exactly one SERIALIZABLE statement transaction", events, options)
		}
	}
}

func TestRegistrationAdmissionInvitationFailurePrefixes20261108(t *testing.T) {
	for _, stage := range []string{"begin", "lock", "row-order", "transport", "row-error", "ddl", "privileges", "triggers", "packet", "update", "commit"} {
		conn, mock, trace := registrationUserCommandFixture20261108(t)
		failure := errors.New("invitation failure: " + stage)
		want := failure
		begin := mock.ExpectBegin()
		if stage == "begin" {
			begin.WillReturnError(failure)
		} else {
			rows := sqlmock.NewRows([]string{"id", "siteid", "regcode"}).AddRow(1, 7, "abc")
			switch stage {
			case "row-order":
				rows.AddRow(1, 7, "abc")
				want = ErrRegistrationWritePending
			case "transport":
				rows.AddRow(2, 7, "123456789")
				want = ErrRegistrationWritePending
			case "row-error":
				rows.RowError(0, failure)
			}
			lock := mock.ExpectQuery(registrationAdmissionInviteLockSQL20261108).WithoutArgs()
			if stage == "lock" {
				lock.WillReturnError(failure)
			} else {
				lock.WillReturnRows(rows).RowsWillBeClosed()
			}
			if stage != "lock" && stage != "row-order" && stage != "transport" && stage != "row-error" {
				ddl, grant, triggers, last := registrationAdmissionInviteDDL20261108(t), registrationAdmissionGrant20261108("user_regcode"), 0, 4
				switch stage {
				case "ddl":
					ddl, last, want = strings.Replace(ddl, "varchar(8)", "varchar(9)", 1), 2, ErrRegistrationWritePending
				case "privileges":
					grant, last, want = "GRANT SELECT ON `owned`.`user_regcode` TO `fixture`@`localhost`", 3, ErrRegistrationWritePending
				case "triggers":
					triggers, want = 1, ErrRegistrationWritePending
				}
				registrationAdmissionExpectUpdate20261108(t, mock, "user_regcode", ddl, grant, triggers, last)
				if stage == "packet" || stage == "update" || stage == "commit" {
					packet := 1 << 20
					if stage == "packet" {
						packet, want = 1, ErrRegistrationWritePending
					}
					mock.ExpectQuery("SELECT @@session.max_allowed_packet").WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(packet)).RowsWillBeClosed()
					if stage != "packet" {
						update := mock.ExpectExec("UPDATE user_regcode SET userid=? WHERE id IN (?)").WithArgs(int64(501), int64(1))
						if stage == "update" {
							update.WillReturnError(failure)
						} else {
							update.WillReturnResult(sqlmock.NewResult(0, 1))
							mock.ExpectCommit().WillReturnError(failure)
						}
					}
				}
			}
			if stage != "commit" {
				mock.ExpectRollback()
			}
		}
		err := executeRegistrationInvitation(context.Background(), conn, 7, 501, "abc")
		if !errors.Is(err, want) || (stage == "commit") != errors.Is(err, errRegistrationInviteCommitUnknown) {
			t.Fatal("invitation failure prefix or unknown commit was hidden", stage, err)
		}
		events, _, _ := trace.snapshot()
		terminal := "rollback"
		if stage == "begin" {
			terminal = "begin"
		} else if stage == "commit" {
			terminal = "commit"
		}
		if events[len(events)-1] != terminal {
			t.Fatal("invitation retried/compensated after its terminal prefix", stage, events)
		}
	}
	conn, mock := registrationProfileConnection20261108(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, item := range []struct {
		ctx  context.Context
		conn *sql.Conn
		id   int64
		code string
		want error
	}{
		{context.Background(), nil, 501, "abc", ErrRegistrationWritePending},
		{context.Background(), conn, 0, "abc", ErrRegistrationWritePending},
		{ctx, conn, 501, "abc", context.Canceled},
		{context.Background(), conn, 501, "unclosed'", ErrRegistrationWritePending},
	} {
		if !errors.Is(executeRegistrationInvitation(item.ctx, item.conn, 7, item.id, item.code), item.want) {
			t.Fatal("invitation early rejection advanced")
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
