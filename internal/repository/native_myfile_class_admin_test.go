package repository

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

// Independent query text pins site scope, NULL/nonempty predicates, pipe
// delimiters, parameter order and the source existence-only TOP 1 operation.
const nativeMyFileClassAdminTestSQL = "SELECT `classid` FROM `class` WHERE `userid`=? AND `adminusername` IS NOT NULL AND `adminusername`<>'' AND CONCAT('|',`adminusername`,'|') LIKE ? LIMIT 1"

func nativeMyFileClassAdminTestUsers(t *testing.T) (Users, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		if n := db.Stats().InUse; n != 0 {
			t.Errorf("native connection lease remains in use: %d", n)
		}
		_ = db.Close()
	})
	return Users{DB: db}, mock
}

func TestNativeMyFileClassAdminExactSealedTextParameters(t *testing.T) {
	for _, text := range []string{"1001", "01001", "+1001", " 1001 ", "\t1001\r", "0", "9223372036854775807", "1001\x00"} {
		t.Run(text, func(t *testing.T) {
			r, mock := nativeMyFileClassAdminTestUsers(t)
			mock.ExpectQuery(nativeMyFileClassAdminTestSQL).WithArgs(int64(1000), "%|"+text+"|%").
				WillReturnRows(sqlmock.NewRows([]string{"classid"}).AddRow(17)).RowsWillBeClosed()
			allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 1000, legacy.TextFromString(text))
			if err != nil || !allowed {
				t.Fatalf("sealed text lookup failed: allowed=%v error=%v", allowed, err)
			}
		})
	}
}

func TestNativeMyFileClassAdminInvalidTextStopsBeforeDependencies(t *testing.T) {
	for _, text := range []legacy.Text{nil, {}, legacy.TextFromString(" "), legacy.TextFromString("-0"),
		legacy.TextFromString(" -1 "), legacy.TextFromString("1.0"), legacy.TextFromString("9223372036854775808"),
		legacy.TextFromString("1%"), legacy.TextFromString("1_"), legacy.TextFromString("1|2"),
		legacy.TextFromString("1' OR 1=1"), legacy.TextFromString("\uFF11\uFF10\uFF10\uFF11"), {0xd800}} {
		allowed, err := (Users{}).IsNativeMyFileClassAdminText(nil, 0, text)
		if err != nil || allowed {
			t.Fatalf("invalid text reached SQL dependencies: allowed=%v error=%v", allowed, err)
		}
	}
}

func TestNativeMyFileClassAdminNoRowsAndExistenceOnlyCell(t *testing.T) {
	for _, tc := range []struct {
		name         string
		cell         any
		row, allowed bool
	}{
		{"no-match", nil, false, false}, {"matching-id", int64(10), true, true},
		{"matching-null-id", nil, true, true}, {"unparsed-id", "not-a-number", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := nativeMyFileClassAdminTestUsers(t)
			rows := sqlmock.NewRows([]string{"classid"})
			if tc.row {
				rows.AddRow(tc.cell)
			}
			mock.ExpectQuery(nativeMyFileClassAdminTestSQL).WithArgs(int64(2000), "%|01001|%").WillReturnRows(rows).RowsWillBeClosed()
			allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 2000, legacy.TextFromString("01001"))
			if err != nil || allowed != tc.allowed {
				t.Fatalf("existence semantics changed: allowed=%v error=%v", allowed, err)
			}
		})
	}
}

func TestNativeMyFileClassAdminSQLShapeAndTokenBoundaries(t *testing.T) {
	if nativeMyFileClassAdminSQL != nativeMyFileClassAdminTestSQL || strings.Count(nativeMyFileClassAdminSQL, "?") != 2 ||
		strings.Contains(nativeMyFileClassAdminSQL, "`classid`=?") || strings.Contains(nativeMyFileClassAdminSQL, "UPDATE") {
		t.Fatal("query no longer represents the read-only full-site source operation")
	}
	for _, tc := range []struct {
		admins, user string
		want         bool
	}{
		{"1001|9", "1001", true}, {"9|1001", "1001", true}, {"11001|9", "1001", false},
		{"10010|9", "1001", false}, {"01001|9", "1001", false}, {"1001|9", "01001", false},
		{"01001|9", "01001", true}, {" 1001 |9", "1001", false},
	} {
		// This is a local pattern-invariant check, not a MySQL LIKE/collation
		// execution claim. Query mocks above independently pin bound text.
		got := strings.Contains("|"+tc.admins+"|", "|"+tc.user+"|")
		if got != tc.want {
			t.Fatalf("full token invariant changed for admins=%q user=%q", tc.admins, tc.user)
		}
	}
}

