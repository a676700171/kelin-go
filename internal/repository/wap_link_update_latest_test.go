package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"math"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func linkLatestUpdateTestModel() *auth.WAPLinkModel {
	m := linkUpdateTestModel()
	m.RedirectURL = legacy.TextFromString("/link/book_list.html?siteid=1000")
	m.Image = legacy.TextFromString("images/logo.png")
	m.File = legacy.TextFromString("images/one.png|images/two.png")
	return m
}

func linkLatestUpdateExpectedArgs(m *auth.WAPLinkModel) []driver.Value {
	text := func(v legacy.Text) driver.Value {
		if v == nil {
			return nil
		}
		return v.String()
	}
	return []driver.Value{m.UserID, m.ClassID, text(m.Title), text(m.Author), text(m.Pub), text(m.Content), m.Re, m.Click,
		"2026-11-13 12:34:00", m.Good, m.Top, m.Hidden, m.SmallType, m.MakerID, m.HangBiaoShi,
		text(m.RedirectURL), text(m.Image), text(m.File), m.ID}
}

func TestWAPLinkUpdateLatestSnapshotAndNineteenParameters(t *testing.T) {
	m := linkLatestUpdateTestModel()
	v, err := snapshotWAPLinkLatestUpdate(m)
	if err != nil || len(v) != 19 || v[0] != m.ID || !reflect.DeepEqual(v[16], m.RedirectURL) || !reflect.DeepEqual(v[17], m.Image) || !reflect.DeepEqual(v[18], m.File) {
		t.Fatal(v, err)
	}
	p, err := planWAPLinkLatestUpdate(v)
	want := linkLatestUpdateExpectedArgs(m)
	args := make([]any, len(want))
	for i, value := range want {
		args[i] = value
	}
	if err != nil || !reflect.DeepEqual(p.args, args) || p.query != linkLatestUpdateSQL || p.table != "wap_link" {
		t.Fatal(p, err)
	}
	if strings.Contains(linkLatestUpdateSQL, "last_time") || strings.Contains(linkLatestUpdateSQL, "LIMIT") || !strings.HasSuffix(linkLatestUpdateSQL, "WHERE `id`=?") || strings.Count(linkLatestUpdateSQL, "?") != 19 {
		t.Fatal(linkLatestUpdateSQL)
	}
	if strings.Contains(linkUpdateSQL, "redirectURL") || strings.Contains(linkUpdateSQL, "book_img") || strings.Contains(linkUpdateSQL, "book_file") {
		t.Fatal("old Update SQL changed")
	}
}

func TestWAPLinkUpdateLatestSavedPoolZeroRowsAndCompleteFields(t *testing.T) {
	for _, n := range []int64{0, 1} {
		c, mock := userVisitReadTestConnection(t)
		decoy, _ := userVisitReadTestConnection(t)
		r := &WAPBLLRuntime{Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
			if instance.String() == "saved" {
				return c, nil
			}
			return decoy, nil
		}}
		b, err := r.NewLinkBLL(legacy.TextFromString("saved"))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.NewLinkBLL(legacy.TextFromString("later")); err != nil {
			t.Fatal(err)
		}
		m := linkLatestUpdateTestModel()
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(m)...).WillReturnResult(sqlmock.NewResult(0, n))
		if err := b.UpdateLatest(context.Background(), m); err != nil {
			t.Fatal(n, err)
		}
		if m.Image.String() != "images/logo.png" || m.File.String() != "images/one.png|images/two.png" {
			t.Fatal("model images cleared")
		}
	}
}

func TestWAPLinkUpdateLatestEmptyNullAndLongText(t *testing.T) {
	for _, null := range []bool{false, true} {
		c, mock := userVisitReadTestConnection(t)
		m := linkLatestUpdateTestModel()
		m.RedirectURL, m.Image, m.File = legacy.Text{}, legacy.Text{}, legacy.Text{}
		if null {
			m.RedirectURL, m.Image, m.File = nil, nil, nil
		}
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(m)...).WillReturnResult(sqlmock.NewResult(0, 0))
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), m); err != nil {
			t.Fatal(null, err)
		}
	}
	m := linkLatestUpdateTestModel()
	m.File = legacy.TextFromString(strings.Repeat("image.png|", 1000))
	v, _ := snapshotWAPLinkLatestUpdate(m)
	p, err := planWAPLinkLatestUpdate(v)
	if err != nil || p.args[17] != m.File.String() {
		t.Fatal("longtext acquired an invented small MAX limit", err)
	}
}

