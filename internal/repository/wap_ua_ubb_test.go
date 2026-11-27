package repository

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPUAUBBSavedFourColumnDataset(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	mock.ExpectQuery(regexp.QuoteMeta("SELECT `namecn`,`nameen`,`mode`,`remark` FROM `wap2_mobile_UA` WHERE `id`=320")).WillReturnRows(sqlmock.NewRows([]string{"nameCN", "nameEN", "Mode", "remark"}).AddRow("\u624b\u673a", "phone", "M", nil))
	d, err := c.QueryWAPUAUBB(context.Background(), 1, legacy.TextFromString("select  namecn,nameen,mode,remark from wap2_mobile_ua where id=320"))
	if err != nil || len(d.Tables.Values) != 1 || len(d.Tables.Values[0].Rows.Values) != 1 {
		t.Fatal(d, err)
	}
	row := d.Tables.Values[0].Rows.Values[0]
	if row.Cells["namecn"].(*auth.WAPCountString).Value.String() != "\u624b\u673a" {
		t.Fatal(row)
	}
	if _, ok := row.Cells["remark"].(*auth.WAPCountDBNull); !ok {
		t.Fatal("DBNull erased", row)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.QueryWAPUAUBB(context.Background(), 1, legacy.TextFromString("select  namecn,nameen,mode,remark from wap2_mobile_ua where id=320 OR 1=1")); !errors.Is(err, auth.ErrWAPExtendPending) {
		t.Fatal(err)
	}
}
