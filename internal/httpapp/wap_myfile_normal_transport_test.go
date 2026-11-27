package httpapp

import (
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

// This is controlled Page_Load/renderer/HTTP composition, not a live member
// login or database acceptance. Bootstrap, culture, chrome and Visit are
// fixtures; statistics and the bank write gate retain their production binders.
func TestWAPMyFileNormalPageRendererTransportAndBankGate(t *testing.T) {
	for _, version := range []string{"1", "2"} {
		for _, days := range []int64{29, 30} {
			name := "html-under30"
			if version == "1" {
				name = "wml-under30"
			}
			if days == 30 {
				name = strings.TrimSuffix(name, "under30") + "bank-pending"
			}
			t.Run(name, func(t *testing.T) {
				db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				resolves, visits, rendered := 0, 0, 0
				f := LegacyFlow{WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil), WAPBLL: &repository.WAPBLLRuntime{
					Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
						resolves++
						return &repository.WAPBLLConnection{CommandDB: db}, nil
					},
				}}
				h, w := bookAdminTransportHTTP()
				text := legacy.TextFromString
				s, err := auth.NewWAPMyFileState()
				if err != nil {
					t.Fatal(err)
				}
				user, site := auth.NewWAPUserModel(), auth.NewWAPUserModel()
				user.UserID, user.SiteID, user.Days = 23, 1000, days
				user.Username, user.Nickname, user.ManagerLevel = text("member"), text("member&name"), text("02")
				user.Money, user.MyBankMoney, user.Expr = 51, 0, 21
				user.RMB, err = legacy.ParseDecimal("1.005")
				if err != nil {
					t.Fatal(err)
				}
				site.Version, site.SiteRowRemark, site.SiteMoneyName = text(""), text("[myfile]"), text("coins")
				site.LvlNumer, site.LvlRegular = text("0_title_rank"), text("")
				bankRuntime := &repository.WAPBLLRuntime{Resolve: func(legacy.Text) (*repository.WAPBLLConnection, error) {
					return &repository.WAPBLLConnection{}, nil
				}}
				s.User, s.Site = user, site
				s.BLL, err = bankRuntime.NewUserBLL(text("transport-bank"))
				if err != nil {
					t.Fatal(err)
				}
				s.UserID, s.SiteID, s.ClassID = text("23"), text("1000"), text("42")
				s.SID, s.HTTPStart, s.Ver, s.Lang = text("member-sid"), text("http://wap.site.test/"), text(version), text("0")

				mock.ExpectQuery("SELECT COUNT(`id`) AS `0`,(SELECT COUNT(`id`) FROM `wap_message` WHERE `siteid`=? AND `touserid`=?) AS `1` FROM `wap_message` WHERE `siteid`=? AND `isnew`=1 AND `touserid`=?").WithArgs(int64(1000), int64(23), int64(1000), int64(23)).WillReturnRows(sqlmock.NewRows([]string{"0", "1"}).AddRow(2, 4))
				mock.ExpectQuery("SELECT COUNT(`id`) AS `0` FROM `wap_friends` WHERE `friendtype`=0 AND `userid`=?").WithArgs(int64(23)).WillReturnRows(sqlmock.NewRows([]string{"0"}).AddRow(7))
				err = f.loadMyFileHTTPWithHooks(h, s, &wapMyFileHTTPHooks{
					Load: func(current *auth.WAPMyFileState, base auth.WAPHomepageSteps, page auth.WAPMyFilePageSteps) error {
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s {
							t.Fatal("different page frame")
						}
						page.SiteDefault = func(legacy.Text, int32) (legacy.Text, error) { return text("0"), nil }
						page.Visit = func(value legacy.Text) error {
							if value.String() != "\u8fdb\u5165\u6211\u7684\u5730\u76d8\u3002" || s.GoodFriend.String() != "7" {
								t.Fatal("Visit moved before statistics", value, s.GoodFriend)
							}
							visits++
							return nil
						}
						return auth.LoadWAPMyFilePage(current, page)
					},
					Render: func(current *auth.WAPMyFileState, p render.WAPMyFileRenderSteps) (bool, error) {
						rendered++
						bookListLifecycleLocked(t, f.Sessions, true)
						if current != s || visits != 1 {
							t.Fatal("render before Page_Load completed")
						}
						p.WEB = func(legacy.Text) (legacy.Text, error) { return text(""), nil }
						p.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return text("TOP"), nil }
						p.Down = func(*auth.WAPWMLContext) (legacy.Text, error) { return text("DOWN"), nil }
						p.Convert = func(value legacy.Text, _ *auth.WAPWMLContext) (legacy.Text, error) { return value, nil }
						p.IndexOf = func(value, pattern legacy.Text) (int, error) {
							return strings.Index(value.String(), pattern.String()), nil
						}
						p.MyID = func(legacy.Text, legacy.Text) (legacy.Text, error) { return text("fixture-member"), nil }
						p.IDName = func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error) {
							return text("fixture-role"), nil
						}
						p.IDEndTime = func(int64, int64, legacy.CLRDateTimeValue, legacy.Text) (legacy.Text, error) {
							return text("fixture-end"), nil
						}
						p.IsClassAdmin = func(legacy.Text, legacy.Text) (bool, error) { return false, nil }
						return render.RenderWAPMyFile(current, p)
					},
				})
				bookListLifecycleLocked(t, f.Sessions, false)
				if resolves != 1 || s.MessageCount.String() != "2" || s.MessageAll.String() != "4" || s.GoodFriend.String() != "7" {
					t.Fatal("statistics provider/values", resolves, s.MessageCount, s.MessageAll, s.GoodFriend)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
				if days == 30 {
					if !errors.Is(err, auth.ErrWAPMyBankPending) || visits != 0 || rendered != 0 || w.Body.Len() != 0 || h.ended || w.Header().Get("Location") != "" || user.Nickname.String() != "member&name" {
						t.Fatal("bank gate was skipped or emitted success", err, visits, rendered, w.Body.String(), user.Nickname)
					}
					return
				}
				body := w.Body.String()
				if err != nil || visits != 1 || rendered != 1 || !h.ended || w.Code != 200 || !strings.HasPrefix(body, "TOP") || !strings.HasSuffix(body, "DOWN\r\n") {
					t.Fatal("normal output transport", err, visits, rendered, w.Code, body)
				}
				for _, part := range []string{
					"member\uff06name", "</a>:(2/4)", "</a>(7)", "\u6211\u7684ID: 23", "\u6211\u7684RMB:\uffe51.01",
					"bbs/modifyuserinfo.aspx?siteid=1000&amp;sid=member-sid", "waplogout.aspx?siteid=1000&amp;sid=member-sid",
					"bbs/FriendList.aspx?siteid=1000&amp;classid=0&amp;friendtype=4&amp;sid=member-sid",
					"backurl=myfile.aspx%3fsiteid%3d1000%26amp%3bclassid%3d42",
				} {
					if !strings.Contains(body, part) {
						t.Fatalf("original menu/statistic missing %q", part)
					}
				}
				if user.Nickname.String() != "member\uff06name" || strings.Contains(body, "[myfile]") || strings.Contains(body, "admin/basesitemodifywml.aspx") {
					t.Fatal("live nickname/placeholder/admin admission changed", user.Nickname, body)
				}
				if (version == "1") != strings.Contains(body, "<p>") || (version == "2") != strings.Contains(body, "<div class=\"welcome\">") {
					t.Fatal("original version wrappers changed", body)
				}
			})
		}
	}
}
