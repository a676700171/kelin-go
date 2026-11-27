package repository

import (
	"context"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func TestWAPReferenceUserInfoMoreMobileProjection(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name, lang, want string
		values           []driver.Value
	}{
		{"zh", "0", "CN Model", []driver.Value{"CN", "EN", "Model"}},
		{"en", "2", "EN Model", []driver.Value{"CN", "EN", "Model"}},
		{"not-en", "02", "CN Model", []driver.Value{"CN", "EN", "Model"}},
		{"null", "2", " ", []driver.Value{nil, nil, nil}},
		{"missing", "2", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			rows := sqlmock.NewRows([]string{"nameCN", "nameEN", "Mode"})
			if tc.values != nil {
				rows.AddRow(tc.values...)
			}
			m.ExpectQuery(regexp.QuoteMeta(referenceUserInfoMobileSQL)).WithArgs(int64(12)).WillReturnRows(rows)
			c := &WAPBLLConnection{CommandDB: db}
			got, err := c.ReferenceUserInfoMobile(context.Background(), x("0012"), x(tc.lang))
			if err != nil || got.String() != tc.want {
				t.Fatal(got, err)
			}
			if err = m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWAPReferenceUserInfoMoreMobileEarlyReturnAndErrors(t *testing.T) {
	x := legacy.TextFromString
	for _, raw := range []legacy.Text{nil, x(""), x("phone"), x("12x"), x("1.5"), x("1e2"), x("9223372036854775808"), x("-1"), x(" -0 ")} {
		got, err := (*WAPBLLConnection)(nil).ReferenceUserInfoMobile(context.Background(), raw, x("0"))
		if err != nil || len(got) != 0 {
			t.Fatal(raw, got, err)
		}
	}
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	boom := errors.New("UA query failure")
	m.ExpectQuery(regexp.QuoteMeta(referenceUserInfoMobileSQL)).WithArgs(int64(1)).WillReturnError(boom)
	if _, err := (&WAPBLLConnection{CommandDB: db}).ReferenceUserInfoMobile(context.Background(), x("1"), nil); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if err = m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
