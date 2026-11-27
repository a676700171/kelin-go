package repository

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// SQLmock exercises the real command primitives, not native server admission,
// physical COMMIT results, scalar wire types, or a public HTTP registration.
func TestWAPRegistrationCommandWritePrimitiveComposition(t *testing.T) {
	for _, failure := range []string{"", "identity", "commit", "welcome", "late-syntax"} {
		t.Run("failure="+failure, func(t *testing.T) {
			conn, mock, trace := registrationUserCommandFixture20261108(t)
			x := legacy.TextFromString
			s, err := auth.NewWAPRegistrationState(func(legacy.Text) (legacy.Text, error) { return x("instance"), nil })
			if err != nil {
				t.Fatal(err)
			}
			s.SiteID, s.UserID, s.SID, s.TJ, s.IP = x("7"), x("old-user"), x("old-sid"), x(""), x("127.0.0.1")
			s.Username, s.Nickname, s.Password = x("member"), x("newbie"), x("password")
			s.Sex, s.Mobile, s.Email, s.IsClose = x("0"), x("13"), x("member@example.test"), x("0")
			s.INFO, s.ERROR = x("before-info"), x("before-error")
			site := &auth.WAPUserModel{Version: x(strings.Repeat("|", 29) + "remark"), MailServerPassWord: x("8"), MaxPerPageContent: 100,
				MailServer: x("welcome"), Nickname: x("owner"), SiteName: x("testsite")}
			s.Site, s.BLL = site, &struct{ name string }{"captured Main"}
			if failure == "late-syntax" {
				site.MailServer = x("unclosed ' literal")
			}
			stop := errors.New("command boundary failure")
			userPlan := registrationUserCommandPlan20261108()
			userPlan.args[3] = "5AA765D61D8327DE"
			mock.ExpectBegin()
			registrationUserCommandExpectLock20261108(mock, sqlmock.NewRows([]string{"userid", "username"}))
			profile := registrationUserCommandExpectProfile20261108(t, mock, "", nil)
			var identityError error
			if failure == "identity" {
				identityError = stop
			}
			registrationUserCommandExpectInsert20261108(mock, userPlan).WillReturnResult(registrationUserCommandResult20261108{id: 501, err: identityError})
			commit := mock.ExpectCommit()
			if failure == "commit" {
				commit.WillReturnError(io.EOF)
			}
			want := append([]string{"admit", "begin", "lock"}, profile...)
			want = append(want, "insert", "identity", "commit")
			if failure == "" || failure == "welcome" {
				message := registrationWritePlan{table: "wap_message", query: registrationMessageInsertQuery(), args: []any{
					int64(7), int64(7), "owner", "testsite \u6b22\u8fce\u60a8\uff01", "welcome", int64(501),
				}}
				var messageError error
				if failure == "welcome" {
					messageError = stop
				}
				want = append(want, "admit")
				want = append(want, registrationAdapterExpectContinuation20261108(t, mock, message, messageError)...)
			}
			admit := func() error { trace.add("admit", false); return nil }
			converts, updates := 0, 0
			w := auth.WAPRegistrationWriteSteps{
				Connection: func(instance legacy.Text) (any, error) {
					if instance.String() != "instance" {
						t.Fatal("wrong connection instance")
					}
					return conn, nil
				},
				ExecuteScalar: func(owner any, command int32, source legacy.Text) (any, error) {
					if owner != conn || command != 1 {
						t.Fatal("lost scalar owner/command")
					}
					return executeWAPRegistrationCommand(context.Background(), conn, source, true, admit)
				},
				ConvertInt64: func(value any) (int64, error) {
					converts++
					decimal, ok := value.(legacy.Decimal)
					if !ok || decimal.String() != "501" {
						t.Fatal("bridge flattened or fabricated the boxed identity", value)
					}
					return legacy.ParseCLRInt64ZhCN(x(decimal.String()))
				},
				UpdateSQL: func(owner any, source legacy.Text) (int64, error) {
					if owner != s.BLL || s.UserID.String() != "501" {
						t.Fatal("later command preceded page identity assignment")
					}
					updates++
					_, err := executeWAPRegistrationCommand(context.Background(), conn, source, false, admit)
					return 0, err
				},
			}
			frame, wml, css, sid := s.WAPLoadBodyState, s.WML, s.CSS, slices.Clone(s.SID)
			err = auth.WriteWAPRegistration(s, w)
			wantID := "501"
			if failure == "identity" || failure == "commit" {
				wantID = "old-user"
				if converts != 0 || updates != 0 {
					t.Fatal("identity failure or uncertain COMMIT advanced the page")
				}
			} else if converts != 1 || updates != 1 {
				t.Fatal("replayed a command or skipped the reached welcome")
			}
			switch failure {
			case "":
				if err != nil {
					t.Fatal(err)
				}
			case "identity", "welcome":
				if !errors.Is(err, stop) {
					t.Fatal("command error was substituted", err)
				}
			case "commit":
				if !errors.Is(err, errRegistrationUserCommitUnknown) || !errors.Is(err, io.EOF) {
					t.Fatal("uncertain COMMIT evidence lost", err)
				}
			case "late-syntax":
				if !errors.Is(err, ErrRegistrationWritePending) {
					t.Fatal("late raw SQL was silently normalized", err)
				}
			}
			if s.UserID.String() != wantID || s.INFO.String() != "before-info" || s.ERROR.String() != "before-error" ||
				s.WAPLoadBodyState != frame || s.WML != wml || s.CSS != css || !slices.Equal(s.SID, sid) {
				t.Fatal("bridge rolled back page state or rebuilt context")
			}
			registrationUserCommandWantTrace20261108(t, trace, want)
		})
	}
}

