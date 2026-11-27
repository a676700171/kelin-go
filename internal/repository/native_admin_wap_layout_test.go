package repository

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestNativeAdminWAPLayoutChildrenFreshSQLExactProjectionAndNullResult(t *testing.T) {
	for _, branch := range []string{"empty", "rows", "null-id", "query-error"} {
		t.Run(branch, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			query := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminWAPLayoutChildrenSQL)).WithArgs(int64(1000), int64(7))
			rows := sqlmock.NewRows([]string{"classid", "classname", "typeid", "siterowremark", "ishidden", "smallimg", "rank", "typename", "typepath"})
			switch branch {
			case "rows":
				rows.AddRow("91", "[raw]", "4", "raw<br>[br]", "1", "icon.gif", "17", "module", "bbs/index.aspx").AddRow("92", nil, nil, nil, nil, nil, nil, nil, nil)
			case "null-id":
				rows.AddRow(nil, "name", nil, nil, nil, nil, nil, nil, nil)
			case "query-error":
				query.WillReturnError(errors.New("fresh SQL unavailable"))
			}
			if branch != "query-error" {
				query.WillReturnRows(rows)
			}
			children, err := nativeAdminWAPLayoutChildrenOnLease(context.Background(), conn, 1000, 7)
			if (err != nil) != (branch == "null-id" || branch == "query-error") {
				t.Fatal("query/mandatory ID failure changed", children, err)
			}
			if branch == "empty" && children != nil {
				t.Fatal("empty database result fabricated a nonnull list")
			}
			if branch == "rows" && (len(children) != 2 || children[0].ClassID != 91 || children[0].Name != "\uff3braw\uff3d" || children[0].RowRemark != "raw<br>[br]" || children[0].IsHidden != 1 || children[0].TypePath != "bbs/index.aspx" || children[0].Rank != 17 || children[1].ClassID != 92 || children[1].TypeID != 0 || children[1].IsHidden != 0 || children[1].Rank != 0) {
				t.Fatal("original nine-column row projection/order changed", children)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAdminWAPLayoutToggleOriginalValuesAndBothScopes(t *testing.T) {
	for _, class := range []int64{0, 71} {
		for _, values := range []string{"1", "", "0", " 1 ", "2"} {
			t.Run(strings.ReplaceAll(values, " ", "space")+"-"+strconv.FormatInt(class, 10), func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				conn, err := db.Conn(context.Background())
				if err != nil {
					t.Fatal(err)
				}
				defer conn.Close()
				flag := int64(1)
				if values == "1" {
					flag = 0
				}
				if class == 0 {
					mock.ExpectExec(regexp.QuoteMeta("UPDATE `user` SET `sitelistflag`=? WHERE `userid`=?")).WithArgs(flag, int64(1000)).WillReturnResult(sqlmock.NewErrorResult(errors.New("must not read scalar/rowcount")))
				} else {
					mock.ExpectExec(regexp.QuoteMeta("UPDATE `class` SET `sitelist`=? WHERE `classid`=? AND `userid`=?")).WithArgs(flag, int64(71), int64(1000)).WillReturnResult(sqlmock.NewResult(0, 0))
				}
				out, err := nativeAdminWAPLayoutToggleOnLease(context.Background(), conn, 1000, class, values)
				if err != nil || !out.Started || !out.Completed || !out.RetryForbidden || out.SiteList != flag {
					t.Fatal("toggle normalized original values or required matched-one", out, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestNativeAdminWAPLayoutPositionReusesOriginalParameterPlanAndErrorPrefix(t *testing.T) {
	for _, branch := range []string{"root", "class", "truncation", "result-error"} {
		t.Run(branch, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			conn, err := db.Conn(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			class, position := int64(71), legacy.TextFromString("left")
			if branch == "root" {
				class = 0
			}
			if branch == "truncation" {
				position = legacy.TextFromString(strings.Repeat("x", 51))
			}
			plan, err := ParseWapIndexEditPositionPlan(auth.BuildWapIndexEditPositionCommand(nil, 1000, class, position))
			if err != nil {
				t.Fatal(err)
			}
			exec := mock.ExpectExec(regexp.QuoteMeta(plan.Query))
			if class == 0 {
				exec.WithArgs("left", int64(1000))
			} else if branch == "truncation" {
				exec.WithArgs(strings.Repeat("x", 51), int64(1000), int64(71))
			} else {
				exec.WithArgs("left", int64(1000), int64(71))
			}
			switch branch {
			case "truncation":
				exec.WillReturnError(&mysql.MySQLError{Number: 1406, Message: "position too long"})
			case "result-error":
				exec.WillReturnResult(sqlmock.NewErrorResult(errors.New("affected count unavailable")))
			default:
				exec.WillReturnResult(sqlmock.NewResult(0, 0))
			}
			out, err := nativeAdminWAPLayoutPositionOnLease(context.Background(), conn, plan)
			failure := branch == "truncation" || branch == "result-error"
			if !out.Started || !out.RetryForbidden || out.Completed == failure || (err != nil) != failure {
				t.Fatal("position execution/result prefix retried or relabeled", out, err)
			}
			if branch == "truncation" {
				var converted *WapIndexEditPositionTruncation
				if !errors.As(err, &converted) {
					t.Fatal("original assignment error mapping lost", err)
				}
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
