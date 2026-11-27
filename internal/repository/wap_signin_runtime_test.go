package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPSigninRuntimeComposition(t *testing.T) {
	for _, branch := range []string{"New", "FengYun"} {
		t.Run(branch, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			runtime := NewWAPBLLRuntimeWithCommands(Users{}, db, nil)
			bll, err := runtime.NewSigninBLL(legacy.TextFromString("kelinkWAP_Check"))
			if err != nil || bll == nil {
				t.Fatal("actual lazy factory", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("constructor performed SQL", err)
			}
			table, key := "wap_qiandao", "ID"
			columns := []string{"ID", "userid", "content", "date", "siteid", "hangbiaoshi"}
			if branch == "FengYun" {
				table, key = "wap_qiandao_total", "Total"
				columns = []string{"ID", "userid", "Total", "LastSigninTime", "siteid", "hangbiaoshi"}
			}
			projection := "`ID` AS `ID`,`userid` AS `userid`,`content` AS `content`,`date` AS `date`,`siteid` AS `siteid`,`hangbiaoshi` AS `hangbiaoshi`"
			if branch == "FengYun" {
				projection = "`ID` AS `ID`,`userid` AS `userid`,`Total` AS `Total`,`LastSigninTime` AS `LastSigninTime`,`siteid` AS `siteid`,`hangbiaoshi` AS `hangbiaoshi`"
			}
			forward, reverse := "`"+key+"` DESC,`hangbiaoshi` ASC", "`"+key+"` ASC,`hangbiaoshi` DESC"
			query := "SELECT * FROM (SELECT * FROM (SELECT " + projection + " FROM `" + table + "` WHERE `siteid`=CAST(? AS DECIMAL(38,0)) ORDER BY " + forward + " LIMIT ?) AS `_signin_first` ORDER BY " + reverse + " LIMIT ?) AS `_signin_last` ORDER BY " + forward
			mock.ExpectQuery("SELECT COUNT(*) FROM `" + table + "` WHERE `siteid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"COUNT(*)"}).AddRow(1))
			rows := sqlmock.NewRows(columns)
			if branch == "New" {
				rows.AddRow(21, 101, "fixture-body", "2026-11-12 13:14:15.003", 1000, 0)
			} else {
				rows.AddRow(22, 101, 7, "2026-11-12 13:14:15.003", 1000, 0)
			}
			mock.ExpectQuery(query).WithArgs("1000", int32(3), int32(1)).WillReturnRows(rows)
			mock.ExpectQuery("select nickname,password,moneyname from `user` where userid=? limit 1").WithArgs(int64(101)).WillReturnRows(sqlmock.NewRows([]string{"nickname", "password", "moneyname"}).AddRow("name&raw", "p", nil))
			if branch == "New" {
				mock.ExpectQuery("select Total,LastSigninTime from wap_qiandao_total where userid=? limit 1").WithArgs(int64(101)).WillReturnRows(sqlmock.NewRows([]string{"Total", "LastSigninTime"}).AddRow(7, nil))
			}
			var reads []string
			steps := bll.BindPage(auth.WAPSigninPageSteps{
				GetRequestValue: func(name string) (legacy.Text, error) {
					reads = append(reads, name)
					return legacy.Text{}, nil
				},
				FormGet: func(name string) (legacy.Text, error) {
					reads = append(reads, "form:"+name)
					return nil, nil
				},
				ParseInt64: legacy.ParseCLRInt64ZhCN, CheckCurrpage: auth.WAPCheckCurrentPage,
			}, auth.WAPSigninListOptionsZhCN())
			load := auth.LoadWAPSigninNewPage
			write := auth.RenderWAPSigninNewPage
			if branch == "FengYun" {
				load, write = auth.LoadWAPSigninFengYunPage, auth.RenderWAPSigninFengYunPage
			}
			ctx := context.Background()
			page, err := load(ctx, auth.WAPSigninPageInput{SiteID: legacy.TextFromString("1000"), Size: 3}, steps)
			if err != nil || page == nil || len(page.Models) != 1 || page.Total != 1 || page.Page != 1 || page.Size != 3 ||
				!reflect.DeepEqual(reads, []string{"page", "form:page", "getTotal"}) {
				t.Fatal("Page -> saved BLL -> actual repository -> mapper", page, reads, err)
			}
			images := 0
			renderSteps := bll.BindRender(auth.WAPSigninRenderSteps{
				ManagerLevel: func() (legacy.Text, error) { return legacy.TextFromString("02"), nil },
				ListCount:    func(v []*auth.WAPSigninModel) (int32, error) { return int32(len(v)), nil },
				ListItem:     func(v []*auth.WAPSigninModel, i int32) (*auth.WAPSigninModel, error) { return v[i], nil },
				ImgUBB: func(value legacy.Text) (legacy.Text, error) {
					images++
					return append(legacy.TextFromString("image:"), value...), nil
				},
				Int64Text: legacy.FormatCLRMembershipInt64ZhCN, ObjectConcat: legacy.ConcatCLRVisitBoxesZhCN,
				PageCount: auth.WAPSigninPageCountCLR2X64,
			}, auth.WAPSigninReadQueryOptions{Dataset: auth.WAPSigninSparseDatasetOptions{Formatting: auth.WAPCounterFormattingZhCN()}})
			out, err := write(ctx, auth.WAPSigninRenderInput{SiteID: legacy.TextFromString("1000"), SID: legacy.TextFromString("raw&sid"),
				Action: legacy.TextFromString("Page"), Mod: legacy.TextFromString(branch), Page: page.Page, Total: page.Total, Size: page.Size,
				Models: page.Models, Rows: legacy.Text{}, Pager: legacy.Text{}}, renderSteps)
			if err != nil || out == nil {
				t.Fatal("renderer -> same saved BLL reads", err)
			}
			want := "<a href=\"/bbs/userinfo.aspx?siteid=1000&amp;touserid=101&amp;sid=raw&sid\">name&raw</a>(7\u5929):image:fixture-body(2026/11/12 13:14:15)<br />"
			wantImages := 1
			if branch == "FengYun" {
				want = "Top1.<a href=\"/bbs/userinfo.aspx?siteid=1000&amp;touserid=101&amp;sid=raw&sid\">name&raw</a>(\u8fde\u7eed7\u5929)<br />"
				wantImages = 0
			}
			if out.Rows.String() != want || out.Pager.String() != "\u5171 1 \u6761,\u7b2c 1/1\u9875<br />" || out.PageCount != 1 || images != wantImages {
				t.Fatalf("assembled output differs: rows=%q pager=%q images=%d", out.Rows.String(), out.Pager.String(), images)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal("missing/reordered/excess query", err)
			}
		})
	}
	t.Run("saved-owner-and-constructor-failure", func(t *testing.T) {
		r := NewWAPBLLRuntimeWithCommands(Users{}, nil, nil)
		key := legacy.TextFromString("kelinkWAP_Check")
		first, err := r.NewSigninBLL(key)
		if err != nil {
			t.Fatal(err)
		}
		second, err := r.NewSigninBLL(key)
		if err != nil || first.dal == second.dal || first.dal.page == second.dal.page || first.dal.page.Class == second.dal.page.Class ||
			first.dal.page.User == second.dal.page.User || first.dal.connection != second.dal.connection || first.dal.page.BLL != nil ||
			first.dal.page.Site != nil || first.dal.page.UserID.String() != "0" || len(first.dal.page.SiteID) != 0 || r.last.Load() != nil {
			t.Fatal("fresh PageWap fields/saved provider/independent statics", err)
		}
		marker := errors.New("provider marker")
		r.Resolve = func(instance legacy.Text) (*WAPBLLConnection, error) {
			if r.signinLast.Load() == nil || (*r.signinLast.Load()).String() != instance.String() {
				t.Fatal("static assignment did not precede provider")
			}
			return nil, marker
		}
		failed, err := r.NewSigninBLL(legacy.TextFromString("failing-instance"))
		if failed != nil || !errors.Is(err, marker) || (*r.signinLast.Load()).String() != "failing-instance" || first.dal.instance.String() != "kelinkWAP_Check" ||
			first.dal.read.Connection != first.dal.connection || first.dal.list.Connection != first.dal.connection {
			t.Fatal("failed constructor rewrote old saved DAL or rolled back static", err)
		}
	})
}