func TestWAPLinkUpdateLatestUTF16BoundsAndProviderOrder(t *testing.T) {
	for _, field := range []string{"redirect", "image", "file-surrogate"} {
		m := linkLatestUpdateTestModel()
		switch field {
		case "redirect":
			m.RedirectURL = legacy.TextFromString(strings.Repeat("x", 201))
		case "image":
			m.Image = legacy.TextFromString(strings.Repeat("x", 201))
		case "file-surrogate":
			m.File = legacy.Text{0xd800}
		}
		v, _ := snapshotWAPLinkLatestUpdate(m)
		if _, err := planWAPLinkLatestUpdate(v); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(field, err)
		}
	}
	m := linkLatestUpdateTestModel()
	m.RedirectURL, m.Image = legacy.TextFromString(strings.Repeat("x", 200)), legacy.TextFromString(strings.Repeat("x", 200))
	v, _ := snapshotWAPLinkLatestUpdate(m)
	if _, err := planWAPLinkLatestUpdate(v); err != nil {
		t.Fatal("varchar200 boundary rejected", err)
	}
	// SQL DATETIME accepts 1800; SMALLDATETIME does not. The new parameter18
	// must be validated before that destination boundary is attempted.
	m.BookDate = legacy.CLRDateTimeValue{Ticks: replyCivilTicks(1800, 1, 1), Kind: 2}
	m.File = legacy.Text{0xd800}
	v, _ = snapshotWAPLinkLatestUpdate(m)
	if _, err := planWAPLinkLatestUpdate(v); err == nil || !strings.Contains(err.Error(), "parameter18") {
		t.Fatal("new provider did not precede SMALLDATETIME destination", err)
	}
	m.File = legacy.Text{}
	v, _ = snapshotWAPLinkLatestUpdate(m)
	if _, err := planWAPLinkLatestUpdate(v); err == nil || !strings.Contains(err.Error(), "SMALLDATETIME") {
		t.Fatal("destination domain silently widened", err)
	}
	m.BookDate = legacy.CLRDateTimeValue{Ticks: replyCivilTicks(1700, 1, 1), Kind: 2}
	m.File = legacy.Text{0xd800}
	v, _ = snapshotWAPLinkLatestUpdate(m)
	if _, err := planWAPLinkLatestUpdate(v); err == nil || !strings.Contains(err.Error(), "parameter9") {
		t.Fatal("date provider did not precede new strings", err)
	}
}

func TestWAPLinkUpdateLatestOpenErrorsBeforeProviderValidation(t *testing.T) {
	b := &WAPLinkBLL{connection: &WAPBLLConnection{CommandDB: linkBLLFailOpenDB(t)}}
	before := userVisitReadOpenCalls.Load()
	if err := b.UpdateLatest(context.Background(), nil); err != legacy.ErrCLRNullString || userVisitReadOpenCalls.Load() != before {
		t.Fatal(err)
	}
	m := linkLatestUpdateTestModel()
	m.BookDate.Ticks = 0
	m.File = legacy.Text{0xd800}
	if err := b.UpdateLatest(context.Background(), m); err != userVisitReadOpenFailure || userVisitReadOpenCalls.Load() != before+1 {
		t.Fatal(err)
	}
}

func TestWAPLinkUpdateLatestGuardAndExecutionErrors(t *testing.T) {
	t.Run("packet-before-DDL-or-write", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		v := linkAdminDelSession()
		v[8] = int64(4096)
		expectLinkAdminDelSession(mock, v)
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), linkLatestUpdateTestModel()); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(err)
		}
	})
	t.Run("ddl-before-write", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		expectLinkAdminDelSession(mock, linkAdminDelSession())
		expectLinkBLLMetadata(mock, "CREATE TABLE `wap_link` (`id` bigint)", "", -1)
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), linkLatestUpdateTestModel()); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
			t.Fatal(err)
		}
	})
	t.Run("exec-failure", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		m := linkLatestUpdateTestModel()
		expectLinkAdminDelGuard(mock)
		failure := errors.New("controlled latest Update execution error")
		mock.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(m)...).WillReturnError(failure)
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), m); err != failure {
			t.Fatal(err)
		}
	})
	t.Run("rows-error", func(t *testing.T) {
		c, mock := userVisitReadTestConnection(t)
		m := linkLatestUpdateTestModel()
		expectLinkAdminDelGuard(mock)
		failure := errors.New("controlled RowsAffected error")
		mock.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(m)...).WillReturnResult(sqlmock.NewErrorResult(failure))
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), m); err != failure {
			t.Fatal(err)
		}
	})
	for _, n := range []int64{-1, math.MaxInt32 + 1} {
		c, mock := userVisitReadTestConnection(t)
		m := linkLatestUpdateTestModel()
		expectLinkAdminDelGuard(mock)
		mock.ExpectExec(regexp.QuoteMeta(linkLatestUpdateSQL)).WithArgs(linkLatestUpdateExpectedArgs(m)...).WillReturnResult(sqlmock.NewResult(0, n))
		if err := (&WAPLinkBLL{connection: c}).UpdateLatest(context.Background(), m); !errors.Is(err, auth.ErrWAPLinkPending) {
			t.Fatal(n, err)
		}
	}
}
