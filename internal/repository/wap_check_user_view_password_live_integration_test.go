package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

// Native CheckUserView/flag-reader/writer composition only. Visit, request and
// password output are declared controller boundaries, not full Visit or HTTP.
func TestMySQLWAPCheckUserViewNativePasswordBoundaries(t *testing.T) {
	path := os.Getenv("KELIN_TEST_NLS_TABLE")
	if path == "" {
		t.Skip("requires explicitly supplied immutable original CLR NLS resource")
	}
	engine, err := clrculture.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	culture := auth.NewWAPCultureSteps(engine)
	observer := openUserVisitWriteReplay(t)
	persistentBefore, persistentDDL := visitInsertPersistentSnapshot(t, observer)
	t.Cleanup(func() {
		if after, ddl := visitInsertPersistentSnapshot(t, observer); !slices.Equal(persistentBefore, after) || !reflect.DeepEqual(persistentDDL, ddl) {
			t.Error("native CheckUserView changed persistent four-table full rows/DDL")
		}
	})
	original := passwordFlagOriginalCases(t)[0]
	text := legacy.TextFromString
	if passwordFlagSource(original).String() != "update fcount set SubMoneyFlag='CPASS12,' where fip='127.0.0.1' and fuserid=1000 and userid=7" {
		t.Fatal("original password-success exact SQL witness changed")
	}
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			for _, tc := range []struct {
				name, request, initialFlag string
				write, wrong               bool
			}{
				{"uppercase-request-success", "PASS", "", true, false},
				{"cached-flag-still-visits", "", "CPASS12,", false, false},
				{"wrong-password-output-boundary", "WRONG", "", false, true},
			} {
				t.Run(tc.name, func(t *testing.T) {
					s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
					passwordFlagSeedOriginal(t, s, original.Before)
					func() {
						conn := s.acquire(t)
						defer conn.Close()
						if _, err := conn.ExecContext(context.Background(), "SET SESSION sql_mode=?", mode); err != nil {
							t.Fatal(err)
						}
						if _, err := conn.ExecContext(context.Background(), "UPDATE `fcount` SET `SubMoneyFlag`=? WHERE `fid`=1", tc.initialFlag); err != nil {
							t.Fatal(err)
						}
					}()
					beforeFcount := fcountVisitWriteSnapshotAll(t, s.db)
					beforeUser := userVisitWriteSnapshotAll(t, s.db)
					connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
					runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
					bll, err := runtime.NewUserBLL(text("kelinkWAP_Check"))
					if err != nil {
						t.Fatal(err)
					}
					runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
						t.Fatal("CheckUserView refreshed saved UserBLL provider")
						return nil, nil
					}
					cache := &auth.WAPCacheRuntime{
						Config: func(name legacy.Text) (legacy.Text, error) {
							if name.String() == "InstanceName" {
								return text("initial"), nil
							}
							return text(""), nil
						},
						Connection: func(name legacy.Text) (auth.WAPToolConnection, error) {
							if name.String() != "initial" {
								t.Fatal("unexpected initial WapTool provider")
							}
							return connection, nil
						},
						Clock: func() (time.Time, error) { return time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()), nil },
					}
					if err := cache.Ensure(); err != nil {
						t.Fatal(err)
					}
					if err := cache.SetInstanceName(text("decoy-not-a-provider-refresh")); err != nil {
						t.Fatal(err)
					}
					cache.Config = func(legacy.Text) (legacy.Text, error) {
						t.Fatal("saved WapTool reader reinitialized config")
						return nil, nil
					}
					cache.Connection = func(legacy.Text) (auth.WAPToolConnection, error) {
						t.Fatal("saved WapTool reader refreshed provider")
						return nil, nil
					}
					user := &auth.WAPUserModel{SiteID: 1000, UserID: 7, ManagerLevel: text("03"), SessionTimeout: 3, Money: 10}
					site := &auth.WAPUserModel{SiteRight: 0}
					class := &auth.WAPClassModel{AllowUser: text(""), NeedMoney: text(" +0003 "), Password: text("pass"), Admin: text(""), ParentID: 6}
					state := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{SiteID: text("1000"), UserID: text("7")}, User: user, Site: site, Class: class, ClassID: text("12"), IP: text("127.0.0.1"), BLL: bll}
					view := auth.WAPCheckUserViewModelSteps(auth.WAPUserModelAccessors())
					var trace []string
					view.Manager = func(id, level, admin legacy.Text) (bool, error) {
						trace = append(trace, "Manager")
						return auth.IsWAPUserManager(id, level, admin, culture.IndexOf)
					}
					view.Numeric = func(value legacy.Text) (bool, error) {
						trace = append(trace, "Numeric")
						if !slices.Equal(value, class.NeedMoney) {
							t.Fatal("numeric lost raw full-model value")
						}
						return legacy.CLRIsNumericZhCN(value)
					}
					view.Parse = func(value legacy.Text) (int64, error) {
						trace = append(trace, "Parse")
						got, err := legacy.ParseCLRInt64ZhCN(value)
						if got != 3 || err != nil {
							t.Fatal("raw CLR Int64 full-model parse changed", got, err)
						}
						return got, err
					}
					view.Visit = func(action legacy.Text) error {
						trace = append(trace, "Visit")
						if action.String() != "\u767b\u5f55\u9700\u8981\u5bc6\u7801\u7684\u680f\u76ee..." {
							t.Fatal("original protected-column Visit action changed", action)
						}
						return nil
					}
					view.Request = func(name legacy.Text) (legacy.Text, error) {
						trace = append(trace, "Request")
						if name.String() != "needpassword" {
							t.Fatal("original request key changed", name)
						}
						return text(tc.request), nil
					}
					view.Flag = func(site, user, ip legacy.Text) (legacy.Text, error) {
						trace = append(trace, "Flag")
						if !slices.Equal(site, state.SiteID) || !slices.Equal(user, state.UserID) || !slices.Equal(ip, state.IP) {
							t.Fatal("saved native flag reader identity changed")
						}
						got, err := cache.GetFcountSubMoneyFlag(context.Background(), site, user, ip, auth.WAPFcountSubMoneyFlagSteps{ParseInt64: legacy.ParseCLRInt64ZhCN, Int64Text: legacy.FormatCLRMembershipInt64ZhCN})
						if got == nil || got.String() != tc.initialFlag || err != nil {
							t.Fatal("saved native flag read differs", got, err)
						}
						return got, err
					}
					view.Lower = func(value legacy.Text) (legacy.Text, error) {
						trace = append(trace, "Lower")
						return legacy.CLRLowerZhCN(value)
					}
					view.IndexOf = func(source, needle legacy.Text) (int, error) {
						trace = append(trace, "IndexOf")
						if needle.String() != "CPASS12" {
							t.Fatal("password cache search changed", needle)
						}
						return culture.IndexOf(source, needle)
					}
					bound := runtime.BindUserVisit(context.Background(), auth.WAPLiveVisitSteps{}).UpdateSQL
					view.UpdateSQL = func(receiver any, source legacy.Text) (int64, error) {
						trace = append(trace, "UpdateSQL")
						if !tc.write || receiver != bll || !slices.Equal(source, passwordFlagSource(original)) {
							t.Fatal("password branch changed exact original saved-BLL SQL", source)
						}
						got, err := bound(receiver, source)
						if got != 1 || err != nil {
							t.Fatal("real bound password flag update failed", got, err)
						}
						return got, err
					}
					outputBoundary := errors.New("controlled ShowPassword boundary; no HTTP rendering/Response.End claim")
					query := text("WapIndex.aspx?siteid=1000&amp;classid=12")
					view.Query = func() (legacy.Text, error) {
						trace = append(trace, "Query")
						if !tc.wrong {
							t.Fatal("successful password branch reached query")
						}
						return query, nil
					}
					view.ShowPassword = func(message, back legacy.Text) error {
						trace = append(trace, "ShowPassword")
						if !tc.wrong || message.String() != "<b>\u5bc6\u7801\u9519\u8bef\uff01</b><br/>" || !slices.Equal(back, query) {
							t.Fatal("wrong-password original output arguments changed", message, back)
						}
						return outputBoundary
					}
					view.ShowTip = func(legacy.Text, legacy.Text) error {
						t.Fatal("sufficient-money member reached unrelated permission output")
						return nil
					}
					err = auth.CheckWAPUserView(state, view)
					wantTrace := []string{"Manager", "Numeric", "Parse", "Visit", "Request", "Flag"}
					if tc.request != "" {
						wantTrace = append(wantTrace, "Lower", "Lower")
					}
					if tc.write {
						wantTrace = append(wantTrace, "UpdateSQL")
					}
					wantTrace = append(wantTrace, "IndexOf")
					if tc.wrong {
						wantTrace = append(wantTrace, "Query", "ShowPassword")
						if !errors.Is(err, outputBoundary) {
							t.Fatal("wrong password did not stop at declared controller boundary", err)
						}
					} else if err != nil {
						t.Fatal(err)
					}
					if !slices.Equal(trace, wantTrace) {
						t.Fatal("original password branch call order changed", trace, wantTrace)
					}
					if tc.write {
						passwordFlagVerifyOriginal(t, s.db, original.After)
					} else if !slices.Equal(beforeFcount, fcountVisitWriteSnapshotAll(t, s.db)) {
						t.Fatal("no-write password branch changed full temporary fcount rows/ftime")
					}
					if !slices.Equal(beforeUser, userVisitWriteSnapshotAll(t, s.db)) {
						t.Fatal("password flag branch changed complete temporary user rows")
					}
					t.Log("native CheckUserView + saved WapCache flag read + saved UserBLL write; actual full models/NLS/raw numeric; Visit/request/password output explicitly controlled, no vcount/full Visit/HTTP proof")
				})
			}
		})
	}
	t.Logf("persistent four-table full-row snapshot SHA256=%X; complete DDL retained", sha256.Sum256(persistentBefore))
}
