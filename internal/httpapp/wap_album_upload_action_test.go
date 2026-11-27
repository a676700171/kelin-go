package httpapp

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

const uploadActionProgressSQL = "UPDATE `wap_action` SET `state`=CASE WHEN `numFinish`+1>=`num` THEN 1 ELSE 0 END,`numFinish`=`numFinish`+1 WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `actionID`=?"
const uploadActionCountSQL = "SELECT COUNT(1) FROM `wap_action` WHERE `siteid`=? AND `userid`=? AND `issystem`=0 AND `state`=1"
const uploadActionRewardSQL = "UPDATE `user` SET `money`=`money`+?,`expR`=`expR`+?,`actionstate`=1 WHERE `siteid`=? AND `userid`=?"
const uploadActionBankSQL = "INSERT INTO `wap_banklog` (`siteid`,`userid`,`actionName`,`money`,`leftMoney`,`opera_userid`,`opera_nickname`,`remark`,`ip`,`addtime`,`HangBiaoShi`) SELECT ?,?,?,?,`money`,?,?,?,?,NOW(3),NULL FROM `user` WHERE `userid`=? AND `siteid`=?"

func uploadActionEvidence(t *testing.T, directory, name string, report map[string]any) {
	t.Helper()
	t.Cleanup(func() {
		report["test_failed"] = t.Failed()
		data, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(filepath.Join(directory, name+".json"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			t.Fatal(err)
		}
		n, writeErr := file.Write(data)
		closeErr := file.Close()
		if n != len(data) || writeErr != nil || closeErr != nil {
			t.Fatal(writeErr, closeErr)
		}
	})
}

func uploadActionSite() *auth.WAPUserModel {
	parts := make([]string, 39)
	parts[36], parts[37], parts[38] = "1", "5", "6"
	site := auth.NewWAPUserModel()
	site.Version = legacy.TextFromString(strings.Join(parts, "|"))
	site.SiteMoneyName = legacy.TextFromString("coin")
	return site
}

func uploadActionRows(now time.Time) *sqlmock.Rows {
	names, values := make([]string, 48), make([]driver.Value, 48)
	for i := range values {
		names[i] = fmt.Sprintf("column%d", i)
		values[i] = "0"
	}
	for _, i := range []int{21, 23, 32, 35} {
		values[i] = ""
	}
	values[0], values[2], values[3], values[4], values[45], values[46] = "42", "1000", "member", "viewer", now.Format("2006-01-02 15:04:05"), "1"
	return sqlmock.NewRows(names).AddRow(values...)
}

func uploadActionMockFlow(t *testing.T, now time.Time) (LegacyFlow, sqlmock.Sqlmock, *[]string) {
	t.Helper()
	db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	resolved := []string{}
	connection := &repository.WAPBLLConnection{Users: repository.Users{DB: db, Timeout: time.Second}, CommandDB: db}
	bll := &repository.WAPBLLRuntime{Now: func() time.Time { return now }, Resolve: func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
		resolved = append(resolved, instance.String())
		return connection, nil
	}}
	owner := NewWAPAlbumUploadReferenceOwner(auth.WAPAlbumUploadReferenceCacheSteps{
		Config:     func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("upload-instance"), nil },
		Connection: func(legacy.Text) (auth.WAPToolConnection, error) { return nil, nil },
		Clock:      func() (time.Time, error) { return now, nil },
	})
	f := LegacyFlow{ReferencePostTemplate: true, WAPBLL: bll, WAPAlbumUploadReference: owner, WAPSettings: bookReplySettings(t), Culture: bookReNLSHTTP(t), Now: func() time.Time { return now }}
	return f, mock, &resolved
}