func TestWAPRegistrationCommandRequiresAdmissionBeforeSQL(t *testing.T) {
	conn, _, trace := registrationUserCommandFixture20261108(t)
	source := legacy.TextFromString("update [user] set money=money+1,expR=expR+2 where userid=3")
	stop := errors.New("admission rejected")
	called := 0
	admit := func() error { called++; return stop }
	for _, kind := range []string{"connection", "admission", "canceled", "malformed", "rejected"} {
		ctx, held, raw, gate := context.Background(), conn, source, admit
		want := ErrRegistrationWritePending
		switch kind {
		case "connection":
			held = nil
		case "admission":
			gate = nil
		case "canceled":
			var cancel context.CancelFunc
			ctx, cancel = context.WithCancel(ctx)
			cancel()
			want = context.Canceled
		case "malformed":
			raw = append(slices.Clone(source), ';')
		case "rejected":
			want = stop
		}
		if value, err := executeWAPRegistrationCommand(ctx, held, raw, false, gate); value != nil || !errors.Is(err, want) {
			t.Fatal(kind, value, err)
		}
	}
	if called != 1 {
		t.Fatal("admission bypassed structural/context gates", called)
	}
	for _, owner := range []*WAPBLLConnection{nil, {}, {Users: Users{DB: new(sql.DB)}}} {
		if value, err := owner.ExecuteWAPRegistrationAdmitted(context.Background(), 1, source, false,
			func(context.Context, *WAPBLLConnection, *sql.Conn, bool, legacy.Text) error {
				t.Fatal("unqualified pool reached admission")
				return nil
			}); value != nil || !errors.Is(err, ErrRegistrationWritePending) {
			t.Fatal("unqualified connector reached SQL", value, err)
		}
	}
	registrationUserCommandWantTrace20261108(t, trace, nil)
}

func TestWAPRegistrationCommandContinuationPrimitives(t *testing.T) {
	t.Run("friend", func(t *testing.T) {
		conn, mock := registrationProfileConnection20261108(t)
		plan := registrationWritePlan{table: "wap_friends", query: registrationFriendInsertQuery(), args: []any{
			int64(7), int64(42), int64(501), "", "a'b",
		}}
		registrationAdapterExpectContinuation20261108(t, mock, plan, nil)
		source := legacy.TextFromString("insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(7,+42,501,'','a''b',0,getdate(),5)")
		if value, err := executeWAPRegistrationCommand(context.Background(), conn, source, false, func() error { return nil }); value != nil || err != nil {
			t.Fatal("friend primitive dispatch", value, err)
		}
	})
	t.Run("reward", func(t *testing.T) {
		conn, mock := registrationProfileConnection20261108(t)
		registrationAdmissionExpectUpdate20261108(t, mock, "user", registrationProfileDDL20261108(t, "user"), registrationAdmissionGrant20261108("user"), 0, 4)
		mock.ExpectExec(registrationAdmissionRewardSQL20261108).WithArgs("-9223372036854775808", "9223372036854775807", "42").WillReturnResult(sqlmock.NewResult(0, 1))
		source := legacy.TextFromString("update [user] set money=money+-9223372036854775808,expR=expR+9223372036854775807 where userid= +42 ")
		if value, err := executeWAPRegistrationCommand(context.Background(), conn, source, false, func() error { return nil }); value != nil || err != nil {
			t.Fatal("reward primitive dispatch", value, err)
		}
	})
	t.Run("invite-unescape-once", func(t *testing.T) {
		conn, mock := registrationProfileConnection20261108(t)
		mock.ExpectBegin()
		mock.ExpectQuery(registrationAdmissionInviteLockSQL20261108).WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"id", "siteid", "regcode"}).
			AddRow(1, 7, "a'b").AddRow(2, 7, "a''b").AddRow(3, 7, "A'B ").AddRow(4, 8, "a'b")).RowsWillBeClosed()
		registrationAdmissionExpectUpdate20261108(t, mock, "user_regcode", registrationAdmissionInviteDDL20261108(t), registrationAdmissionGrant20261108("user_regcode"), 0, 4)
		mock.ExpectQuery("SELECT @@session.max_allowed_packet").WithoutArgs().WillReturnRows(sqlmock.NewRows([]string{"packet"}).AddRow(1 << 20)).RowsWillBeClosed()
		mock.ExpectExec("UPDATE user_regcode SET userid=? WHERE id IN (?,?)").WithArgs(int64(501), int64(1), int64(3)).WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()
		source := legacy.TextFromString("update user_regcode set userid=501 where siteid=7 and regcode='A''B'")
		if value, err := executeWAPRegistrationCommand(context.Background(), conn, source, false, func() error { return nil }); value != nil || err != nil {
			t.Fatal("invitation command double-unescaped or changed its original row set", value, err)
		}
	})
}
