// Staged tests: run only after the parent integrates the repository draft.
package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func nativeAdminDirectForumMock(t *testing.T) (NativeAdminDirectForumRepository, sqlmock.Sqlmock) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = db.Close()
	})
	return NativeAdminDirectForumRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}, mock
}

func nativeAdminDirectForumDDL(t *testing.T, table string) string {
	t.Helper()
	switch table {
	case "wap_bbs":
		return onlineBBSViewSchema(t)
	case "class":
		return linkReturnCurrentClassFixture(t)
	case "systype":
		return linkClassConfigAllFixtureDDL(t, "testdata/wap_link_configall_current_systype_ddl.txt")
	default:
		t.Fatal("unknown fixture table")
		return ""
	}
}

func expectNativeAdminDirectForumGuard(t *testing.T, mock sqlmock.Sqlmock, joined bool) {
	t.Helper()
	expectNativeAdminDirectBinding(mock)
	tables := []string{"wap_bbs", "class"}
	if joined {
		tables = append(tables, "systype")
	}
	for _, table := range tables {
		mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`")).WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(table, nativeAdminDirectForumDDL(t, table)))
	}
}

func nativeAdminDirectForumTestPost(id int64) []driver.Value {
	return []driver.Value{id, int64(1000), int64(7), "title <tag>", "author", "1003", "forum", ",1001,", "2026-11-15 01:02:03", "original lock reason", int64(2), int64(3), int64(0), int64(0), int64(0), int64(0)}
}

func expectNativeAdminDirectForumList(mock sqlmock.Sqlmock, filter AdminForumFilter, total int64, size int, offset int64, records ...[]driver.Value) {
	_, where, args, err := nativeAdminDirectForumFilter(1000, filter)
	if err != nil {
		panic("invalid test filter")
	}
	values := make([]driver.Value, len(args))
	for i := range args {
		values[i] = args[i]
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE " + where)).WithArgs(values...).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total))
	values = append(values, int64(size), offset)
	rows := sqlmock.NewRows(nativeAdminDirectForumColumns)
	for _, record := range records {
		rows.AddRow(record...)
	}
	mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeAdminDirectForumProjection + adminForumJoin + " WHERE " + where + " ORDER BY b.`id` DESC LIMIT ? OFFSET ?")).WithArgs(values...).WillReturnRows(rows)
}

func TestNativeAdminDirectForumInvalidStopsBeforeLease(t *testing.T) {
	opens := 0
	db := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("invalid input reached connection")
	})
	r := NativeAdminDirectForumRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}
	for _, site := range []int64{0, -1} {
		if _, err := r.Classes(context.Background(), site); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("invalid class site admitted", err)
		}
		if _, err := r.List(context.Background(), site, AdminForumFilter{}); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("invalid list site admitted", err)
		}
	}
	invalidStorage := string([]byte{0xff})
	for _, filter := range []AdminForumFilter{{ClassID: -1}, {Status: "active;DELETE"}, {Keyword: strings.Repeat("x", 201)}, {Keyword: string([]byte{0xff})}, {StorageKeyword: &invalidStorage}, {Restricted: true, AllowedClasses: []int64{0}}, {Restricted: true, AllowedClasses: []int64{-1}}} {
		if _, err := r.List(context.Background(), 1000, filter); !errors.Is(err, ErrAdminForumInput) {
			t.Fatal("invalid filter admitted", err)
		}
	}
	if _, err := r.Classes(nil, 1000); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal("nil context reached class lease", err)
	}
	if _, err := r.List(nil, 1000, AdminForumFilter{}); !errors.Is(err, ErrNativeAdminDirectPool) {
		t.Fatal("nil context reached list lease", err)
	}
	if opens != 0 {
		t.Fatal("invalid inputs reached DB", opens)
	}
}

func TestNativeAdminDirectForumBindingAndCompleteMetadataBeforeData(t *testing.T) {
	for _, scenario := range []string{"binding", "old33", "bbs_type", "bbs_key", "class_type", "class_key", "systype_type", "systype_key", "table_name", "DDL_query"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			if scenario == "binding" {
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("wrong binding"))
			} else {
				expectNativeAdminDirectBinding(mock)
				for _, table := range []string{"wap_bbs", "class", "systype"} {
					ddl, name, reject := nativeAdminDirectForumDDL(t, table), table, false
					switch {
					case scenario == "old33" && table == "wap_bbs":
						ddl = nativeForumDetailWitness(t, "mysql_wap_bbs_xinuhan_ddl.txt")
						reject = true
					case scenario == "bbs_type" && table == "wap_bbs":
						ddl = strings.Replace(ddl, "`book_click` bigint", "`book_click` bigint unsigned", 1)
						reject = true
					case scenario == "bbs_key" && table == "wap_bbs":
						ddl = strings.Replace(ddl, "UNIQUE KEY `PK_id`", "KEY `PK_id`", 1)
						reject = true
					case scenario == "class_type" && table == "class":
						ddl = strings.Replace(ddl, "`classid` bigint", "`classid` int", 1)
						reject = true
					case scenario == "class_key" && table == "class":
						ddl = strings.Replace(ddl, "PRIMARY KEY", "KEY", 1)
						reject = true
					case scenario == "systype_type" && table == "systype":
						ddl = strings.Replace(ddl, "`typepath` varchar(1000)", "`typepath` varchar(999)", 1)
						reject = true
					case scenario == "systype_key" && table == "systype":
						ddl = strings.Replace(ddl, "PRIMARY KEY", "KEY", 1)
						reject = true
					case scenario == "table_name" && table == "wap_bbs":
						name = "not_wap_bbs"
						reject = true
					}
					e := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + table + "`"))
					if scenario == "DDL_query" {
						e.WillReturnError(errors.New("DDL visibility unavailable"))
						break
					}
					e.WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(name, ddl))
					if reject {
						break
					}
				}
			}
			if out, err := r.Classes(context.Background(), 1000); err == nil || len(out) != 0 {
				t.Fatal("unproven metadata reached class data", err)
			}
		})
	}
}