func TestNativeMyFileClassAdminDependencyBoundaries(t *testing.T) {
	text := legacy.TextFromString("1001")
	for _, site := range []int64{0, -1} {
		allowed, err := (Users{}).IsNativeMyFileClassAdminText(context.Background(), site, text)
		if allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
			t.Fatal("invalid authenticated site scope was accepted")
		}
	}
	if allowed, err := (Users{}).IsNativeMyFileClassAdminText(nil, 1000, text); allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
		t.Fatal("nil context did not fail without a panic")
	}
	if allowed, err := (Users{}).IsNativeMyFileClassAdminText(context.Background(), 1000, text); allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
		t.Fatal("unbound database was reported as a real false result")
	}
	r, _ := nativeMyFileClassAdminTestUsers(t)
	r.Timeout = -time.Second
	if allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 1000, text); allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
		t.Fatal("negative timeout reached a query")
	}
}

func TestNativeMyFileClassAdminQueryAndRowFailuresNeverGrant(t *testing.T) {
	marker := errors.New("class administrator provider failure")
	for _, kind := range []string{"query", "row", "tail", "close", "projection", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			r, mock := nativeMyFileClassAdminTestUsers(t)
			q := mock.ExpectQuery(nativeMyFileClassAdminTestSQL).WithArgs(int64(1000), "%|1001|%")
			rows := sqlmock.NewRows([]string{"classid"}).AddRow(17)
			wantCause := true
			switch kind {
			case "query":
				q.WillReturnError(marker)
			case "row":
				rows.RowError(0, marker)
			case "tail":
				rows.AddRow(18).RowError(1, marker)
			case "close":
				rows.CloseError(marker)
			case "projection":
				rows = sqlmock.NewRows([]string{"userid"}).AddRow(1001)
				wantCause = false
			case "duplicate":
				rows.AddRow(18)
				wantCause = false
			}
			if kind != "query" {
				q.WillReturnRows(rows).RowsWillBeClosed()
			}
			allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 1000, legacy.TextFromString("1001"))
			if allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) || wantCause && !errors.Is(err, marker) {
				t.Fatalf("uncertain query granted authority: allowed=%v error=%v", allowed, err)
			}
		})
	}
}

func TestNativeMyFileClassAdminCancelledAndExpiredContexts(t *testing.T) {
	for _, expired := range []bool{false, true} {
		r, _ := nativeMyFileClassAdminTestUsers(t)
		ctx, cancel := context.WithCancel(context.Background())
		cause := context.Canceled
		if expired {
			cancel()
			ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
			cause = context.DeadlineExceeded
		} else {
			cancel()
		}
		allowed, err := r.IsNativeMyFileClassAdminText(ctx, 1000, legacy.TextFromString("1001"))
		cancel()
		if allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) || !errors.Is(err, cause) {
			t.Fatalf("cancelled read lost its cause: allowed=%v error=%v", allowed, err)
		}
	}
}

func TestNativeMyFileClassAdminNativeTimeoutDuringQuery(t *testing.T) {
	r, mock := nativeMyFileClassAdminTestUsers(t)
	r.Timeout = 20 * time.Millisecond
	mock.ExpectQuery(nativeMyFileClassAdminTestSQL).WithArgs(int64(1000), "%|1001|%").
		WillDelayFor(200 * time.Millisecond).WillReturnRows(sqlmock.NewRows([]string{"classid"}).AddRow(17))
	allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 1000, legacy.TextFromString("1001"))
	if allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
		t.Fatalf("timed-out query granted authority: allowed=%v error=%v", allowed, err)
	}
}

func TestNativeMyFileClassAdminClosedNativePool(t *testing.T) {
	r, mock := nativeMyFileClassAdminTestUsers(t)
	mock.ExpectClose()
	if err := r.DB.Close(); err != nil {
		t.Fatal(err)
	}
	allowed, err := r.IsNativeMyFileClassAdminText(context.Background(), 1000, legacy.TextFromString("1001"))
	if allowed || !errors.Is(err, ErrNativeMyFileClassAdminUnavailable) {
		t.Fatal("closed pool was reported as a successful false result")
	}
}
