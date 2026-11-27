package auth

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

// Actual page/submission/write composition with default CLR leaf helpers and
// controlled SQL callbacks. No database, native scalar or HTTP claim is made.
func TestWAPRegistrationWritePageComposition(t *testing.T) {
	for _, failure := range []string{"", "welcome", "reward-pending", "invite"} {
		t.Run("failure="+failure, func(t *testing.T) {
			x := legacy.TextFromString
			q := newRegistrationPageProbe(t)
			q.sms.IsClose, q.s.CheckIPTime = 4, x("0")
			q.s.UserID, q.s.WML.UserID, q.s.TJ, q.s.IP = x("0"), x("0"), x(" +42 "), x("127.0.0.1")
			q.s.INFO, q.s.ERROR = x("before-info"), x("before-error")
			q.values = map[string]legacy.Text{
				"action": x("goadd"), "lice": x("yes"), "tousername": x("member7"), "tonickname": x("nickname"),
				"topassword": x("123456"), "tomobile": nil, "tosex": x("0"), "toemail": x("raw-email"),
				"codecheck": x("1234"), "codechecks": x("1234suffix"), "regcode": x(" code "),
			}
			q.s.Site = &WAPUserModel{
				Version: x(strings.Repeat("|", 29) + "profile"), MailServerPassWord: x("+ 9"), MaxPerPageContent: 100,
				MailServer: x(" welcome "), Nickname: x("owner"), SiteName: x("site"), SiteMoneyName: x("coins"),
				MoneyRegular: x("0|0|0|0|7"), LvlRegular: x("0|0|0|0|2"),
			}
			wantSQL := []string{
				"insert into [user] (siteid,username,nickname,password,managerlvl,sex,mobile,email,money,lastloginip,maxperpage_content,remark)values(1000,'member7','nickname','49BA59ABBE56E057','02','0','','raw-email','+ 9','127.0.0.1','100','profile');select @@IDENTITY",
				"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'owner','site \u6b22\u8fce\u60a8\uff01',' welcome ',77,1)",
				"update [user] set money=money+7,expR=expR+2 where userid= +42 ",
				"insert into wap_friends(siteid,userid,frienduserid,friendusername,friendnickname,rank,addtime,friendtype)values(1000, +42 ,77,'','nickname',0,getdate(),5)",
				"insert into wap_message(siteid,userid,nickname,title,content,touserid,issystem)values(1000,1000,'owner','\u65b0\u4f1a\u5458 nickname \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f977\u4e2acoins\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a2','\u63a8\u8350\u6210\u529f', +42 ,1)",
				"update user_regcode set userid=77 where siteid=1000 and regcode=' code '",
			}
			commandNames := []string{"insert-user", "welcome", "reward-pending", "friend", "reward-message", "invite"}
			var commands []string
			writeError := errors.New("original write exception")
			pendingError := registrationPending("unqualified reward adapter")
			connection, main := &struct{}{}, q.s.BLL
			boxed, err := legacy.ParseDecimal("77")
			if err != nil {
				t.Fatal(err)
			}
			w := WAPRegistrationWriteSteps{
				Connection: func(instance legacy.Text) (any, error) {
					if instance.String() != "saved" {
						t.Fatal("wrong derived instance")
					}
					return connection, nil
				},
				ExecuteScalar: func(owner any, kind int32, sql legacy.Text) (any, error) {
					if owner != connection || kind != 1 || q.s.UserID.String() != "0" {
						t.Fatal("first command identity/owner/order")
					}
					commands = append(commands, sql.String())
					return boxed, nil
				},
				ConvertInt64: func(value any) (int64, error) {
					if !reflect.DeepEqual(value, boxed) {
						t.Fatal("scalar was pre-parsed")
					}
					return 77, nil
				},
				UpdateSQL: func(owner any, sql legacy.Text) (int64, error) {
					if owner != main || q.s.UserID.String() != "77" {
						t.Fatal("continuation lost original page identity")
					}
					commands = append(commands, sql.String())
					step := commandNames[len(commands)-1]
					if step == failure {
						if failure == "reward-pending" {
							return 0, pendingError
						}
						return 0, writeError
					}
					return 0, nil
				},
			}
			p := WAPRegistrationSubmissionSteps{
				NewInviteBLL: func(legacy.Text) (any, error) { return main, nil },
				InviteUserID: func(any, legacy.Text) (int64, error) { return 0, nil },
				CheckIPTime: func(interval int64) (bool, error) {
					if interval != 0 {
						t.Fatal("wrong check interval")
					}
					return false, nil
				},
				IndexOf:        func(legacy.Text, legacy.Text) (int, error) { return -1, nil },
				UsernameExists: func(any, legacy.Text) (bool, error) { return false, nil },
				NicknameExists: func(any, legacy.Text, legacy.Text) (bool, error) { return false, nil },
				Write:          func(s *WAPRegistrationState) error { return WriteWAPRegistration(s, w) },
				ExceptionText: func(err error) (legacy.Text, error) {
					if !errors.Is(err, writeError) {
						t.Fatal("adapter pending entered original catch", err)
					}
					return x("raw-error"), nil
				},
				ErrorToString: func(value legacy.Text) (legacy.Text, error) { return value, nil },
			}
			q.p.ProcessSubmission = func(s *WAPRegistrationState) error { return ProcessWAPRegistrationSubmission(s, p) }
			frame, wml, css, sid, random := q.s.WAPLoadBodyState, q.s.WML, q.s.CSS, slices.Clone(q.s.SID), slices.Clone(q.s.R)
			err = LoadWAPRegistrationPage(q.s, q.p)
			info, pageError, tail := "before-info", "before-error", failure != "reward-pending"
			if failure == "" {
				info = "OK"
			} else {
				wantSQL = wantSQL[:slices.Index(commandNames, failure)+1]
				if tail {
					pageError = "raw-error"
				}
			}
			if tail && err != nil || !tail && !errors.Is(err, pendingError) || !slices.Equal(commands, wantSQL) {
				t.Fatal("write chain/error/SQL mismatch", err, commands, wantSQL)
			}
			if q.s.INFO.String() != info || q.s.ERROR.String() != pageError || (q.s.CheckCodeInfo.String() == "5432") != tail || q.s.RecentUsers != nil {
				t.Fatal("incorrect final state or mode-4 tail")
			}
			if q.s.UserID.String() != "77" || q.s.WML.UserID.String() != "0" || q.s.WAPLoadBodyState != frame || q.s.WML != wml || q.s.CSS != css || !slices.Equal(q.s.SID, sid) || !slices.Equal(q.s.R, random) {
				t.Fatal("original partial page identity/base context changed")
			}
		})
	}
}
