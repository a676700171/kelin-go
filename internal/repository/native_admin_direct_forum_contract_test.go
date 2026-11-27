// Supplemental staged contracts; no production registration or writes.
package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNativeAdminDirectForumLiteralModuleJoinAndFilterContracts(t *testing.T) {
	wantClasses := "SELECT c.`classid` AS `classid`,COALESCE(c.`classname`,'') AS `classname`,COALESCE(c.`adminusername`,'') AS `adminusername`,c.`userid` AS `userid` FROM `class` c INNER JOIN `systype` s ON c.`typeid`=s.`typeid` WHERE c.`userid`=? AND LOWER(s.`typepath`)='bbs/index.aspx' ORDER BY c.`classid`"
	if nativeAdminDirectForumClassesSQL != wantClasses || adminForumJoin != " FROM `wap_bbs` b LEFT JOIN `class` c ON c.`classid`=b.`book_classid` AND c.`userid`=b.`userid`" {
		t.Fatal("module or site-qualified class join drifted")
	}
	// Literal expected clauses avoid deriving expectations from the same helper.
	for _, item := range []struct{ status, predicate string }{
		{"", "COALESCE(b.`ischeck`,0)<>2"},
		{"active", "COALESCE(b.`ischeck`,0)<>2"},
		{"pending", "b.`ischeck`=1"},
		{"published", "COALESCE(b.`ischeck`,0)=0"},
		{"locked", "b.`islock`=1 AND COALESCE(b.`ischeck`,0)<>2"},
		{"top", "b.`book_top`<>0 AND COALESCE(b.`ischeck`,0)<>2"},
		{"good", "b.`book_good`<>0 AND COALESCE(b.`ischeck`,0)<>2"},
		{"deleted", "b.`ischeck`=2"},
	} {
		t.Run(item.status, func(t *testing.T) {
			storage := "entity&lt;%_O'Reilly"
			filter := AdminForumFilter{Status: item.status, ClassID: 7, Keyword: "raw", StorageKeyword: &storage, Restricted: true, AllowedClasses: []int64{8, 7, 8}}
			_, where, args, err := nativeAdminDirectForumFilter(1000, filter)
			wantWhere := "b.`userid`=? AND " + item.predicate + " AND b.`book_classid`=? AND b.`book_title` LIKE ? AND b.`book_classid` IN (?,?,?)"
			wantArgs := []any{int64(1000), int64(7), "%entity&lt;%_O'Reilly%", int64(8), int64(7), int64(8)}
			if err != nil || where != wantWhere || !slices.Equal(args, wantArgs) {
				t.Fatal("original status/storage wildcard/class intersection changed", err, where, args)
			}
		})
	}
	_, where, args, err := nativeAdminDirectForumFilter(1000, AdminForumFilter{ClassID: 9, Restricted: true})
	if err != nil || where != "b.`userid`=? AND COALESCE(b.`ischeck`,0)<>2 AND b.`book_classid`=? AND 1=0" || !slices.Equal(args, []any{int64(1000), int64(9)}) {
		t.Fatal("empty authority scope must remain an empty intersection", err, where, args)
	}
}

func TestNativeAdminDirectForumFilterClonesAndUTF16Boundary(t *testing.T) {
	// One supplementary code point occupies two CLR UTF-16 units.
	supplementary := string(rune(0x1f600))
	for _, units := range []int{200, 202} {
		_, _, _, err := nativeAdminDirectForumFilter(1000, AdminForumFilter{Keyword: strings.Repeat(supplementary, units/2)})
		if (units == 200 && err != nil) || (units == 202 && !errors.Is(err, ErrAdminForumInput)) {
			t.Fatal("raw keyword limit is not the original UTF-16 domain", units, err)
		}
	}
	storage := strings.Repeat("&lt;", 201) + "%_"
	input := AdminForumFilter{Keyword: "raw", StorageKeyword: &storage, Restricted: true, AllowedClasses: []int64{7, 8}}
	cloned, _, _, err := nativeAdminDirectForumFilter(1000, input)
	if err != nil || cloned.StorageKeyword == input.StorageKeyword || &cloned.AllowedClasses[0] == &input.AllowedClasses[0] {
		t.Fatal("normalized filter aliases caller-owned authority", err)
	}
	*cloned.StorageKeyword = "changed clone"
	cloned.AllowedClasses[0] = 99
	if storage != strings.Repeat("&lt;", 201)+"%_" || !slices.Equal(input.AllowedClasses, []int64{7, 8}) {
		t.Fatal("cloned normalization mutated caller input")
	}
	empty := ""
	_, where, args, err := nativeAdminDirectForumFilter(1000, AdminForumFilter{Keyword: "raw%_", StorageKeyword: &empty})
	if err != nil || strings.Contains(where, "LIKE") || !slices.Equal(args, []any{int64(1000)}) {
		t.Fatal("empty normalized spelling did not override raw keyword", err, where, args)
	}
}

