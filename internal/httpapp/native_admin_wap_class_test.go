package httpapp

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func nativeAdminWAPClassTestFields() map[string]legacy.Text {
	fields := map[string]legacy.Text{}
	for key, value := range map[string]string{"classname": " new name ", "typeid": "9", "adminusername": "3|4", "ismodel": "10", "ishidden": "1", "password": "new password", "siterowremark": "must not write", "needMoney": "2", "subMoney": "1", "allowUser": "5|6", "rank": "-2"} {
		fields[key] = legacy.TextFromString(value)
	}
	return fields
}

func TestNativeAdminWAPClassModifyPreservesOriginalAssignmentPrefix(t *testing.T) {
	for _, failed := range []string{"", "typeid", "ismodel", "ishidden", "rank"} {
		t.Run("failure-"+failed, func(t *testing.T) {
			fields := nativeAdminWAPClassTestFields()
			original := auth.ClassInfo{ClassID: 71, ParentID: 7, UserID: 1000, Name: "old", TypeID: 4, IsModel: 8, IsHidden: 0, Rank: 17,
				Admin: "old admin", Password: "old password", RowRemark: "unchanged row", NeedMoney: "old money", SubMoney: "old sub", AllowUser: "old allow"}
			class := original
			if failed != "" {
				fields[failed] = legacy.TextFromString("")
			}
			input, err := nativeAdminWAPClassModifyInput(&class, fields, 1000)
			if (err != nil) != (failed != "") || class.Name != " new name " || class.ClassID != 71 || class.ParentID != 7 || class.UserID != 1000 || class.RowRemark != original.RowRemark || class.Created != original.Created {
				t.Fatal("original ClassInfo fields/prefix changed", class, err)
			}
			if class.TypeID != 9 && failed != "typeid" || failed == "typeid" && class.TypeID != 4 {
				t.Fatal("failed type parse assigned its zero result", class)
			}
			if failed == "typeid" && (class.Admin != "old admin" || class.IsModel != 8) {
				t.Fatal("later setters ran after type failure", class)
			}
			if failed == "ismodel" && (class.Admin != "3|4" || class.IsModel != 8 || class.Password != "old password") {
				t.Fatal("failed ismodel prefix changed", class)
			}
			if failed == "ishidden" && (class.IsModel != 10 || class.IsHidden != 0 || class.Password != "old password") {
				t.Fatal("failed ishidden prefix changed", class)
			}
			if failed == "rank" && (class.Password != "new password" || class.NeedMoney != "2" || class.SubMoney != "1" || class.AllowUser != "5|6" || class.Rank != 17) {
				t.Fatal("blank rank did not retain earlier string assignments and old rank", class)
			}
			if failed == "" && (input.SiteID != 1000 || input.ClassID != 71 || input.Name != class.Name || input.TypeID != 9 || input.Rank != -2 || class.Rank != -2) {
				t.Fatal("exact UPDATE inputs not taken from actual mutated model", input, class)
			}
		})
	}
}

func TestNativeAdminWAPClassModuleAllowedKeepsOriginalCultureBoundary(t *testing.T) {
	count := 0
	index := func(source, value legacy.Text) (int, error) {
		count++
		return strings.Index(source.String(), value.String()), nil
	}
	allowed, err := NativeAdminWAPClassModuleAllowed("", "anything", nil)
	if !allowed || err != nil || count != 0 {
		t.Fatal("empty allowlist required matching dependency")
	}
	for _, test := range []struct {
		id      string
		allowed bool
	}{{"9", true}, {"09", false}, {" 9 ", false}, {"AbC", true}, {"abc", false}, {"", false}} {
		allowed, err := NativeAdminWAPClassModuleAllowed(",9,AbC,", test.id, index)
		if err != nil || allowed != test.allowed {
			t.Fatal("module boundary normalized typeid/case", test, allowed, err)
		}
	}
	cause := errors.New("actual current culture unavailable")
	if _, err := NativeAdminWAPClassModuleAllowed(",9,", "9", func(legacy.Text, legacy.Text) (int, error) { return 0, cause }); !errors.Is(err, cause) {
		t.Fatal("culture failure swallowed", err)
	}
}

func TestNativeAdminWAPClassRootMappingUsesExactSelectedSiteProjection(t *testing.T) {
	page := nativeMemberResolvedPage{context: frontend.PageContext{ClassID: "0"}}
	page.envelope.Site = &auth.SiteInfo{SiteID: 1000, SiteName: "not the class title", SitePosition: "center", SiteImg: "image.gif", SiteUpTip: "raw top", SiteDownTip: "raw down", SiteRowRemark: "raw row", SiteListFlag: 1}
	class, err := nativeAdminWAPClassModel(page)
	if err != nil || class.ClassID != 0 || class.ParentID != 0 || class.UserID != 0 || class.Name != "" || class.Position != "center" || class.SiteImg != "image.gif" || class.Introduce != "raw top" || class.DownTip != "raw down" || class.RowRemark != "raw row" || class.SiteList != 1 {
		t.Fatal("original PageWap root projection guessed or lost", class, err)
	}
	page.context.ClassID = "7"
	if _, err := nativeAdminWAPClassModel(page); !errors.Is(err, ErrNativeAdminWAPClass) {
		t.Fatal("invented missing nonroot class")
	}
}