func TestWAPAlbumUploadActionHTTPBinding(t *testing.T) {
	run := os.Getenv("KELIN_TEST_UPLOAD_ACTION_RUN")
	if run == "" {
		t.Skip("requires explicit isolated upload Action8 runner")
	}
	if !regexp.MustCompile(`^D:\\kelin-go-runtime\\album-upload-action-[a-f0-9]{32}$`).MatchString(run) {
		t.Fatal("unexpected Action8 run")
	}
	evidence := filepath.Join(run, "http-evidence")
	if err := os.Mkdir(evidence, 0700); err != nil {
		t.Fatal(err)
	}
	x := legacy.TextFromString
	now := time.Date(2026, 11, 11, 12, 34, 56, 0, legacy.Shanghai())
	for _, name := range []string{"F-unbound", "F-custom", "S-custom", "S-guest-shared-body", "S-viewer-progress", "S-progress-error", "S-tip-end", "S-snapshot-reuse", "S-late-viewer"} {
		t.Run(name, func(t *testing.T) {
			report := map[string]any{"name": name, "real_database_tested": false, "real_http_server_tested": false, "visitor_lifecycle_tested": false, "verified": false}
			uploadActionEvidence(t, evidence, name, report)
			if name == "S-tip-end" || name == "S-snapshot-reuse" || name == "S-late-viewer" {
				flow, mock, resolved := uploadActionMockFlow(t, now)
				f, err := flow.albumUploadReferenceFlow()
				if err != nil {
					t.Fatal(err)
				}
				s := auth.NewWAPAlbumUploadState(x("saved"), nil)
				base, frame := f.bindAlbumUploadViewer(context.Background(), s, auth.WAPHomepageSteps{})
				if frame.page.WAPLoadBodyState != s.WAPLoadBodyState {
					t.Fatal("upload body copied instead of shared")
				}
				h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
				tips := 0
				base.Body.ShowTip = func(message, back legacy.Text) error {
					tips++
					if !strings.Contains(message.String(), "coin:5") || len(back) != 0 {
						t.Fatal(message, back)
					}
					if name == "S-tip-end" {
						return h.End()
					}
					return nil
				}
				page := f.bindAlbumUploadAction(context.Background(), frame, base, auth.WAPAlbumUploadPageSteps{})
				// These values arrive after binding, as they do in LoadBody.
				s.SiteID, s.UserID, s.Nickname, s.IP, s.Site = x("1000"), x("42"), x("viewer"), x("ip"), uploadActionSite()
				viewer := auth.NewWAPReferenceUserInfoUser()
				viewer.ActionTime, viewer.ActionState = now, x("0")
				frame.viewer = viewer
				if name == "S-late-viewer" {
					viewer.ActionState = x("1")
				}
				repeats := 1
				if name == "S-snapshot-reuse" {
					repeats = 2
				}
				for i := 0; i < repeats; i++ {
					mock.ExpectExec(uploadActionProgressSQL).WithArgs(int64(1000), int64(42), int32(8)).WillReturnResult(sqlmock.NewResult(0, 1))
					if name != "S-late-viewer" {
						mock.ExpectQuery(uploadActionCountSQL).WithArgs(int64(1000), int64(42)).WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow("1"))
						mock.ExpectExec(uploadActionRewardSQL).WithArgs(int64(5), int64(6), int64(1000), int64(42)).WillReturnResult(sqlmock.NewResult(0, 1))
						mock.ExpectExec(uploadActionBankSQL).WithArgs(int64(1000), int64(42), "\u5b8c\u6210\u4efb\u52a1", "5", int64(42), "viewer", "\u5b8c\u6210\u65f6\u95f4[2026/11/11 12:34:56]", "ip", int64(42), int64(1000)).WillReturnResult(sqlmock.NewResult(1, 1))
					}
					err = page.ActionUserDo(8)
					if name == "S-tip-end" {
						if !errors.Is(err, ErrWAPHomepageResponseEnded) || !h.ended {
							t.Fatal("Action tip did not terminate", err)
						}
					} else if err != nil {
						t.Fatal(err)
					}
				}
				wantTips := repeats
				if name == "S-late-viewer" {
					wantTips = 0
				}
				if tips != wantTips || frame.viewer != viewer || name != "S-late-viewer" && viewer.ActionState.String() != "0" {
					t.Fatal("prepared snapshot changed", tips, viewer.ActionState)
				}
				for _, value := range *resolved {
					if value != "upload-instance" {
						t.Fatal("wrong upload static connection", value)
					}
				}
				report["verified"] = true
				report["tip_calls"] = tips
				report["action_calls"] = repeats
				report["snapshot_reloaded"] = false
				return
			}
			generated, rejects := 0, 0
			runtime := albumUploadHTTPRuntime(t, strings.HasPrefix(name, "S-"), &generated, &rejects)
			var mock sqlmock.Sqlmock
			var resolved *[]string
			if name == "S-viewer-progress" || name == "S-progress-error" {
				flow, m, r := uploadActionMockFlow(t, now)
				flow.Sessions = runtime.Sessions
				runtime.LegacyFlow, mock, resolved = flow, m, r
			}
			s := auth.NewWAPAlbumUploadState(x("saved"), nil)
			h, w := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
			calls := 0
			marker := errors.New("Action8 progress failure")
			page := auth.WAPAlbumUploadPageSteps{IsPending: func(err error) bool { return err == marker }}
			if strings.HasSuffix(name, "custom") {
				page.ActionUserDo = func(id int32) error {
					if id != 8 {
						t.Fatal(id)
					}
					calls++
					return nil
				}
			}
			renders := 0
			err := runtime.dispatchAlbumUploadHTTP(h, s, page, &wapAlbumUploadHTTPHooks{
				Load: func(current *auth.WAPAlbumUploadState, base auth.WAPHomepageSteps, bound auth.WAPAlbumUploadPageSteps) error {
					if current != s || !bound.IsPending(marker) {
						t.Fatal("custom guard lost")
					}
					s.SiteID, s.UserID = x("1000"), x("0")
					if name == "F-unbound" {
						if bound.ActionUserDo != nil {
							t.Fatal("F gained S action")
						}
						return nil
					}
					if bound.ActionUserDo == nil {
						t.Fatal("Action8 not bound before Load")
					}
					if name == "S-viewer-progress" || name == "S-progress-error" {
						s.UserID = x("42")
						owner, err := runtime.WAPBLL.NewUserBLL(x("viewer-instance"))
						if err != nil {
							return err
						}
						// Match the production view shape without executing any local SQL.
						mock.ExpectQuery("SELECT * FROM (SELECT u.userid,u.HangBiaoShi,u.siteid,u.username,u.nickname,u.password,u.managerlvl,u.sex,u.age,u.shenggao,u.tizhong,u.xingzuo,u.aihao,u.fenfuo,u.zhiye,u.city,u.mobile,u.email,u.money,u.moneyname,u.moneyregular,u.RegTime,u.LastLoginIP,u.LastLoginTime,u.LoginTimes,u.LockUser,u.headimg,u.remark,u.MaxPerPage_Content,u.SessionTimeout,u.MailServerUserName,u.isCheck,u.endTime,u.SidTimeOut,u.myBankMoney,u.myBankTime,u.chuiNiu,u.expR,u.RMB,u.ZoneCount,DATEDIFF(?,u.myBankTime) AS dtimes,CASE WHEN EXISTS (SELECT 1 FROM fcount f WHERE f.userid=u.userid) THEN '1' ELSE '0' END AS isonline,IFNULL(s.subclassName,'') AS idname,u.bbsCount,u.bbsReCount,u.actionTime,u.actionState,u.TJCount FROM `user` u LEFT OUTER JOIN wap2_smallType s ON u.SessionTimeout=s.id) AS UserVO_View WHERE siteid=? AND userid=? LIMIT 1").WithArgs("2026-11-11", int64(1000), int64(42)).WillReturnRows(uploadActionRows(now))
						model, err := base.Body.User.LookupUser(owner, x("42"), x("1000"))
						if err != nil {
							return err
						}
						s.User = model
						nickname, err := bound.ModelText(model, "nickname")
						if err != nil || nickname.String() != "viewer" {
							t.Fatal(nickname, err)
						}
						e := mock.ExpectExec(uploadActionProgressSQL).WithArgs(int64(1000), int64(42), int32(8))
						if name == "S-progress-error" {
							e.WillReturnError(marker)
						} else {
							e.WillReturnResult(sqlmock.NewResult(0, 1))
						}
					}
					return bound.ActionUserDo(8)
				},
				Render: func(*auth.WAPAlbumUploadState, render.WAPAlbumUploadRenderSteps) (bool, error) {
					renders++
					return false, h.Write(x("action-bound"))
				},
			})
			if name == "S-progress-error" {
				if !errors.Is(err, marker) || renders != 0 {
					t.Fatal("action failure normalized", err, renders)
				}
			} else if err != nil || renders != 1 || w.Body.String() != "action-bound" {
				t.Fatal(err, renders, w.Body.String())
			}
			wantCalls := 0
			if strings.HasSuffix(name, "custom") {
				wantCalls = 1
			}
			if calls != wantCalls || generated != 1 || rejects != 0 {
				t.Fatal("custom/default/Session binding", calls, generated, rejects)
			}
			if resolved != nil && !slices.Equal(*resolved, []string{"viewer-instance", "upload-instance"}) {
				t.Fatal("same viewer/selected flow changed", *resolved)
			}
			report["verified"] = true
			report["custom_action_calls"] = calls
			report["render_calls"] = renders
		})
	}
}