func TestNativeAdminDirectForumClassesPreservesAdministratorTextForNativeGate(t *testing.T) {
	r, mock := nativeAdminDirectForumMock(t)
	expectNativeAdminDirectForumGuard(t, mock, true)
	admins := []string{"1001|1002", "01001|1001||1002|", " 1001 |1002", "", ",1001,1002,"}
	rows := sqlmock.NewRows([]string{"classid", "classname", "adminusername", "userid"})
	for i, admin := range admins {
		rows.AddRow(int64(i+1), "forum", admin, int64(1000))
	}
	mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectForumClassesSQL)).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
	out, err := r.Classes(context.Background(), 1000)
	if err != nil || len(out) != len(admins) {
		t.Fatal("class administrator candidates unavailable", err, out)
	}
	for i, admin := range admins {
		if out[i].Admin != admin || out[i].ID != int64(i+1) {
			t.Fatal("repository normalized administrator text or inferred authority", i, out[i])
		}
	}
}

func TestNativeAdminDirectForumStatusValidatorPreservesOriginalDomains(t *testing.T) {
	for _, status := range []string{"", "active", "pending", "published", "locked", "top", "good", "deleted"} {
		for _, check := range []int{-1, 0, 1, 2, 3} {
			for _, flag := range []int{-1, 0, 1, 2} {
				post := AdminForumPost{ID: 91, SiteID: 1000, ClassID: 7, Check: check, Lock: flag, Top: flag, Good: flag}
				want := false
				switch status {
				case "", "active":
					want = check != 2
				case "pending":
					want = check == 1
				case "published":
					want = check == 0
				case "locked":
					want = flag == 1 && check != 2
				case "top", "good":
					want = flag != 0 && check != 2
				case "deleted":
					want = check == 2
				}
				filter := AdminForumFilter{Status: status, ClassID: 7, Restricted: true, AllowedClasses: []int64{7}}
				if nativeAdminDirectForumPostValid(post, 1000, filter) != want {
					t.Fatal("validator narrowed or widened the existing SQL predicate", status, check, flag)
				}
			}
		}
	}
	post := AdminForumPost{ID: 91, SiteID: 1000, ClassID: 7}
	for _, filter := range []AdminForumFilter{{Restricted: true}, {Restricted: true, AllowedClasses: []int64{8}}, {ClassID: 8}, {Status: "unsupported"}} {
		if nativeAdminDirectForumPostValid(post, 1000, filter) {
			t.Fatal("row validation inferred authority from returned data", filter)
		}
	}
}

