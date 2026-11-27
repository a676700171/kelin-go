package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPHomepageBoundDataAndTwoChargeEdges(t *testing.T) {
	for _, stage := range []string{"ok", "child", "factory", "lookup", "css", "charge1", "charge2", "convert", "visit"} {
		t.Run(stage, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			text := legacy.TextFromString
			stop := errors.New("bound edge failure")
			expect := mock.ExpectQuery(regexp.QuoteMeta(wapChildListQuery)).WithArgs(int64(1000), int64(7))
			if stage == "child" {
				expect.WillReturnError(stop)
			} else {
				expect.WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"}))
			}
			if stage != "child" && stage != "factory" && stage != "charge1" {
				e := mock.ExpectQuery(regexp.QuoteMeta(webTemplateByID)).WithArgs(int64(1000), int64(42))
				if stage == "lookup" {
					e.WillReturnError(stop)
				} else {
					e.WillReturnRows(sqlmock.NewRows(strings.Split(webTemplateColumns, ",")).AddRow("1000", "42", "[view]-[view]", "<head></head>", "unused-view3", "unused-config3", "unused4", "unused4-config", "unused-view4", "unused-config4", "0", "2024-02-29 12:34:56", "0"))
					css := mock.ExpectQuery(regexp.QuoteMeta(webCSSByID)).WithArgs(int64(1000), int64(10))
					if stage == "css" {
						css.WillReturnError(stop)
					} else {
						css.WillReturnRows(sqlmock.NewRows([]string{"style"}).AddRow("<style>bound</style>"))
					}
				}
			}
			body := append(text("seed:"), 0xd800)
			wml := &auth.WAPWMLContext{}
			s := &auth.WAPLoadBodyState{SIDReadState: &auth.SIDReadState{Ver: text("3"), SiteID: text("1000"), CS: text("10"), UserID: text("1")}, ClassID: text("7"), Class: &auth.WAPClassModel{ClassID: 42, ParentID: 19, Name: text("title"), TypePath: text("null/index.aspx"), SiteImg: text("NetImages/no.gif"), Introduce: text(""), DownTip: text("")}, Body: &body, WML: wml, HTTPStart: text("http://site.test/"), Output: text("initial")}
			charges, converts, visits := 0, 0, 0
			page := auth.WAPLiveIndexSteps{
				OpenCache: func() (legacy.Text, error) { return text("0"), nil },
				Query:     func() (legacy.Text, error) { return text("query"), nil },
				Charge: func(key, query, back legacy.Text) error {
					charges++
					if key.String() != "CLASS7" || query.String() != "query" || back.String() != "wapindex.aspx?siteid=1000&amp;classid=19" {
						t.Fatal("charge inputs differ")
					}
					if stage == "charge"+strconv.Itoa(charges) {
						return stop
					}
					return nil
				},
				Convert: func(value legacy.Text, context *auth.WAPWMLContext) (legacy.Text, error) {
					converts++
					if context != wml {
						t.Fatal("WML copied")
					}
					if stage == "convert" {
						return nil, stop
					}
					return value, nil
				},
				Visit: func(legacy.Text) error {
					visits++
					if stage == "visit" {
						return stop
					}
					return nil
				},
				Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) {
					t.Fatal("nonempty real template fell back to Top")
					return nil, nil
				},
			}
			web := auth.WAPLiveIndexWebSteps{OpenWeb: func() (legacy.Text, error) { return text("1"), nil }, Template: auth.WAPWebTemplateSteps{
				Config: func(legacy.Text) (legacy.Text, error) { return text("verified-test-config"), nil },
				Factory: func(legacy.Text) error {
					if stage == "factory" {
						return stop
					}
					return nil
				},
				IndexOf: func(source, value legacy.Text) (int, error) { return -1, nil },
			}}
			bound := (Users{DB: db, Timeout: time.Second}).BindWAPHomepageData(context.Background(), page, web)
			err = auth.LoadWAPLiveIndex(s, bound)
			if stage == "ok" {
				want := append(text("<head><style>bound</style></head>seed:"), 0xd800)
				want = append(want, text("-seed:")...)
				want = append(want, 0xd800)
				want = append(want, text("</body></html>")...)
				if err != nil || charges != 2 || converts != 1 || visits != 1 || s.Children != nil || !reflect.DeepEqual(s.Output, want) {
					t.Fatal("bound page differs", err, charges, converts, visits, s.Output)
				}
			} else {
				if !errors.Is(err, stop) {
					t.Fatal("edge failure bypassed", err)
				}
				if stage != "visit" && visits != 0 {
					t.Fatal("visit after failed edge")
				}
				if stage != "convert" && stage != "visit" && converts != 0 {
					t.Fatal("convert after failed edge")
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
