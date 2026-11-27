package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestAdminLayoutTipStorageUsesSavedCommandOwner(t *testing.T) {
	commands, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
	if err != nil {
		t.Fatal(err)
	}
	defer commands.Close()
	wrong, unused, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	owner := &repository.WAPBLLConnection{Users: repository.Users{DB: wrong}, CommandDB: commands, Identity: legacy.Text{0xd800, 'x'}}
	steps := adminLayoutTipStorageSteps(context.Background(), owner)
	identity, err := steps.Connection()
	if err != nil || !reflect.DeepEqual(identity, owner.Identity) {
		t.Fatal("saved connection identity", identity, err)
	}
	identity[0] = 'z'
	if owner.Identity[0] != 0xd800 {
		t.Fatal("connection field identity was aliased")
	}
	mock.ExpectQuery("SELECT `siteuptip` AS `topdata` FROM `user` WHERE `userid`=CAST(? AS DECIMAL(38,0))").WithArgs("1000").WillReturnRows(sqlmock.NewRows([]string{"topdata"}).AddRow(nil).AddRow("").AddRow("<b>raw</b>"))
	data, err := steps.ExecuteDataset(legacy.TextFromString("select siteuptip as topdata from [user] where userid=1000"))
	if err != nil || len(data.Tables) != 1 || len(data.Tables[0]) != 3 {
		t.Fatal("complete native dataset", data, err)
	}
	rows := data.Tables[0]
	if !rows[0]["topdata"].DBNull || rows[1]["topdata"].DBNull || rows[1]["topdata"].Text == nil || rows[1]["topdata"].Text.String() != "" || rows[2]["topdata"].Text.String() != "<b>raw</b>" {
		t.Fatal("DBNull, non-null empty and raw text were conflated", rows)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal("unexpected Flow.Users access", err)
	}
}

func TestAdminLayoutTipStorageMissingOwnerStaysPending(t *testing.T) {
	steps := adminLayoutTipStorageSteps(context.Background(), nil)
	if _, err := steps.Connection(); !errors.Is(err, auth.ErrAdminLayoutTipPending) {
		t.Fatal(err)
	}
	if _, err := steps.ExecuteDataset(legacy.TextFromString("select siteuptip as topdata from [user] where userid=1000")); !errors.Is(err, repository.ErrAdminLayoutTipStoragePending) {
		t.Fatal(err)
	}
	if _, err := steps.ExecuteNonQuery(legacy.TextFromString("update [user] set siteuptip='' where userid=1000")); !errors.Is(err, repository.ErrAdminLayoutTipStoragePending) {
		t.Fatal(err)
	}
}

func TestAdminLayoutTipStorageConnectionRetainsNullVersusEmpty(t *testing.T) {
	for _, identity := range []legacy.Text{nil, {}} {
		steps := adminLayoutTipStorageSteps(context.Background(), &repository.WAPBLLConnection{Identity: identity})
		actual, err := steps.Connection()
		if err != nil || !reflect.DeepEqual(actual, identity) {
			t.Fatal("saved field null/empty changed", actual, identity, err)
		}
	}
}