func TestNativeAdminDirectForumCloseFailuresAndLateRowsClearResults(t *testing.T) {
	for _, method := range []string{"classes", "list"} {
		for _, phase := range []string{"close_empty", "close_after_first", "row_after_first"} {
			t.Run(method+"/"+phase, func(t *testing.T) {
				r, mock := nativeAdminDirectForumMock(t)
				marker := errors.New("observed final read/close failure")
				expectNativeAdminDirectForumGuard(t, mock, method == "classes")
				if method == "classes" {
					rows := sqlmock.NewRows([]string{"classid", "classname", "adminusername", "userid"})
					if phase != "close_empty" {
						rows.AddRow(7, "first", ",1001,", 1000).AddRow(8, "unpublished second", ",1001,", 1000)
					}
					if phase == "row_after_first" {
						rows.RowError(1, marker)
					} else {
						stopAt := 0
						if phase == "close_after_first" {
							stopAt = 1
						}
						rows.RowError(stopAt, io.EOF).CloseError(marker)
					}
					mock.ExpectQuery(regexp.QuoteMeta(nativeAdminDirectForumClassesSQL)).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
					if out, err := r.Classes(context.Background(), 1000); !errors.Is(err, marker) || out != nil {
						t.Fatal("late class read/close failure leaked first row", err, out)
					}
					return
				}
				filter := AdminForumFilter{PageSize: 2}
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE b.`userid`=? AND COALESCE(b.`ischeck`,0)<>2")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(3))
				rows := sqlmock.NewRows(nativeAdminDirectForumColumns)
				if phase != "close_empty" {
					rows.AddRow(nativeAdminDirectForumTestPost(91)...).AddRow(nativeAdminDirectForumTestPost(90)...)
				}
				if phase == "row_after_first" {
					rows.RowError(1, marker)
				} else {
					stopAt := 0
					if phase == "close_after_first" {
						stopAt = 1
					}
					rows.RowError(stopAt, io.EOF).CloseError(marker)
				}
				query := "SELECT " + nativeAdminDirectForumProjection + adminForumJoin + " WHERE b.`userid`=? AND COALESCE(b.`ischeck`,0)<>2 ORDER BY b.`id` DESC LIMIT ? OFFSET ?"
				mock.ExpectQuery(regexp.QuoteMeta(query)).WithArgs(int64(1000), int64(2), int64(0)).WillReturnRows(rows).RowsWillBeClosed()
				if out, err := r.List(context.Background(), 1000, filter); !errors.Is(err, marker) || out.Total != 0 || out.Page != 0 || out.Pages != 0 || out.PageSize != 0 || out.Posts != nil {
					t.Fatal("late list read/close failure leaked count or first row", err, out)
				}
			})
		}
	}
}

func TestNativeAdminDirectForumCountScanNoRowsAndCloseStopBeforeSelect(t *testing.T) {
	for _, scenario := range []string{"no_rows", "null", "noninteger", "overflow", "close"} {
		t.Run(scenario, func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			expectNativeAdminDirectForumGuard(t, mock, false)
			rows := sqlmock.NewRows([]string{"total"})
			switch scenario {
			case "null":
				rows.AddRow(nil)
			case "noninteger":
				rows.AddRow("not-an-integer")
			case "overflow":
				rows.AddRow("9223372036854775808")
			case "close":
				rows.AddRow(3).AddRow(4).CloseError(errors.New("count result close failed"))
			}
			mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE b.`userid`=? AND COALESCE(b.`ischeck`,0)<>2")).WithArgs(int64(1000)).WillReturnRows(rows).RowsWillBeClosed()
			if out, err := r.List(context.Background(), 1000, AdminForumFilter{}); err == nil || out.Total != 0 || out.Posts != nil || out.Pages != 0 {
				t.Fatal("unconfirmed count reached SELECT or usable pagination", scenario, err, out)
			}
		})
	}
}

func TestNativeAdminDirectForumEveryScanAndUnicodeDisplayFieldFailsClosed(t *testing.T) {
	for _, field := range []int{0, 1, 2, 10, 11, 12, 13, 14, 15} {
		t.Run("scan/"+nativeAdminDirectForumColumns[field], func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			expectNativeAdminDirectForumGuard(t, mock, false)
			first, poison := nativeAdminDirectForumTestPost(91), nativeAdminDirectForumTestPost(90)
			poison[field] = "not-an-integer"
			expectNativeAdminDirectForumList(mock, AdminForumFilter{}, 2, 20, 0, first, poison)
			if out, err := r.List(context.Background(), 1000, AdminForumFilter{}); err == nil || out.Posts != nil || out.Total != 0 {
				t.Fatal("late scan error leaked original first row", field, err, out)
			}
		})
	}
	for _, field := range []int{3, 4, 5, 6, 7, 8, 9} {
		t.Run("unicode/"+nativeAdminDirectForumColumns[field], func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			expectNativeAdminDirectForumGuard(t, mock, false)
			first, poison := nativeAdminDirectForumTestPost(91), nativeAdminDirectForumTestPost(90)
			poison[field] = string([]byte{0xff})
			expectNativeAdminDirectForumList(mock, AdminForumFilter{}, 2, 20, 0, first, poison)
			if out, err := r.List(context.Background(), 1000, AdminForumFilter{}); !errors.Is(err, ErrNativeAdminDirectForum) || out.Posts != nil || out.Total != 0 {
				t.Fatal("late Unicode failure leaked original first row", field, err, out)
			}
		})
	}
}

