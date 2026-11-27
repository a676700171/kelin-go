package repository

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
)

// This is a native composition acceptance test, not a new original whole-method
// fixture. Real bound BLL calls use the guarded, pinned temporary tables only.
func TestMySQLWAPVisitBoundLiveOnlineBrowse(t *testing.T) {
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
		after, ddl := visitInsertPersistentSnapshot(t, observer)
		if !slices.Equal(persistentBefore, after) || !reflect.DeepEqual(persistentDDL, ddl) {
			t.Error("native bound Visit altered persistent user/fcount/vcount/wap_log complete rows or DDL")
		}
	})
	for _, mode := range []string{"STRICT_TRANS_TABLES", "STRICT_TRANS_TABLES,NO_BACKSLASH_ESCAPES"} {
		t.Run(mode, func(t *testing.T) {
			s := newUserVisitTemporaryWithDB(t, openUserVisitWriteReplay(t))
			now := time.Date(2026, 10, 31, 12, 0, 12, 0, legacy.Shanghai())
			func() {
				conn := s.acquire(t)
				defer conn.Close()
				for _, command := range []struct {
					query string
					args  []any
				}{
					{"SET SESSION sql_mode=?", []any{mode}},
					{"SET timestamp=?", []any{now.Unix()}},
					{"INSERT INTO `user` (`userid`,`siteid`,`username`,`nickname`,`password`,`RegTime`,`LastLoginTime`,`LastLoginIP`,`LoginTimes`,`expR`,`remark`,`HangBiaoShi`) VALUES (8,7,'target','member','keep','2020-01-01 01:02:00','2026-10-31 11:58:00','keep-ip',10,20,'target-marker',91),(9,7,'other-user','other','keep2','2020-01-02 01:02:00','2026-10-31 11:57:00','other-ip',30,40,'other-marker',92),(10,6,'other-site','third','keep3',NULL,NULL,'third-ip',50,60,'third-marker',93)", nil},
					{"INSERT INTO `fcount` (`fid`,`fuserid`,`userid`,`fip`,`ftime`,`nickname`,`classid`,`classname`,`fuser`,`fsystem`,`fwindows`,`furl`,`SubMoneyFlag`,`HangBiaoShi`) VALUES (1,7,8,'abc::1','2026-10-31 11:58:00','old-member',4,'old-action','owner','agent-marker','os-marker','ref-marker','keep',81),(2,7,9,'abc::1','2026-10-31 11:58:00','other',5,'other-action','owner2','agent2','os2','ref2','keep2',82),(3,6,8,'abc::1','2026-10-31 11:58:00','third',6,'third-action','owner3','agent3','os3','ref3','keep3',83)", nil},
				} {
					if _, err := conn.ExecContext(context.Background(), command.query, command.args...); err != nil {
						t.Fatal(err)
					}
				}
			}()
			beforeUser := userVisitWriteSnapshotAll(t, s.db)
			beforeFcount := fcountVisitWriteSnapshotAll(t, s.db)
			connection := &WAPBLLConnection{CommandDB: s.db, userVisitWriteFoundRows: true}
			runtime := &WAPBLLRuntime{Resolve: func(legacy.Text) (*WAPBLLConnection, error) { return connection, nil }}
			text := legacy.TextFromString
			bll, err := runtime.NewUserBLL(text("kelinkWAP_Check"))
			if err != nil {
				t.Fatal(err)
			}
			runtime.Resolve = func(legacy.Text) (*WAPBLLConnection, error) {
				t.Fatal("bound live Visit refreshed its saved provider")
				return nil, nil
			}
			siteModel := &struct{ name string }{"original-site-model-reference"}
			state := &auth.WAPLoadBodyState{
				SIDReadState: &auth.SIDReadState{SiteID: text("7"), UserID: text("8")},
				Site:         siteModel, BLL: bll, Nickname: text("member"), ClassID: text("11"),
				IP: text("ABC::1   "), UA: text("xN\u00adT original raw agent"),
			}
			var trace []string
			browserCalls, osCalls := 0, 0
			rawRegular := text(strings.Repeat("0|", 10) + " +3\x00")
			visit := runtime.BindUserVisit(context.Background(), auth.WAPLiveVisitSteps{
				Now: func() (legacy.CLRDateTimeValue, error) { return legacy.CLRBusinessDateTime(now, 2) },
				Browser: func(value legacy.Text) (legacy.Text, error) {
					browserCalls++
					if !slices.Equal(value, state.UA) {
						t.Fatal("Browser lost raw UA")
					}
					return legacy.BrowserCLRVisit(value)
				},
				OS: func(value legacy.Text) (legacy.Text, error) {
					osCalls++
					got, err := legacy.OsystemCLRVisit(value, culture.IndexOf)
					if !slices.Equal(value, state.UA) || got.String() != "Windows XP/2000/NT..." || err != nil {
						t.Fatal("real NLS raw OS search changed", got, err)
					}
					return got, err
				},
				Request: func() (*auth.WAPVisitRequest, error) {
					return &auth.WAPVisitRequest{ServerVariables: func() (*auth.WAPVisitServerVariables, error) {
						return &auth.WAPVisitServerVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if name.String() != "HTTP_REFERER" {
								t.Fatal("unexpected server variable", name)
							}
							return text("http://fixture.invalid/original"), nil
						}}, nil
					}}, nil
				},
				DayOfWeekText: legacy.FormatCLRVisitDayOfWeekZhCN,
				ParseInt32:    legacy.ParseCLRVisitDayOfWeekZhCN,
				DateFormat:    legacy.FormatCLRVisitDateZhCN,
				Int32Text:     legacy.FormatCLRVisitInt32ZhCN,
				BoxedConcat:   legacy.ConcatCLRVisitBoxesZhCN,
				Week:          legacy.CLRVisitWeek,
				SiteText: func(model any, property string) (legacy.Text, error) {
					trace = append(trace, "lvlRegular")
					if model != siteModel || property != "lvlRegular" {
						t.Fatal("online Visit touched another model/property")
					}
					return rawRegular, nil
				},
				Regular: func(value legacy.Text, key int32) (int64, error) {
					trace = append(trace, "Regular(10)")
					got := legacy.CLRVisitLevelRegularZhCN(value, key)
					if !slices.Equal(value, rawRegular) || key != 10 || got != 3 {
						t.Fatal("raw original level regular changed", got, key)
					}
					return got, nil
				},
				IndexOf: func(value, needle legacy.Text) (int, error) {
					trace = append(trace, "action.IndexOf")
					if value.String() != "\u6d4f\u89c8\u9875\u9762" || needle.String() != "\u6d4f\u89c8" {
						t.Fatal("browse shortcut changed its first original culture search")
					}
					return culture.IndexOf(value, needle)
				},
				Config:        func(legacy.Text) (legacy.Text, error) { t.Fatal("online browse read Config"); return nil, nil },
				NewCounter:    func(legacy.Text) (any, error) { t.Fatal("online browse constructed counter"); return nil, nil },
				IsPending:     func(err error) bool { return errors.Is(err, auth.ErrWAPUserVisitDALPending) },
				ObservedCatch: func(err error) { t.Fatal("native Visit swallowed a dependency failure", err) },
			})
			checkIdentity := func(model any, site, user, ip legacy.Text) {
				if model != bll || !slices.Equal(site, state.SiteID) || !slices.Equal(user, state.UserID) || !slices.Equal(ip, state.IP) {
					t.Fatal("bound Visit changed BLL/raw identity arguments")
				}
			}
			online, elapsed, update := visit.IsOnline, visit.Elapsed, visit.UpdateSQL
			visit.IsOnline = func(model any, site, user, ip legacy.Text) (bool, error) {
				trace = append(trace, "IsLogin")
				checkIdentity(model, site, user, ip)
				got, err := online(model, site, user, ip)
				if !got || err != nil {
					t.Fatal("real bound IsLogin failed", got, err)
				}
				return got, err
			}
			visit.Elapsed = func(model any, site, user, ip, unit legacy.Text) (int64, error) {
				trace = append(trace, "UserActionTime(n)")
				checkIdentity(model, site, user, ip)
				got, err := elapsed(model, site, user, ip, unit)
				if unit.String() != "n" || got != 2 || err != nil {
					t.Fatal("real bound minute elapsed failed", got, err)
				}
				return got, err
			}
			updateCount := 0
			visit.UpdateSQL = func(model any, source legacy.Text) (int64, error) {
				want := "update fcount set userid=8,nickname='member',classid=11,classname='\u6d4f\u89c8\u9875\u9762',ftime=getdate() where fip='ABC::1   ' and fuserid=7 and userid=8"
				name := "fcount UPDATE"
				if updateCount == 1 {
					want = "update [user] set lastLogintime=getdate(),LoginTimes=LoginTimes+120,expR=expR+6 where userid=8"
					name = "user UPDATE"
				}
				if updateCount >= 2 || model != bll || source.String() != want {
					t.Fatal("unexpected bound logical SQL; no log/counter write is permitted", source)
				}
				trace = append(trace, name)
				updateCount++
				got, err := update(model, source)
				if got != 1 || err != nil {
					t.Fatal("real bound update failed", name, got, err)
				}
				return got, err
			}
			if err := auth.RunWAPLiveVisit(state, text("\u6d4f\u89c8\u9875\u9762"), visit); err != nil {
				t.Fatal(err)
			}
			wantTrace := []string{"IsLogin", "fcount UPDATE", "UserActionTime(n)", "lvlRegular", "Regular(10)", "user UPDATE", "action.IndexOf"}
			if !slices.Equal(trace, wantTrace) || browserCalls != 1 || osCalls != 1 || updateCount != 2 {
				t.Fatal("original online browse branch/order changed", trace, browserCalls, osCalls, updateCount)
			}
			verify := func(table string, before, after []byte, assigned map[string]string) {
				var want, got [][]sql.NullString
				if err := json.Unmarshal(before, &want); err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(after, &got); err != nil {
					t.Fatal(err)
				}
				rows, err := s.db.Query("SELECT * FROM `" + table + "` LIMIT 0")
				if err != nil {
					t.Fatal(err)
				}
				columns, err := rows.Columns()
				rows.Close()
				if err != nil {
					t.Fatal(err)
				}
				if len(want) != 3 || len(got) != 3 {
					t.Fatal("complete temporary row count changed", table)
				}
				for name, value := range assigned {
					index := slices.Index(columns, name)
					if index < 0 {
						t.Fatal("assignment column absent", table, name)
					}
					want[0][index] = sql.NullString{String: value, Valid: true}
				}
				if !reflect.DeepEqual(want, got) {
					t.Fatal("complete temporary rows/columns differ outside exact original assignments", table, got[0])
				}
			}
			verify("user", beforeUser, userVisitWriteSnapshotAll(t, s.db), map[string]string{"LastLoginTime": "2026-10-31 12:00:00", "LoginTimes": "130", "expR": "26"})
			verify("fcount", beforeFcount, fcountVisitWriteSnapshotAll(t, s.db), map[string]string{"userid": "8", "nickname": "member", "classid": "11", "classname": "\u6d4f\u89c8\u9875\u9762", "ftime": "2026-10-31 12:00:00"})
			t.Logf("native bound live online browse: pinned session=%d; full 3-row user/fcount comparison; two matched writes=1; elapsed=2, LoginTimes=130, expR=26, SMALLDATETIME=12:00:00; original NLS/raw/format callbacks; no log/config/counter path", s.session)
		})
	}
	t.Logf("persistent four-table complete row snapshot SHA256=%X; full DDL retained; native composition only", sha256.Sum256(persistentBefore))
}