func TestNativeAdminDirectForumClassesExactSiteModuleAndProjection(t *testing.T) {
	r, mock := nativeAdminDirectForumMock(t)
	expectNativeAdminDirectForumGuard(t, mock, true)
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectForumClassesSQL)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "classname", "adminusername", "userid"}).AddRow(7, "forum <original>", ",1001,1002,", 1000).AddRow(8, "", "", 1000))
	out, err := r.Classes(context.Background(), 1000)
	if err != nil || len(out) != 2 || out[0] != (AdminForumClass{ID: 7, Name: "forum <original>", Admin: ",1001,1002,"}) || out[1].ID != 8 {
		t.Fatal("class candidate data/site/module/order changed", err, out)
	}
}

func TestNativeAdminDirectForumClassesRejectsAmbiguousScopeAndReadErrors(t *testing.T) {
	for _, scenario := range []string{"projection", "wrong_site", "zero_id", "duplicate", "order", "unicode", "query", "row"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			expectNativeAdminDirectForumGuard(t, mock, true)
			e := mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectForumClassesSQL)).WithArgs(int64(1000))
			if scenario == "query" {
				e.WillReturnError(errors.New("class read failed"))
			} else if scenario == "projection" {
				e.WillReturnRows(sqlmock.NewRows([]string{"classid"}).AddRow(7))
			} else {
				id, site, name := int64(7), int64(1000), "forum"
				if scenario == "zero_id" {
					id = 0
				}
				if scenario == "wrong_site" {
					site = 2000
				}
				if scenario == "unicode" {
					name = string([]byte{0xff})
				}
				rows := sqlmock.NewRows([]string{"classid", "classname", "adminusername", "userid"}).AddRow(id, name, ",1001,", site)
				if scenario == "duplicate" {
					rows.AddRow(id, name, ",1001,", site)
				}
				if scenario == "order" {
					rows.AddRow(6, name, ",1001,", site)
				}
				if scenario == "row" {
					rows.RowError(0, errors.New("class row failed"))
				}
				e.WillReturnRows(rows)
			}
			if out, err := r.Classes(context.Background(), 1000); err == nil || len(out) != 0 {
				t.Fatal("bad class read returned records", err)
			}
		})
	}
}

