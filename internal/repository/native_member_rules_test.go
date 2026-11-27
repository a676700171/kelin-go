package repository

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func nativeMemberRulesOwnerFixture(t *testing.T) adminFixture {
	t.Helper()
	fixture := siteFixtures(t).Cases[0].adminFixture
	fixture.Row = slices.Clone(fixture.Row)
	values := map[string]string{
		"userid": "1000", "siteid": "1000", "sitemoneyname": "",
		"lvlnumer": "0|10_first|second_1|2", "lvltimeimg": "0|30_a.gif|b.gif",
		"lvlregular": "-2|3|4|5|6|0|0|0|0|0|7", "version": "1|0|original",
	}
	for i := range fixture.Row {
		if value, ok := values[strings.ToLower(fixture.Row[i].Field)]; ok {
			fixture.Row[i].Value = &value
		}
	}
	return fixture
}

func TestNativeMemberRulesRepositoryExistingOwnerQueryAndFullRawModel(t *testing.T) {
	users, mock := testRepo(t)
	fixture := nativeMemberRulesOwnerFixture(t)
	at := time.Date(2026, 11, 18, 23, 59, 59, 999999999, legacy.Shanghai())
	mock.ExpectQuery(siteInfoByID).WithArgs("2026-11-19", int64(1000)).WillReturnRows(adminRows(t, fixture))
	site, err := (NativeMemberRulesRepository{Users: users}).ReadNativeMemberRulesSite(context.Background(), 1000, at)
	if err != nil || site == nil || site.SiteID != 1000 || site.UserID != 1000 ||
		site.LvlNumer.String() != "0|10_first|second_1|2" || site.LvlTimeImg.String() != "0|30_a.gif|b.gif" ||
		site.LvlRegular.String() != "-2|3|4|5|6|0|0|0|0|0|7" || site.Version.String() != "1|0|original" ||
		site.SiteMoneyName == nil || site.SiteMoneyName.String() != "" || site.Password != nil ||
		!site.RegTime.Equal(auth.NewWAPUserModel().RegTime) {
		t.Fatal(site, err)
	}
}

func TestNativeMemberRulesRepositoryMissingOwnerAndWrongDatasetAreUnavailable(t *testing.T) {
	for _, missing := range []bool{true, false} {
		t.Run(map[bool]string{true: "no-owner", false: "wrong-owner"}[missing], func(t *testing.T) {
			users, mock := testRepo(t)
			fixture := nativeMemberRulesOwnerFixture(t)
			fixture.NoRows = missing
			if !missing {
				wrong := "1001"
				fixture.Row[0].Value = &wrong
			}
			at := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
			mock.ExpectQuery(siteInfoByID).WithArgs("2026-11-19", int64(1000)).WillReturnRows(adminRows(t, fixture))
			site, err := (NativeMemberRulesRepository{Users: users}).ReadNativeMemberRulesSite(context.Background(), 1000, at)
			if site != nil || !errors.Is(err, auth.ErrNativeMemberRulesSource) {
				t.Fatal(site, err)
			}
		})
	}
}

func TestNativeMemberRulesRepositoryReadFailureIsNotEmptyConfiguration(t *testing.T) {
	users, mock := testRepo(t)
	failure := errors.New("ordinary test owner lookup failure")
	at := time.Date(2026, 11, 19, 12, 0, 0, 0, legacy.Shanghai())
	mock.ExpectQuery(siteInfoByID).WithArgs("2026-11-19", int64(1000)).WillReturnError(failure)
	site, err := (NativeMemberRulesRepository{Users: users}).ReadNativeMemberRulesSite(context.Background(), 1000, at)
	if site != nil || !errors.Is(err, failure) {
		t.Fatal(site, err)
	}
}

func TestNativeMemberRulesRepositoryInvalidInputAndCancellationDoNotQuery(t *testing.T) {
	users, _ := testRepo(t)
	store := NativeMemberRulesRepository{Users: users}
	for _, id := range []int64{0, -1} {
		if site, err := store.ReadNativeMemberRulesSite(context.Background(), id, time.Time{}); site != nil || !errors.Is(err, auth.ErrNativeMemberRulesSource) {
			t.Fatal(site, err)
		}
	}
	if site, err := store.ReadNativeMemberRulesSite(nil, 1000, time.Time{}); site != nil || !errors.Is(err, auth.ErrNativeMemberRulesSource) {
		t.Fatal(site, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if site, err := store.ReadNativeMemberRulesSite(ctx, 1000, time.Time{}); site != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(site, err)
	}
}