func TestNativeAdminDirectForumLargestLastPageOffsetIsWithinSignedDomain(t *testing.T) {
	for _, size := range []int{1, 100} {
		t.Run("size/"+strconv.Itoa(size), func(t *testing.T) {
			r, mock := nativeAdminDirectForumMock(t)
			filter := AdminForumFilter{Page: int(^uint(0) >> 1), PageSize: size}
			total := int64(math.MaxInt64)
			pages := total / int64(size)
			if total%int64(size) != 0 {
				pages++
			}
			expectNativeAdminDirectForumGuard(t, mock, false)
			if pages > int64(int(^uint(0)>>1)) {
				mock.ExpectQuery(regexp.QuoteMeta("SELECT COUNT(*)" + adminForumJoin + " WHERE b.`userid`=? AND COALESCE(b.`ischeck`,0)<>2")).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"total"}).AddRow(total))
				if out, err := r.List(context.Background(), 1000, filter); !errors.Is(err, ErrNativeAdminDirectForum) || out.Total != 0 {
					t.Fatal("platform integer overflow was not rejected", err, out)
				}
				return
			}
			// Independent bound: first row of the final page is Total-remainder.
			remaining := total % int64(size)
			if remaining == 0 {
				remaining = int64(size)
			}
			offset := total - remaining
			expectNativeAdminDirectForumList(mock, filter, total, size, offset)
			out, err := r.List(context.Background(), 1000, filter)
			if err != nil || out.Page != int(pages) || out.Pages != int(pages) || out.Total != total || out.PageSize != size {
				t.Fatal("last-page clamp or signed offset overflowed", err, out)
			}
		})
	}
}

func TestNativeAdminDirectForumUnusablePoolAndCanceledContextNeverLease(t *testing.T) {
	opens := 0
	db := orderWriteProbePool(t, func(context.Context) (driver.Conn, error) {
		opens++
		return nil, errors.New("unusable pool reached connector")
	})
	valid := NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}
	for _, scenario := range []string{"database", "timeout", "binding", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			pool := valid
			ctx := context.Background()
			switch scenario {
			case "database":
				pool.ReadDB = nil
			case "timeout":
				pool.Timeout = 0
			case "binding":
				pool.Binding.Actor = ""
			case "canceled":
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}
			r := NativeAdminDirectForumRepository{Pool: pool}
			if out, err := r.Classes(ctx, 1000); err == nil || out != nil {
				t.Fatal("unusable pool/context reached class data", err, out)
			}
			if out, err := r.List(ctx, 1000, AdminForumFilter{}); err == nil || out.Posts != nil || out.Total != 0 {
				t.Fatal("unusable pool/context reached list data", err, out)
			}
		})
	}
	if opens != 0 {
		t.Fatal("unusable pool/canceled context reached connector", opens)
	}
}

func TestNativeAdminDirectForumListRejectsMetadataReadAndCleanupFailures(t *testing.T) {
	for _, table := range []string{"wap_bbs", "class"} {
		for _, failure := range []string{"query", "no_rows", "null_ddl", "wrong_table", "close"} {
			t.Run(table+"/"+failure, func(t *testing.T) {
				r, mock := nativeAdminDirectForumMock(t)
				expectNativeAdminDirectBinding(mock)
				for _, observed := range []string{"wap_bbs", "class"} {
					e := mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `" + observed + "`"))
					if observed != table {
						e.WillReturnRows(sqlmock.NewRows([]string{"table", "ddl"}).AddRow(observed, nativeAdminDirectForumDDL(t, observed)))
						continue
					}
					rows := sqlmock.NewRows([]string{"table", "ddl"})
					switch failure {
					case "query":
						e.WillReturnError(errors.New("metadata unavailable"))
					case "no_rows":
						e.WillReturnRows(rows).RowsWillBeClosed()
					case "null_ddl":
						e.WillReturnRows(rows.AddRow(observed, nil)).RowsWillBeClosed()
					case "wrong_table":
						e.WillReturnRows(rows.AddRow("other_table", nativeAdminDirectForumDDL(t, observed))).RowsWillBeClosed()
					case "close":
						rows.AddRow(observed, nativeAdminDirectForumDDL(t, observed)).AddRow(observed, "unused extra metadata").CloseError(errors.New("metadata result close failed"))
						e.WillReturnRows(rows).RowsWillBeClosed()
					}
					break
				}
				if out, err := r.List(context.Background(), 1000, AdminForumFilter{}); err == nil || out.Total != 0 || out.Posts != nil || out.Pages != 0 {
					t.Fatal("failed full metadata reached COUNT/SELECT", table, failure, err, out)
				}
			})
		}
	}
}
