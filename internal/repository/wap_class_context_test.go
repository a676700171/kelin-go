package repository

import (
	"context"
	"errors"
	"reflect"
	"strconv"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPClassInfoWrapsOriginalDALProjection(t *testing.T) {
	cases, _ := classInfoFixtures(t)
	for _, c := range cases {
		if c.FailQuery || c.Result.Exception != nil {
			continue // Full mapper tests already compare these original failures.
		}
		repo, mock := testRepo(t)
		mock.ExpectQuery(classInfoByID).WithArgs(c.SiteID, c.ClassID).WillReturnRows(adminRows(t, c.adminFixture))
		model, err := repo.WAPClassInfo(context.Background(), legacy.TextFromString(strconv.FormatInt(c.SiteID, 10)), legacy.TextFromString(strconv.FormatInt(c.ClassID, 10)))
		if err != nil {
			t.Fatal(c.Name, err)
		}
		if c.NoRows {
			if model != nil {
				t.Fatal("missing DAL row converted to default class")
			}
			continue
		}
		v, typ := reflect.ValueOf(*model), reflect.TypeOf(*model)
		for i := 0; i < v.NumField(); i++ {
			name := typ.Field(i).Tag.Get("legacy")
			if name == "HangBiaoShi" {
				if model.HangBiaoShi != 0 {
					t.Fatal("unprojected HangBiaoShi changed")
				}
				continue
			}
			if text, ok := v.Field(i).Interface().(legacy.Text); ok {
				original := c.Result.Model[name]
				if text == nil || original == nil || text.String() != *original {
					t.Fatal(c.Name, name, "DAL null/empty string provenance changed")
				}
			}
		}
	}
}

func TestWAPClassInfoParsesIDsBeforeSQL(t *testing.T) {
	repo, _ := testRepo(t)
	for _, pair := range [][2]string{{"bad", "7"}, {"1000", "1.5"}, {"9223372036854775808", "7"}, {"1000", "-9223372036854775809"}} {
		if _, err := repo.WAPClassInfo(context.Background(), legacy.TextFromString(pair[0]), legacy.TextFromString(pair[1])); err == nil {
			t.Fatal("invalid class arguments reached SQL", pair)
		}
	}
	if _, err := repo.WAPClassInfo(context.Background(), nil, legacy.TextFromString("7")); !errors.Is(err, ErrWAPClassArgumentNull) {
		t.Fatal("null site argument collapsed into empty string", err)
	}
	if _, err := repo.WAPClassInfo(context.Background(), legacy.TextFromString("1000"), nil); !errors.Is(err, ErrWAPClassArgumentNull) {
		t.Fatal("null class argument collapsed into empty string", err)
	}
	if _, err := repo.WAPClassInfo(context.Background(), legacy.TextFromString("bad"), nil); !errors.Is(err, legacy.ErrCLRFormat) {
		t.Fatal("class argument was parsed before site argument", err)
	}
}
