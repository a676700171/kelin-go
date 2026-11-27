package auth

import (
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

// Draft: NOT_RUN. Requires the sealed site-info files and latest parity patch.
func TestNativeAdminSiteInfoLatestCharFilterCleanupPreservesStarAndCaller(t *testing.T) {
	input := nativeSiteInfoAuthInput()
	input.Fields[6] = legacy.TextFromString("[alpha].+|be*ta+[x]")
	before := slices.Clone(input.Fields[6])
	parameters, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input)
	if err != nil || len(parameters) != 12 {
		t.Fatal("latest parameter construction failed", err)
	}
	if parameters[5].Name.String() != "@CharFilter" || parameters[5].Value.String() != "alpha|be*tax" {
		t.Fatal("Info-specific Replace chain changed", parameters[5])
	}
	if !slices.Equal(input.Fields[6], before) {
		t.Fatal("Info-specific cleanup mutated caller input")
	}
}

func TestNativeAdminSiteInfoLatestCharFilterRunsAfterToHtm(t *testing.T) {
	input := nativeSiteInfoAuthInput()
	filtered, err := (legacy.NativeMemberInputFilter{Manager04: true, Manager01: true}).ToHtm(legacy.TextFromString("[a]\r\n.b+*"))
	if err != nil || filtered.String() != "[a][br].b+*" {
		t.Fatal("latest ToHtm prerequisite changed", filtered, err)
	}
	input.Fields[6] = filtered
	parameters, err := NormalizeNativeAdminSiteInfo(legacy.TextFromString("1000"), input)
	if err != nil || parameters[5].Value.String() != "abrb*" || filtered.String() != "[a][br].b+*" {
		t.Fatal("Page_Load cleanup did not follow GetRequestValue/ToHtm", parameters, filtered, err)
	}
}
