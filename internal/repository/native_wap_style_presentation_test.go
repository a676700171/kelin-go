package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestNativeWAPStylePresentationSharesOriginalSelection(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, cs string
		query    string
		id       int64
	}{
		{"empty", "", nativeWAPStyleDefault, 17},
		{"zero", "0", nativeWAPStyleDefault, 18},
		{"trim zero", "\u2000\u30000\u00a0", nativeWAPStyleDefault, 19},
		{"explicit", " 266 ", nativeWAPStyleByID, 266},
		{"double zero is ID", "00", nativeWAPStyleByID, 0},
		{"signed zero is ID", "+0", nativeWAPStyleByID, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := testRepo(t)
			q := mock.ExpectQuery(tc.query)
			if tc.query == nativeWAPStyleDefault {
				q.WithArgs(int64(37))
			} else {
				q.WithArgs(int64(37), tc.id)
			}
			q.WillReturnRows(sqlmock.NewRows([]string{"ID", "siteid", "style"}).AddRow(tc.id, 37, "selected CSS"))
			row, err := r.GetNativeWAPStylePresentation(context.Background(), x("37"), x(tc.cs))
			if err != nil || row == nil || !row.Found || row.ID != tc.id || row.SiteID != 37 || row.StyleWasSQLNull || row.Style.String() != "selected CSS" {
				t.Fatal(row, err)
			}
			originalQuery, originalArgs, err := prepareWAPCSS(x("37"), x(tc.cs), false)
			query, args, preparedErr := prepareNativeWAPStyle(x("37"), x(tc.cs))
			if err != nil || preparedErr != nil || strings.Replace(query, "SELECT ID,siteid,style", "SELECT style", 1) != originalQuery || len(args) != len(originalArgs) {
				t.Fatal("original selection changed", query, originalQuery, preparedErr)
			}
			for i := range args {
				if !slices.Equal(args[i], originalArgs[i]) {
					t.Fatal("original raw parameter changed")
				}
			}
		})
	}
}

func TestNativeWAPStylePresentationNullEmptyMissing(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		missing bool
		null    bool
	}{
		{"missing", true, false},
		{"SQL null", false, true},
		{"empty", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, mock := testRepo(t)
			rows := sqlmock.NewRows([]string{"ID", "siteid", "style"})
			if !tc.missing {
				var style any = ""
				if tc.null {
					style = nil
				}
				rows.AddRow(3, 37, style)
			}
			mock.ExpectQuery(nativeWAPStyleDefault).WithArgs(int64(37)).WillReturnRows(rows)
			row, err := r.GetNativeWAPStylePresentation(context.Background(), x("37"), x("0"))
			if err != nil || row == nil || row.Found == tc.missing || row.Style == nil || len(row.Style) != 0 || row.StyleWasSQLNull != tc.null {
				t.Fatal(row, err)
			}
			if tc.missing && (row.ID != 0 || row.SiteID != 0) {
				t.Fatal("missing row identity fabricated")
			}
		})
	}
}

func TestNativeWAPStylePresentationFailureOrderAndNoPartialRow(t *testing.T) {
	x := legacy.TextFromString
	r, mock := testRepo(t)
	if row, err := r.GetNativeWAPStylePresentation(context.Background(), x("bad"), nil); row != nil || !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("null CS did not fail before SQL", row, err)
	}
	for _, tc := range []struct {
		site, cs, name string
	}{
		{"bad", "also bad", "@siteid"},
		{"37", "bad", "@id"},
	} {
		row, err := r.GetNativeWAPStylePresentation(context.Background(), x(tc.site), x(tc.cs))
		var parameter *WAPWebCSSParameterError
		if row != nil || !errors.As(err, &parameter) || parameter.Name != tc.name {
			t.Fatal("parameter conversion order changed", row, err)
		}
	}
	mock.ExpectQuery(nativeWAPStyleDefault).WithArgs(nil).WillReturnRows(sqlmock.NewRows([]string{"ID", "siteid", "style"}))
	if row, err := r.GetNativeWAPStylePresentation(context.Background(), nil, x("0")); err != nil || row == nil || row.Found {
		t.Fatal("SQL DBNull parameter changed", row, err)
	}
	failure := errors.New("native CSS query failure")
	mock.ExpectQuery(nativeWAPStyleByID).WithArgs(int64(37), int64(9)).WillReturnError(failure)
	if row, err := r.GetNativeWAPStylePresentation(context.Background(), x("37"), x("9")); row != nil || !errors.Is(err, failure) {
		t.Fatal("query error returned partial presentation", row, err)
	}
	mock.ExpectQuery(nativeWAPStyleByID).WithArgs(int64(37), int64(9)).WillReturnRows(sqlmock.NewRows([]string{"ID", "siteid", "style"}).AddRow(nil, 37, "CSS"))
	if row, err := r.GetNativeWAPStylePresentation(context.Background(), x("37"), x("9")); row != nil || err == nil {
		t.Fatal("invalid NOT NULL identity returned partial presentation", row, err)
	}
}

func TestNativeWAPStylePresentationFullCLRTrimDomain(t *testing.T) {
	x := legacy.TextFromString
	for _, unit := range readWebDataEvidence(t).TrimUnits {
		cs := legacy.Text{unit, '0', unit}
		query, args, err := prepareNativeWAPStyle(x("37"), cs)
		if err != nil || query != nativeWAPStyleDefault || len(args) != 1 || args[0].String() != "37" {
			t.Fatalf("CLR trim U+%04X differs: %q %v", unit, query, err)
		}
	}
}