func TestNativeAdminDirectForumListPreservesStorageStatusAndPermissions(t *testing.T) {
	r, mock := nativeAdminDirectForumMock(t)
	storage := strings.Repeat("&lt;", 60) + "%_O'Reilly"
	filter := AdminForumFilter{Keyword: "raw<keyword>", StorageKeyword: &storage, Status: "pending", ClassID: 7, Page: 999, PageSize: 10, Restricted: true, AllowedClasses: []int64{7, 8}}
	where, args, err := adminForumWhere(1000, filter)
	if err != nil || !strings.Contains(where, "b.`book_classid` IN (?,?)") || args[2] != "%"+storage+"%" {
		t.Fatal("test filter no longer follows existing storage semantics")
	}
	expectNativeAdminDirectForumGuard(t, mock, false)
	post := nativeAdminDirectForumTestPost(91)
	post[14] = int64(1)
	post[8] = "2026-11-15 01:02:03.123456"
	expectNativeAdminDirectForumList(mock, filter, 11, 10, 10, post)
	out, err := r.List(context.Background(), 1000, filter)
	if err != nil || out.Total != 11 || out.Pages != 2 || out.Page != 2 || out.PageSize != 10 || len(out.Posts) != 1 || out.Posts[0].Date != "2026-11-15 01:02:03" || out.Posts[0].Check != 1 {
		t.Fatal("scoped list count/page/display/status changed", err, out)
	}
	if filter.StorageKeyword != &storage || storage != strings.Repeat("&lt;", 60)+"%_O'Reilly" || !slices.Equal(filter.AllowedClasses, []int64{7, 8}) {
		t.Fatal("caller-owned filter changed")
	}
}

func TestNativeAdminDirectForumListAllStatusPredicatesRemainExact(t *testing.T) {
	for _, status := range []string{"", "active", "pending", "published", "locked", "top", "good", "deleted"} {
		t.Run(status, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			filter := AdminForumFilter{Status: status}
			post := nativeAdminDirectForumTestPost(91)
			switch status {
			case "pending":
				post[14] = int64(1)
			case "locked":
				post[15] = int64(1)
			case "top":
				post[12] = int64(2)
			case "good":
				post[13] = int64(1)
			case "deleted":
				post[14] = int64(2)
			}
			expectNativeAdminDirectForumGuard(t, mock, false)
			expectNativeAdminDirectForumList(mock, filter, 1, 20, 0, post)
			if out, err := r.List(context.Background(), 1000, filter); err != nil || len(out.Posts) != 1 {
				t.Fatal("existing status semantics changed", status, err)
			}
		})
	}
}

func TestNativeAdminDirectForumListRetainsEmptyNullableDisplayWithoutInventedDate(t *testing.T) {
	r, mock := nativeAdminDirectForumMock(t)
	expectNativeAdminDirectForumGuard(t, mock, false)
	post := nativeAdminDirectForumTestPost(91)
	post[2] = int64(0)
	for _, i := range []int{3, 4, 5, 6, 7, 8, 9} {
		post[i] = ""
	}
	for _, i := range []int{10, 11, 12, 13, 14, 15} {
		post[i] = int64(0)
	}
	expectNativeAdminDirectForumList(mock, AdminForumFilter{}, 1, 20, 0, post)
	out, err := r.List(context.Background(), 1000, AdminForumFilter{})
	if err != nil || len(out.Posts) != 1 || out.Posts[0].ClassID != 0 || out.Posts[0].Date != "" || out.Posts[0].Title != "" || out.Posts[0].Replies != 0 || out.Posts[0].Clicks != 0 {
		t.Fatal("source NULL/orphan display semantics were invented", err, out)
	}
}

