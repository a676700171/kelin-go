package repository

import (
	"errors"
	"os"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestAdminSiteSettingsObservedWidenedUsernameGuard(t *testing.T) {
	data, err := os.ReadFile("testdata/mysql_wap_user_write_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	ddl := strings.TrimSpace(string(data))
	runtime, err := os.ReadFile("testdata/admin_site_settings_runtime_user_ddl.txt")
	if err != nil {
		t.Fatal(err)
	}
	wide := string(runtime)
	if !adminSiteSettingsDDLProven(ddl) || !adminSiteSettingsDDLProven(wide) {
		t.Fatal("known full schemas not qualified")
	}
	for _, invalid := range []string{
		strings.Replace(wide, "`nickname` varchar(16)", "`nickname` varchar(50)", 1),
		strings.Replace(wide, "`username` varchar(50)", "`username` varchar(51)", 1),
		strings.Replace(wide, "ROW_FORMAT=DYNAMIC", "ROW_FORMAT=COMPRESSED", 1),
	} {
		if adminSiteSettingsDDLProven(invalid) {
			t.Fatal("unrelated schema drift accepted")
		}
	}
}

func adminSiteInfoStorageParameters() []*auth.WAPBaseSiteModifyWMLInfoParameter {
	values := []string{"site", "20", "30", "1024", "jpg|png", "filter", "ua_ip", "mail", "pass", "coin", "1", "1000"}
	parameters := make([]*auth.WAPBaseSiteModifyWMLInfoParameter, len(values))
	for i, value := range values {
		parameters[i] = &auth.WAPBaseSiteModifyWMLInfoParameter{Name: legacy.TextFromString("@" + wapBaseSiteInfoNames[i]), Value: legacy.TextFromString(value)}
	}
	return parameters
}

func TestAdminSiteSettingsInfoStorageValidation(t *testing.T) {
	source := legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)
	if err := ValidateAdminSiteInfo(1000, 1, source, adminSiteInfoStorageParameters()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		edit func([]*auth.WAPBaseSiteModifyWMLInfoParameter)
	}{
		{"target", func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[11].Value = legacy.TextFromString("9999") }},
		{"range", func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[1].Value = legacy.TextFromString("32768") }},
		{"text", func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) {
			p[9].Value = legacy.TextFromString(strings.Repeat("x", 11))
		}},
		{"order", func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[0], p[1] = p[1], p[0] }},
		{"null", func(p []*auth.WAPBaseSiteModifyWMLInfoParameter) { p[2] = nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := adminSiteInfoStorageParameters()
			tc.edit(p)
			if err := ValidateAdminSiteInfo(1000, 1, source, p); !errors.Is(err, ErrAdminSiteSettingsValidation) {
				t.Fatalf("error %v", err)
			}
		})
	}
}

func TestAdminSiteSettingsDefaultsStorageValidation(t *testing.T) {
	for _, site := range []int64{1000, 9999} {
		source := legacy.TextFromString("update [user] set version='" + strings.Repeat("0|", 32) + "code' where userid=" + strconv.FormatInt(site, 10))
		err := ValidateAdminSiteDefaults(1000, source)
		if site == 1000 && err != nil || site != 1000 && !errors.Is(err, ErrAdminSiteSettingsValidation) {
			t.Fatalf("site=%d error=%v", site, err)
		}
	}
	for _, source := range []string{"update [user] set version='x' where userid=1000;delete from [user]", "update [user] set version='don't' where userid=1000", "update [user] set sitename='x' where userid=1000"} {
		if err := ValidateAdminSiteDefaults(1000, legacy.TextFromString(source)); !errors.Is(err, ErrAdminSiteSettingsValidation) {
			t.Fatalf("unsupported original command accepted: %v", err)
		}
	}
}
