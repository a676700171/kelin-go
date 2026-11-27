package auth

import (
	"math"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPSigninModelDefaults(t *testing.T) {
	integer := reflect.TypeOf(int64(0))
	text := reflect.TypeOf(legacy.Text(nil))
	date := reflect.TypeOf(legacy.CLRDateTimeValue{})
	cases := []struct {
		name   string
		model  any
		fields map[string]reflect.Type
	}{
		{"config", WAPSigninConfigModel{}, map[string]reflect.Type{
			"ID": integer, "Coin": integer, "Experience": integer,
			"SigninCap": integer, "SigninFloor": integer, "NewSigninTop": integer,
			"StarSigninTop": integer, "FirstSigninCoin": integer,
			"FirstSigninExperience": integer, "ALLFirstSigninCoin": integer,
			"ALLFirstSigninExperience": integer, "ALLCoinIncrease": integer,
			"SiteID": integer, "Face": text, "CoinIncrease": text,
			"ExperienceIncrease": text, "SiteName": text, "Greetings": text, "DLLKEY": text,
		}},
		{"total", WAPSigninTotalModel{}, map[string]reflect.Type{
			"IDNum": integer, "LastSigninTime": date,
		}},
		{"user", WAPSigninUserModel{}, map[string]reflect.Type{
			"UserID": integer, "SiteID": integer, "Nickname": text,
			"Password": text, "MoneyName": text,
		}},
		{"main", WAPSigninModel{}, map[string]reflect.Type{
			"ID": integer, "UserID": integer, "SiteID": integer, "Total": integer,
			"IDNum": integer, "Content": text, "Date": date, "LastSigninTime": date,
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			value := reflect.ValueOf(tc.model)
			typ := value.Type()
			if typ.NumField() != len(tc.fields) {
				t.Fatalf("field count = %d, want %d", typ.NumField(), len(tc.fields))
			}
			for name, want := range tc.fields {
				field, ok := typ.FieldByName(name)
				if !ok || field.Type != want {
					t.Fatalf("field %s = %+v, want %v", name, field, want)
				}
				if !value.FieldByName(name).IsZero() {
					t.Fatalf("field %s does not retain the original zero/null default", name)
				}
			}
		})
	}
}

func TestWAPSigninModelStorage(t *testing.T) {
	// No parsing, trimming, date normalization or reward validation belongs here.
	raw := legacy.Text{0, 0xd800, 0xdc00, 0xffff}
	empty := legacy.Text{}
	date := legacy.CLRDateTimeValue{Ticks: 123456789, Kind: 2}
	t.Run("config", func(t *testing.T) {
		m := WAPSigninConfigModel{
			ID: math.MinInt64, Coin: math.MaxInt64, Experience: -1, SigninCap: -2,
			SigninFloor: -3, NewSigninTop: -4, StarSigninTop: -5,
			FirstSigninCoin: -6, FirstSigninExperience: -7, ALLFirstSigninCoin: -8,
			ALLFirstSigninExperience: -9, ALLCoinIncrease: -10, SiteID: -11,
			Face: raw, CoinIncrease: raw, ExperienceIncrease: empty,
			SiteName: raw, Greetings: empty, DLLKEY: nil,
		}
		v := reflect.ValueOf(m)
		want := []int64{math.MinInt64, math.MaxInt64, -1, -2, -3, -4, -5, -6, -7, -8, -9, -10, -11}
		for i, number := range want {
			if v.Field(i).Int() != number {
				t.Fatalf("integer field %d changed", i)
			}
		}
		if !reflect.DeepEqual(m.Face, raw) || !reflect.DeepEqual(m.CoinIncrease, raw) ||
			!reflect.DeepEqual(m.SiteName, raw) || m.ExperienceIncrease == nil ||
			len(m.ExperienceIncrease) != 0 || m.Greetings == nil || len(m.Greetings) != 0 || m.DLLKEY != nil {
			t.Fatal("nullable UTF-16 storage changed")
		}
	})
	t.Run("total", func(t *testing.T) {
		m := WAPSigninTotalModel{IDNum: math.MinInt64, LastSigninTime: date}
		if m.IDNum != math.MinInt64 || m.LastSigninTime != date {
			t.Fatal("total model storage changed")
		}
	})
	t.Run("user", func(t *testing.T) {
		m := WAPSigninUserModel{UserID: math.MinInt64, SiteID: math.MaxInt64,
			Nickname: raw, Password: empty, MoneyName: nil}
		if m.UserID != math.MinInt64 || m.SiteID != math.MaxInt64 ||
			!reflect.DeepEqual(m.Nickname, raw) || m.Password == nil || len(m.Password) != 0 || m.MoneyName != nil {
			t.Fatal("user model storage changed")
		}
	})
	t.Run("main", func(t *testing.T) {
		m := WAPSigninModel{ID: math.MinInt64, UserID: math.MaxInt64, SiteID: -1,
			Total: -2, IDNum: -3, Content: raw, Date: date,
			LastSigninTime: legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks, Kind: 0}}
		if m.ID != math.MinInt64 || m.UserID != math.MaxInt64 || m.SiteID != -1 ||
			m.Total != -2 || m.IDNum != -3 || !reflect.DeepEqual(m.Content, raw) || m.Date != date ||
			m.LastSigninTime != (legacy.CLRDateTimeValue{Ticks: legacy.CLRDateTimeMaxTicks, Kind: 0}) {
			t.Fatal("main model storage changed")
		}
	})
}