func TestNativeAdminDirectForumListPaginationAndEmptyRestrictedScope(t *testing.T) {
	for _, scenario := range []string{"empty", "empty_permission", "default_negative", "max_size", "last_page", "huge_count"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			filter, total, size, offset, page, pages := AdminForumFilter{}, int64(0), 20, int64(0), 1, 1
			switch scenario {
			case "empty_permission":
				filter.Restricted = true
			case "default_negative":
				filter.Page, filter.PageSize = -1, -1
				total = 1
			case "max_size":
				filter.PageSize = 999
				size, total = 100, 1
			case "last_page":
				filter.Page, filter.PageSize = 999, 10
				total, size, offset, page, pages = 11, 10, 10, 2, 2
			case "huge_count":
				filter.Page, filter.PageSize = 1, 100
				total, size = math.MaxInt64, 100
				pages = int(total/100 + 1)
			}
			expectNativeAdminDirectForumGuard(t, mock, false)
			if scenario == "huge_count" && total/100+1 > int64(int(^uint(0)>>1)) {
				_, where, args, _ := nativeAdminDirectForumFilter(1000, filter)
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE " + where)).WithArgs(args[0].(int64)).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total))
				if out, err := r.List(context.Background(), 1000, filter); !errors.Is(err, ErrNativeAdminDirectForum) || out.Total != 0 {
					t.Fatal("unrepresentable page count reached SELECT", err)
				}
				return
			}
			expectNativeAdminDirectForumList(mock, filter, total, size, offset)
			out, err := r.List(context.Background(), 1000, filter)
			if err != nil || out.Total != total || out.PageSize != size || out.Page != page || out.Pages != pages || len(out.Posts) != 0 {
				t.Fatal("source count/page clamp changed", scenario, err, out)
			}
		})
	}
}

func TestNativeAdminDirectForumListRejectsUntrustedRowsAndCountErrors(t *testing.T) {
	for _, scenario := range []string{"count_error", "negative_count", "query_error", "projection", "wrong_site", "disallowed_class", "wrong_class_filter", "wrong_status", "zero_id", "duplicate", "wrong_order", "unicode", "bad_date", "scan", "row", "too_many"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			filter := AdminForumFilter{ClassID: 7, Restricted: true, AllowedClasses: []int64{7}, PageSize: 2}
			if scenario == "disallowed_class" {
				filter.ClassID = 0
			}
			_, where, args, _ := nativeAdminDirectForumFilter(1000, filter)
			values := make([]driver.Value, len(args))
			for i := range args {
				values[i] = args[i]
			}
			expectNativeAdminDirectForumGuard(t, mock, false)
			count := mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE " + where)).WithArgs(values...)
			if scenario == "count_error" {
				count.WillReturnError(errors.New("count failed"))
			} else if scenario == "negative_count" {
				count.WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(-1))
			} else {
				count.WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(3))
				values = append(values, int64(2), int64(0))
				e := mock.ExpectQuery(regexp.QuoteMeta("SELECT " + nativeAdminDirectForumProjection + adminForumJoin + " WHERE " + where + " ORDER BY b.`id` DESC LIMIT ? OFFSET ?")).WithArgs(values...)
				if scenario == "query_error" {
					e.WillReturnError(errors.New("list failed"))
				} else if scenario == "projection" {
					e.WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(91))
				} else {
					post := nativeAdminDirectForumTestPost(91)
					switch scenario {
					case "wrong_site":
						post[1] = int64(2000)
					case "disallowed_class":
						post[2] = int64(8)
					case "wrong_class_filter":
						post[2] = int64(8)
					case "wrong_status":
						post[14] = int64(2)
					case "zero_id":
						post[0] = int64(0)
					case "unicode":
						post[3] = string([]byte{0xff})
					case "bad_date":
						post[8] = "not-a-CLR-date"
					case "scan":
						post[10] = "not-an-integer"
					}
					rows := sqlmock.NewRows(nativeAdminDirectForumColumns).AddRow(post...)
					if scenario == "duplicate" {
						rows.AddRow(post...)
					}
					if scenario == "wrong_order" {
						next := nativeAdminDirectForumTestPost(92)
						rows.AddRow(next...)
					}
					if scenario == "row" {
						rows.RowError(0, errors.New("row failed"))
					}
					if scenario == "too_many" {
						rows.AddRow(nativeAdminDirectForumTestPost(90)...).AddRow(nativeAdminDirectForumTestPost(89)...)
					}
					e.WillReturnRows(rows)
				}
			}
			if out, err := r.List(context.Background(), 1000, filter); err == nil || len(out.Posts) != 0 || out.Total != 0 {
				t.Fatal("ambiguous read returned usable records", scenario, err, out)
			}
		})
	}
}
