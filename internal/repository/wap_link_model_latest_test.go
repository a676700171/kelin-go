package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func expectWAPLinkLatestModelGuard(mock sqlmock.Sqlmock) {
	mock.ExpectQuery(regexp.QuoteMeta(linkListSessionSQL)).WillReturnRows(sqlmock.NewRows([]string{
		"mode", "zone", "auto", "client", "connection", "results", "catalog", "roles", "clock",
	}).AddRow("STRICT_TRANS_TABLES", "+08:00", 1, "utf8mb4", "utf8mb4", "utf8mb4", "fixture", "NONE", "2026-11-25 12:00:00.000000"))
	mock.ExpectQuery(regexp.QuoteMeta("SHOW CREATE TABLE `wap_link`")).
		WillReturnRows(sqlmock.NewRows([]string{"Table", "Create Table"}).AddRow("wap_link", linkAddDDL))
}

func latestWAPLinkModelRows(names []string, image, files, redirect any) *sqlmock.Rows {
	return sqlmock.NewRows(names).AddRow(
		int64(73), int64(1000), int64(8), "title", "author", "https://site.test", "body[br]text",
		int64(0), int64(4), nil, int64(1), int64(2), int64(0), nil, int64(0), int64(9), int64(3),
		image, files, redirect,
	)
}

func TestWAPLinkGetLatestModelReadsExactTwentyColumnsOnce(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	expectWAPLinkLatestModelGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, "logo.png", "top.png|next.png", "/link/book_list.html?siteid=1000"))
	model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
	if err != nil || model == nil {
		t.Fatalf("read latest model: %#v %v", model, err)
	}
	if model.ID != 73 || model.UserID != 1000 || model.ClassID != 8 || model.Image.String() != "logo.png" || model.File.String() != "top.png|next.png" || model.RedirectURL.String() != "/link/book_list.html?siteid=1000" {
		t.Fatalf("model projection = %#v", model)
	}
	if len(linkLatestModelColumns) != 20 || !strings.Contains(linkLatestModelSQL, "`HangBiaoShi`,`book_img`,`book_file`,`redirectURL` FROM") {
		t.Fatalf("latest projection order differs: %s", linkLatestModelSQL)
	}
	if linkModelSQL == linkLatestModelSQL || strings.Contains(linkModelSQL, "book_img") || strings.Contains(linkModelSQL, "book_file") || strings.Contains(linkModelSQL, "redirectURL") {
		t.Fatal("legacy query was widened")
	}
}

func TestWAPLinkGetLatestModelDBNullMapsToExplicitEmptyText(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	expectWAPLinkLatestModelGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, nil, nil, nil))
	model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
	if err != nil || model == nil {
		t.Fatal(model, err)
	}
	for name, value := range map[string]legacy.Text{"book_img": model.Image, "book_file": model.File, "redirectURL": model.RedirectURL} {
		if value == nil || len(value) != 0 {
			t.Errorf("DBNull %s did not follow boxed ToString empty semantics: %#v", name, value)
		}
	}
}

func TestWAPLinkGetLatestModelNoRowAndQueryErrors(t *testing.T) {
	t.Run("no-row", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectWAPLinkLatestModelGuard(mock)
		mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(linkLatestModelColumns))
		model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
		if err != nil || model != nil {
			t.Fatalf("no row = %#v, %v", model, err)
		}
	})
	t.Run("query-error", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectWAPLinkLatestModelGuard(mock)
		failure := errors.New("latest query failed")
		mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnError(failure)
		model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
		if model != nil || !errors.Is(err, failure) {
			t.Fatalf("query error = %#v, %v", model, err)
		}
	})
}

func TestWAPLinkGetLatestModelKeepsSavedPoolAndMapperOrder(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, _ := userVisitReadTestConnection(t)
	runtime := &WAPBLLRuntime{Resolve: func(name legacy.Text) (*WAPBLLConnection, error) {
		if name.String() == "saved" {
			return c, nil
		}
		return decoy, nil
	}}
	b, err := runtime.NewLinkBLL(legacy.TextFromString("saved"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.NewLinkBLL(legacy.TextFromString("later")); err != nil {
		t.Fatal(err)
	}
	expectWAPLinkLatestModelGuard(mock)
	mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, "image", "file", "redirect"))
	p := auth.WAPLinkModelDatasetSteps(auth.WAPCounterFormattingZhCN())
	cell := p.Cell
	var reads []string
	p.Cell = func(row *auth.WAPCounterRow, column string) (any, error) {
		reads = append(reads, column)
		return cell(row, column)
	}
	model, err := b.GetLatestModelWithOptions(context.Background(), 73, p)
	if err != nil || model == nil || len(reads) < 4 || reads[0] != "id" || strings.Join(reads[len(reads)-3:], ",") != "book_img,book_file,redirectURL" {
		t.Fatalf("saved pool/mapper order = %#v %v reads=%v", model, err, reads)
	}
}

func TestWAPLinkGetLatestModelConstructorAndNilOwnerErrors(t *testing.T) {
	var b *WAPLinkBLL
	if model, err := b.GetLatestModel(context.Background(), 73); model != nil || err != legacy.ErrCLRNullString {
		t.Fatal(model, err)
	}
	c, _ := userVisitReadTestConnection(t)
	if model, err := (&WAPLinkBLL{connection: c}).GetLatestModelWithOptions(context.Background(), 73, auth.WAPLinkModelMapperSteps{}); model != nil || !errors.Is(err, auth.ErrWAPLinkPending) {
		t.Fatal(model, err)
	}
	failure := errors.New("latest constructor failed")
	p := auth.WAPLinkModelMapperSteps{NewModel: func() (*auth.WAPLinkModel, error) { return nil, failure }}
	if model, err := (&WAPLinkBLL{connection: c}).GetLatestModelWithOptions(context.Background(), 73, p); model != nil || err != failure {
		t.Fatal(model, err)
	}
}

func TestWAPLinkGetLatestModelRejectsGuardProjectionAndMalformedText(t *testing.T) {
	t.Run("guard-error", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		failure := errors.New("guard query failed")
		mock.ExpectQuery(regexp.QuoteMeta(linkListSessionSQL)).WillReturnError(failure)
		model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
		if model != nil || !errors.Is(err, failure) {
			t.Fatalf("guard error = %#v, %v", model, err)
		}
	})
	t.Run("unexpected-column-order", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectWAPLinkLatestModelGuard(mock)
		columns := append([]string(nil), linkLatestModelColumns...)
		columns[18], columns[19] = columns[19], columns[18]
		mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(sqlmock.NewRows(columns))
		model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
		if model != nil || !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("column mismatch = %#v, %v", model, err)
		}
	})
	t.Run("malformed-utf8", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectWAPLinkLatestModelGuard(mock)
		mock.ExpectQuery(regexp.QuoteMeta(linkLatestModelSQL)).WithArgs(int64(73)).WillReturnRows(latestWAPLinkModelRows(linkLatestModelColumns, string([]byte{0xff}), "files", "redirect"))
		model, err := (&WAPLinkBLL{connection: c}).GetLatestModel(context.Background(), 73)
		if model != nil || !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatalf("malformed UTF-8 = %#v, %v", model, err)
		}
	})
}
