package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

var nativePageLayoutTestColumns = []string{"id", "siteid", "typeid", "pageName", "HTMLCode", "part", "ver", "keyclassid", "keyfunction", "rank"}

func nativePageLayoutTestValues(id, site, rank int64) []driver.Value {
	return []driver.Value{id, site, int64(0), "layout", "<header>actual content</header>", "1", "3", "0", "wapindex;", rank}
}

func TestNativePageLayoutModelsExactSelectionAndStableRankOrder(t *testing.T) {
	r, mock := testRepo(t)
	rows := sqlmock.NewRows(nativePageLayoutTestColumns).
		AddRow(nativePageLayoutTestValues(7, 37, -2)...).
		AddRow(nativePageLayoutTestValues(91, 37, 0)...).
		AddRow(nativePageLayoutTestValues(6, 37, 0)...)
	mock.ExpectQuery(nativePageLayoutModelsSQL).WithArgs(int64(37)).WillReturnRows(rows).RowsWillBeClosed()
	got, err := r.GetNativePageLayoutModels(context.Background(), 37)
	if err != nil || len(got) != 3 {
		t.Fatal(got, err)
	}
	for i, id := range []int64{7, 91, 6} {
		if got[i].ID != id || got[i].SiteID != 37 || got[i].TypeID != 0 || got[i].IsHidden != 1 || got[i].IsSystem != 0 {
			t.Fatalf("rank-tie order or selected-site identity changed: %+v", got[i])
		}
		if got[i].PageName.String() != "layout" || got[i].HTMLCode.String() != "<header>actual content</header>" || got[i].Part.String() != "1" || got[i].Ver.String() != "3" || got[i].KeyClassID.String() != "0" || got[i].KeyFunction.String() != "wapindex;" {
			t.Fatalf("layout selector fields changed: %+v", got[i])
		}
	}
	if got[0].Rank != -2 || got[1].Rank != 0 || got[2].Rank != 0 || strings.Contains(nativePageLayoutModelsSQL, "LIMIT") || strings.HasSuffix(nativePageLayoutModelsSQL, "`rank` ASC,`id`") {
		t.Fatal("native source changed the complete rank-only query")
	}
}

func TestNativePageLayoutModelsMissingAndDBNullText(t *testing.T) {
	for _, tc := range []struct {
		name    string
		missing bool
	}{
		{"missing", true}, {"DBNull", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := testRepo(t)
			rows := sqlmock.NewRows(nativePageLayoutTestColumns)
			if !tc.missing {
				rows.AddRow(int64(7), int64(37), int64(0), nil, nil, nil, nil, nil, nil, int64(1))
			}
			mock.ExpectQuery(nativePageLayoutModelsSQL).WithArgs(int64(37)).WillReturnRows(rows).RowsWillBeClosed()
			got, err := r.GetNativePageLayoutModels(context.Background(), 37)
			if err != nil {
				t.Fatal(err)
			}
			if tc.missing {
				if got != nil {
					t.Fatal("missing layout invented a fallback model", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatal(got)
			}
			for _, text := range []legacy.Text{got[0].PageName, got[0].HTMLCode, got[0].Part, got[0].Ver, got[0].KeyClassID, got[0].KeyFunction} {
				if text == nil || len(text) != 0 {
					t.Fatal("DBNull text must remain a non-null empty string", text)
				}
			}
		})
	}
}

func TestNativePageLayoutModelsRejectsCrossSiteWithoutPartialData(t *testing.T) {
	r, mock := testRepo(t)
	rows := sqlmock.NewRows(nativePageLayoutTestColumns).
		AddRow(nativePageLayoutTestValues(1, 37, 0)...).
		AddRow(nativePageLayoutTestValues(2, 38, 1)...)
	mock.ExpectQuery(nativePageLayoutModelsSQL).WithArgs(int64(37)).WillReturnRows(rows).RowsWillBeClosed()
	got, err := r.GetNativePageLayoutModels(context.Background(), 37)
	if got != nil || !errors.Is(err, ErrNativePageLayoutModelsSource) {
		t.Fatal("different tenant or partial same-tenant content escaped", got, err)
	}
}

func TestNativePageLayoutModelsSQLAndScanFailuresReturnNoPartialData(t *testing.T) {
	failure := errors.New("owned native layout query failure")
	for _, name := range []string{"query", "scan after first row", "rows after first row", "invalid UTF8 after first row"} {
		t.Run(name, func(t *testing.T) {
			r, mock := testRepo(t)
			query := mock.ExpectQuery(nativePageLayoutModelsSQL).WithArgs(int64(37))
			if name == "query" {
				query.WillReturnError(failure)
			} else {
				rows := sqlmock.NewRows(nativePageLayoutTestColumns).AddRow(nativePageLayoutTestValues(1, 37, 0)...)
				bad := nativePageLayoutTestValues(2, 37, 1)
				switch name {
				case "scan after first row":
					bad[0] = nil
				case "invalid UTF8 after first row":
					bad[4] = string([]byte{0xff})
				}
				rows.AddRow(bad...)
				if name == "rows after first row" {
					rows.RowError(1, failure)
				}
				query.WillReturnRows(rows).RowsWillBeClosed()
			}
			got, err := r.GetNativePageLayoutModels(context.Background(), 37)
			if got != nil || err == nil {
				t.Fatal("query/scan failure leaked partial layout models", got, err)
			}
			if (name == "query" || name == "rows after first row") && !errors.Is(err, failure) {
				t.Fatal("source failure was replaced", err)
			}
			if name == "invalid UTF8 after first row" && !errors.Is(err, ErrNativePageLayoutModelsSource) {
				t.Fatal("invalid source text was silently recoded", err)
			}
		})
	}
}

func TestNativePageLayoutModelsDistinctSitesUseOnlyBoundScope(t *testing.T) {
	r, mock := testRepo(t)
	for _, site := range []int64{37, 1000, 9999} {
		mock.ExpectQuery(nativePageLayoutModelsSQL).WithArgs(site).
			WillReturnRows(sqlmock.NewRows(nativePageLayoutTestColumns).AddRow(nativePageLayoutTestValues(site+1, site, 0)...)).RowsWillBeClosed()
		got, err := r.GetNativePageLayoutModels(context.Background(), site)
		if err != nil || len(got) != 1 || got[0].SiteID != site || got[0].ID != site+1 {
			t.Fatal("selected-site parameter was inferred or cached", got, err)
		}
	}
}

func TestNativePageLayoutModelsInvalidDependenciesDoNotQuery(t *testing.T) {
	r, _ := testRepo(t)
	for _, tc := range []struct {
		name string
		repo Users
		ctx  context.Context
		site int64
	}{
		{"nil context", r, nil, 37},
		{"nil DB", Users{Timeout: r.Timeout}, context.Background(), 37},
		{"zero timeout", Users{DB: r.DB}, context.Background(), 37},
		{"zero site", r, context.Background(), 0},
		{"negative site", r, context.Background(), -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.repo.GetNativePageLayoutModels(tc.ctx, tc.site)
			if got != nil || !errors.Is(err, ErrNativePageLayoutModelsSource) {
				t.Fatal("invalid source dependencies attempted layout data access", got, err)
			}
		})
	}
}
