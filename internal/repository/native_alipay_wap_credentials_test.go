package repository

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/auth"
)

func TestNativeAlipayWAPCredentialsUseSelectedLiveRow(t *testing.T) {
	for _, scenario := range []string{"valid", "closed", "absent", "missing-key", "duplicate", "binding-drift"} {
		t.Run(scenario, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			store := NativeAlipayWAPRepository{Pool: NativeAdminDirectPool{ReadDB: db, Timeout: time.Second, Binding: nativeAdminDirectTestBinding()}}
			if scenario == "binding-drift" {
				mock.ExpectQuery(regexp.QuoteMeta(nativeMemberOnlineBindingSQL)).WillReturnError(errors.New("binding drift"))
			} else {
				expectNativeAdminDirectBinding(mock)
				rows := sqlmock.NewRows([]string{"isclose", "p1_MerId", "email", "merchantKey"})
				switch scenario {
				case "valid":
					rows.AddRow(1, " fixture-partner ", " seller@example.invalid ", " fixture-key ")
				case "closed":
					rows.AddRow(0, "fixture-partner", "seller@example.invalid", "fixture-key")
				case "missing-key":
					rows.AddRow(1, "fixture-partner", "seller@example.invalid", nil)
				case "duplicate":
					rows.AddRow(1, "fixture-partner", "seller@example.invalid", "fixture-key").AddRow(1, "other", "other@example.invalid", "other-key")
				}
				mock.ExpectQuery(regexp.QuoteMeta("SELECT `isclose`,`p1_MerId`,`email`,`merchantKey` FROM `chinabank_WAP_Config` WHERE `banktype`=1 AND `siteid`=?")).WithArgs(int64(1000)).WillReturnRows(rows)
			}
			got, err := store.AlipayWAPCredentials(context.Background(), 1000)
			if scenario == "valid" {
				if err != nil || got.Partner != "fixture-partner" || got.SellerEmail != "seller@example.invalid" || got.Key != " fixture-key " {
					t.Fatal("selected live merchant row or exact key bytes changed")
				}
			} else if err == nil || got != (auth.NativeAlipayWAPCredentials{}) {
				t.Fatal("missing/closed/ambiguous/drifting merchant configuration admitted")
			}
			if err != nil && strings.Contains(err.Error(), "fixture-key") {
				t.Fatal("merchant key leaked into error")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeAlipayWAPConfigurationRejectsEmptyPool(t *testing.T) {
	if err := (NativeAlipayWAPRepository{}).ValidateNativeAlipayWAPConfiguration(); err == nil {
		t.Fatal("unconfigured read/command pool accepted")
	}
}
