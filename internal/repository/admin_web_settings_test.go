package repository

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func adminWebSettingsRepositoryFixture(t *testing.T) (AdminWebSettingsRepository, sqlmock.Sqlmock) {
	t.Helper()
	c, mock := userVisitReadTestConnection(t)
	c.userVisitWriteFoundRows = true
	runtime := &WAPBLLRuntime{Resolve: func(v legacy.Text) (*WAPBLLConnection, error) {
		if v.String() != "web-instance" {
			t.Fatal("wrong saved DAL instance")
		}
		return c, nil
	}}
	return AdminWebSettingsRepository{Runtime: runtime, Config: func(key legacy.Text) (legacy.Text, error) {
		if key.String() != "InstanceName" {
			t.Fatal("wrong config key")
		}
		return legacy.TextFromString("web-instance"), nil
	}}, mock
}

func adminWebSettingsRepositoryChange() AdminWebSettingsText {
	x := legacy.TextFromString
	return AdminWebSettingsText{Title: x("raw 'title'"), Email: x("&lt;email&gt;"), Tel: x("phone"), Copyright: x("footer"), SiteID: 1000}
}

func TestAdminWebSettingsRepositoryFullRootRead(t *testing.T) {
	r, mock := adminWebSettingsRepositoryFixture(t)
	values := domainTestValues()
	values[0] = int64(1)
	mock.ExpectQuery(regexp.QuoteMeta(domainModelIDQuery)).WithArgs(int64(1)).WillReturnRows(sqlmock.NewRows(domainColumns).AddRow(values...)).RowsWillBeClosed()
	m, err := r.Load(context.Background())
	if err != nil || m == nil || m.ID != 1 || m.SiteImg.String() != "image" || m.SiteBanner.String() != "banner" || m.InfoDomainName.String() != "info" {
		t.Fatal("full original model not retained", m, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAdminWebSettingsRepositoryFixedRootAndProtectedTextWrite(t *testing.T) {
	for _, count := range []int64{1, 0, 2} {
		r, mock := adminWebSettingsRepositoryFixture(t)
		v := adminWebSettingsRepositoryChange()
		expectDomainWriteGuard(t, mock)
		mock.ExpectExec(regexp.QuoteMeta(adminWebSettingsTextSQL)).WithArgs("raw 'title'", "&lt;email&gt;", "phone", "footer", int64(1000)).WillReturnResult(sqlmock.NewResult(0, count))
		err := r.SaveText(context.Background(), v)
		if (err == nil) != (count == 1) {
			t.Fatalf("matched %d err=%v", count, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAdminWebSettingsRepositoryPlanLengthsParametersAndImagePreservation(t *testing.T) {
	v := adminWebSettingsRepositoryChange()
	args, packet, err := planAdminWebSettingsText(v)
	if err != nil || packet <= 4096 || !reflect.DeepEqual(args, []any{"raw 'title'", "&lt;email&gt;", "phone", "footer", int64(1000)}) {
		t.Fatal(args, packet, err)
	}
	if strings.Contains(adminWebSettingsTextSQL, "`siteimg`") || strings.Contains(adminWebSettingsTextSQL, "`sitebanner`") || !strings.HasSuffix(adminWebSettingsTextSQL, "WHERE `ID`=1") {
		t.Fatal("images/other domain records can be changed")
	}
	for _, tc := range []struct {
		name  string
		value legacy.Text
	}{{"title", legacy.TextFromString(strings.Repeat("x", 256))}, {"email", legacy.TextFromString(strings.Repeat("x", 256))}, {"tel", legacy.TextFromString(strings.Repeat("x", 51))}, {"copyright", legacy.TextFromString(strings.Repeat("x", 4001))}, {"title", legacy.Text{0xd800}}, {"title", legacy.TextFromString(strings.Repeat("😀", 128))}} {
		v := adminWebSettingsRepositoryChange()
		switch tc.name {
		case "title":
			v.Title = tc.value
		case "email":
			v.Email = tc.value
		case "tel":
			v.Tel = tc.value
		case "copyright":
			v.Copyright = tc.value
		}
		if _, _, err := planAdminWebSettingsText(v); !errors.Is(err, ErrAdminWebSettingsValidation) {
			t.Fatalf("field %s invalid domain accepted", tc.name)
		}
	}
}

func TestAdminWebSettingsRepositoryRowsAffectedFailureRemainsUncertain(t *testing.T) {
	r, mock := adminWebSettingsRepositoryFixture(t)
	expectDomainWriteGuard(t, mock)
	mock.ExpectExec(regexp.QuoteMeta(adminWebSettingsTextSQL)).WillReturnResult(sqlmock.NewErrorResult(errors.New("controlled RowsAffected failure")))
	err := r.SaveText(context.Background(), adminWebSettingsRepositoryChange())
	if err == nil || !strings.Contains(err.Error(), "may have been written") {
		t.Fatal("post-command error presented as rollback")
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
