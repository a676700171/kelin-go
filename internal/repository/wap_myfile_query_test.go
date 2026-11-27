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

func TestWAPMyFileQuerySavedPoolBoxingAndDBNull(t *testing.T) {
	c, mock := userVisitReadTestConnection(t)
	decoy, unused := userVisitReadTestConnection(t)
	c.Users.DB = decoy.CommandDB
	const source = "select count(id),(select count(id) from wap_message where siteid=1000 and  touserid=23) from wap_message where siteid=1001 and isnew=1 and  touserid=24"
	mock.ExpectQuery(regexp.QuoteMeta(wapMyFileMessageSQL)).WithArgs(int64(1000), int64(23), int64(1001), int64(24)).WillReturnRows(sqlmock.NewRows([]string{"0", "1"}).AddRow(2, nil)).RowsWillBeClosed()
	d, err := c.QueryWAPMyFile(context.Background(), 1, legacy.TextFromString(source))
	if err != nil {
		t.Fatal(err)
	}
	row := d.Tables.Values[0].Rows.Values[0]
	if n, ok := row.Cells["0"].(*auth.WAPCounterInt32); !ok || n.Value != 2 {
		t.Fatal(row.Cells)
	}
	if _, ok := row.Cells["1"].(*auth.WAPCountDBNull); !ok {
		t.Fatal("DBNull became object-null", row.Cells)
	}
	mock.ExpectQuery(regexp.QuoteMeta(wapMyFileFriendSQL)).WithArgs(int64(23)).WillReturnRows(sqlmock.NewRows([]string{"0"}).AddRow(9)).RowsWillBeClosed()
	d, err = c.QueryWAPMyFile(context.Background(), 1, legacy.TextFromString("select count(id) from wap_friends where friendtype=0 and userid=23"))
	if err != nil || d.Tables.Values[0].Rows.Values[0].Cells["0"].(*auth.WAPCounterInt32).Value != 9 {
		t.Fatal(d, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	if err := unused.ExpectationsWereMet(); err != nil {
		t.Fatal("Users pool used", err)
	}
}

func TestWAPMyFileQueryNarrowDomainAndFailures(t *testing.T) {
	for _, source := range []string{"", "select count(id) from wap_friends where friendtype=0 and userid=023", "select count(id) from wap_friends where friendtype=0 and userid=23 and siteid=1000", "select count(id) from wap_friends where friendtype=0 and userid=9223372036854775808"} {
		if _, _, _, err := planWAPMyFileQuery(legacy.TextFromString(source)); !errors.Is(err, auth.ErrWAPMyFilePending) {
			t.Fatal(source, err)
		}
	}
	for _, kind := range []string{"overflow", "negative", "empty", "projection", "query", "tail"} {
		t.Run(kind, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			q := mock.ExpectQuery(regexp.QuoteMeta(wapMyFileFriendSQL)).WithArgs(int64(23))
			marker := errors.New("native failure")
			rows := sqlmock.NewRows([]string{"0"})
			switch kind {
			case "overflow":
				rows.AddRow(int64(2147483648))
			case "negative":
				rows.AddRow(-1)
			case "projection":
				rows = sqlmock.NewRows([]string{"wrong"}).AddRow(0)
			case "tail":
				rows.AddRow(1).RowError(0, marker)
			case "query":
				q.WillReturnError(marker)
			}
			if kind != "query" {
				q.WillReturnRows(rows).RowsWillBeClosed()
			}
			_, err := c.QueryWAPMyFile(context.Background(), 1, legacy.TextFromString("select count(id) from wap_friends where friendtype=0 and userid=23"))
			if kind == "query" || kind == "tail" {
				if !errors.Is(err, marker) {
					t.Fatal(err)
				}
			} else if !errors.Is(err, auth.ErrWAPMyFilePending) {
				t.Fatal(err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPMyFileClassAdminPipeLikeAndUnknown(t *testing.T) {
	const source = "select top 1 classid from [class] where userid=1000 and adminusername is not null and adminusername<>'' and  '|'+adminusername+'|' like '%|23|%'"
	for _, tc := range []struct {
		admins         string
		found, pending bool
	}{
		{"23", true, false}, {"1|23|234", true, false}, {"\uff12\uff13", true, false},
		{"23 ", false, false}, {" 23", false, false}, {"123", false, false}, {"", false, false}, {"   ", false, false},
		{"\u4e2d", false, true}, {"\u4e2d|23", true, false},
	} {
		t.Run(tc.admins, func(t *testing.T) {
			c, mock := userVisitReadTestConnection(t)
			mock.ExpectQuery(regexp.QuoteMeta(wapClassAdminCandidates)).WithArgs(int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"classid", "adminusername"}).AddRow(42, tc.admins)).RowsWillBeClosed()
			d, err := c.QueryWAPClassAdmin(context.Background(), 1, legacy.TextFromString(source))
			if tc.pending {
				if !errors.Is(err, auth.ErrWAPMyFilePending) {
					t.Fatal(err)
				}
			} else if err != nil || (len(d.Tables.Values[0].Rows.Values) > 0) != tc.found {
				t.Fatal(tc, d, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
	for _, user := range []string{"2_", "2%", "2[3]", "2'", " 23"} {
		c, mock := userVisitReadTestConnection(t)
		text := "select top 1 classid from [class] where userid=1000 and adminusername is not null and adminusername<>'' and  '|'+adminusername+'|' like '%|" + user + "|%'"
		if _, err := c.QueryWAPClassAdmin(context.Background(), 1, legacy.TextFromString(text)); !errors.Is(err, auth.ErrWAPMyFilePending) {
			t.Fatal(user, err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	}
}
