package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func nativeSiteResolutionText(value string) legacy.Text { return legacy.TextFromString(value) }

func nativeSiteResolutionCheck(t *testing.T, input NativeMemberSiteResolutionInput, text string, value int64, lookup bool) {
	t.Helper()
	got, err := ResolveNativeMemberSite(input)
	if err != nil || got.SiteText == nil || got.SiteText.String() != text || got.SiteID != value || got.LookupSite != lookup {
		t.Fatalf("site resolution: got %#v err=%v; want text=%q value=%d lookup=%v", got, err, text, value, lookup)
	}
}

func TestNativeMemberSiteResolutionRequestNormalizationAndSIDFallback(t *testing.T) {
	for _, tc := range []struct {
		name, request, sid, want string
		value                    int64
	}{
		{"missing-request", "", "1000", "1000", 1000},
		{"literal-zero", "0", "1000", "1000", 1000},
		{"invalid-request", "bad", "1000", "1000", 1000},
		{"overflow-request", "9223372036854775808", "1000", "1000", 1000},
		{"invalid-SID-site", "0", "bad", "0", 0},
		{"empty-SID-site", "0", "", "0", 0},
		{"overflow-SID-site", "0", "9223372036854775808", "0", 0},
		{"explicit-site", "1001", "1000", "1001", 1001},
		{"preserve-SID-text", "0", "00101", "00101", 101},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{
				RequestedSiteID: nativeSiteResolutionText(tc.request), DecodedSIDSiteID: nativeSiteResolutionText(tc.sid),
				Deployment: &NativeMemberSiteDeployment{},
			}, tc.want, tc.value, tc.want != "0")
		})
	}
	for _, request := range []legacy.Text{nil, legacy.Text{}, nativeSiteResolutionText("bad")} {
		nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: request,
			Deployment: &NativeMemberSiteDeployment{}}, "0", 0, false)
	}
}

func TestNativeMemberSiteResolutionTextZeroIsNotNumericZero(t *testing.T) {
	for _, request := range []string{"00", "+0", "-0", " 0 ", "0\x00"} {
		t.Run(request, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{
				RequestedSiteID: nativeSiteResolutionText(request), DecodedSIDSiteID: nativeSiteResolutionText("1000"),
				Deployment: &NativeMemberSiteDeployment{},
			}, request, 0, true)
		})
	}
}

func TestNativeMemberSiteResolutionExplicitOverridePrecedence(t *testing.T) {
	for _, tc := range []struct {
		name, defaultSite, baoMa, version, forced, want string
		value                                           int64
	}{
		{"default-after-SID", "1200", "", "", "", "1200", 1200},
		{"BaoMa-after-default", "1200", "red", "", "", "1000", 1000},
		{"BaoMa-zero-is-nonempty", "1200", "0", "", "", "1000", 1000},
		{"BaoMa-space-is-nonempty", "1200", " ", "", "", "1000", 1000},
		{"version2-after-BaoMa", "1200", "red", "2", "777", "777", 777},
		{"version3-after-BaoMa", "1200", "red", "3", "888", "888", 888},
		{"default-protected-range", "150", "", "2", "777", "150", 150},
		{"BaoMa-leaves-protected-range", "150", "red", "2", "777", "777", 777},
		{"default-literal-zero", "0", "", "", "", "0", 0},
		{"default-zero-then-deployment", "0", "", "2", "777", "777", 777},
		{"invalid-default-masked-by-BaoMa", "not-a-site", "red", "2", "777", "777", 777},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{
				RequestedSiteID: nativeSiteResolutionText("0"), DecodedSIDSiteID: nativeSiteResolutionText("1000"),
				Deployment: &NativeMemberSiteDeployment{DefaultSiteID: tc.defaultSite, BaoMaColorRed: tc.baoMa,
					Version: tc.version, SiteID: tc.forced},
			}, tc.want, tc.value, tc.want != "0")
		})
	}
}

func TestNativeMemberSiteResolutionDeploymentProtectedRange(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		for _, tc := range []struct {
			request, want string
			value         int64
		}{
			{"0", "777", 777}, {"100", "777", 777}, {"101", "101", 101},
			{"150", "150", 150}, {"200", "200", 200}, {"201", "777", 777},
			{"-1", "777", 777}, {"0101", "0101", 101}, {"+200", "+200", 200},
			{" 101 ", " 101 ", 101},
		} {
			t.Run(version+"/"+tc.request, func(t *testing.T) {
				nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText(tc.request),
					Deployment: &NativeMemberSiteDeployment{Version: version, SiteID: "777"}}, tc.want, tc.value, true)
			})
		}
	}
}

func TestNativeMemberSiteResolutionVersionComparisonIsExact(t *testing.T) {
	for _, version := range []string{"", "1", "5", "02", " 2", "2 ", "3.0"} {
		t.Run(version, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("1000"),
				Deployment: &NativeMemberSiteDeployment{Version: version, SiteID: "777"}}, "1000", 1000, true)
		})
	}
}

func TestNativeMemberSiteResolutionConfigParseOccursBeforeFinalGuard(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		for _, value := range []string{"private-invalid-default", " ", "9223372036854775808"} {
			t.Run(version+"/"+value, func(t *testing.T) {
				result, err := ResolveNativeMemberSite(NativeMemberSiteResolutionInput{
					RequestedSiteID: nativeSiteResolutionText("101"),
					Deployment:      &NativeMemberSiteDeployment{DefaultSiteID: value, Version: version, SiteID: "777"},
				})
				_, cause := legacy.ParseCLRInt64ZhCN(nativeSiteResolutionText(value))
				if err == nil || cause == nil || !errors.Is(err, cause) || !strings.Contains(err.Error(), "deployment range") ||
					strings.Contains(err.Error(), "private-invalid-default") || result.SiteText != nil || result.SiteID != 0 || result.LookupSite {
					t.Fatalf("invalid configured default did not stop at range parse: %#v %v", result, err)
				}
			})
		}
	}
}

func TestNativeMemberSiteResolutionFinalOverrideNormalizationAndLookupDecision(t *testing.T) {
	for _, value := range []string{"", "bad", " ", "9223372036854775808"} {
		t.Run("forced/"+value, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("1000"),
				Deployment: &NativeMemberSiteDeployment{Version: "2", SiteID: value}}, "0", 0, true)
		})
	}
	for _, value := range []string{"bad", " ", "9223372036854775808"} {
		t.Run("default/"+value, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("101"),
				Deployment: &NativeMemberSiteDeployment{DefaultSiteID: value}}, "0", 0, true)
		})
	}
	nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("1000"),
		Deployment: &NativeMemberSiteDeployment{Version: "2", SiteID: "0"}}, "0", 0, false)
	nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("1000"),
		Deployment: &NativeMemberSiteDeployment{Version: "2", SiteID: "00"}}, "00", 0, true)
}

func TestNativeMemberSiteResolutionUnusedDeploymentSiteIsNotValidated(t *testing.T) {
	for _, input := range []NativeMemberSiteResolutionInput{
		{RequestedSiteID: nativeSiteResolutionText("101"), Deployment: &NativeMemberSiteDeployment{Version: "2", SiteID: "bad"}},
		{RequestedSiteID: nativeSiteResolutionText("101"), Deployment: &NativeMemberSiteDeployment{Version: "3"}},
		{RequestedSiteID: nativeSiteResolutionText("101"), Deployment: &NativeMemberSiteDeployment{Version: "1", SiteID: "bad"}},
	} {
		nativeSiteResolutionCheck(t, input, "101", 101, true)
	}
}

func TestNativeMemberSiteResolutionRetainsSignedInt64AndText(t *testing.T) {
	for _, tc := range []struct {
		text  string
		value int64
	}{
		{"-1", -1}, {"0001000", 1000}, {"+1000", 1000}, {" 1000 ", 1000}, {"1000\x00\x00", 1000},
		{"9223372036854775807", 9223372036854775807}, {"-9223372036854775808", -9223372036854775808},
	} {
		t.Run(tc.text, func(t *testing.T) {
			nativeSiteResolutionCheck(t, NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText(tc.text),
				Deployment: &NativeMemberSiteDeployment{}}, tc.text, tc.value, true)
		})
	}
}

func TestNativeMemberSiteResolutionCopiesInputsAndOutput(t *testing.T) {
	request, sid := nativeSiteResolutionText("1000"), nativeSiteResolutionText("150")
	requestBefore, sidBefore := slices.Clone(request), slices.Clone(sid)
	config := NativeMemberSiteDeployment{}
	got, err := ResolveNativeMemberSite(NativeMemberSiteResolutionInput{RequestedSiteID: request, DecodedSIDSiteID: sid, Deployment: &config})
	if err != nil || !slices.Equal(request, requestBefore) || !slices.Equal(sid, sidBefore) || config != (NativeMemberSiteDeployment{}) {
		t.Fatalf("input changed: %v", err)
	}
	request[0], sid[0] = '9', '9'
	config.DefaultSiteID = "2000"
	if got.SiteText.String() != "1000" || got.SiteID != 1000 {
		t.Fatal("result shares input buffers")
	}
	got.SiteText[0] = '8'
	if request.String() != "9000" || sid.String() != "950" {
		t.Fatal("output mutated input")
	}
	fallbackSID := nativeSiteResolutionText("150")
	got, err = ResolveNativeMemberSite(NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("0"),
		DecodedSIDSiteID: fallbackSID, Deployment: &NativeMemberSiteDeployment{}})
	if err != nil {
		t.Fatal(err)
	}
	fallbackSID[0] = '9'
	if got.SiteText.String() != "150" {
		t.Fatal("result shares SID site buffer")
	}
}

func TestNativeMemberSiteResolutionRequiresExplicitDeployment(t *testing.T) {
	got, err := ResolveNativeMemberSite(NativeMemberSiteResolutionInput{RequestedSiteID: nativeSiteResolutionText("1000")})
	if !errors.Is(err, ErrNativeMemberSiteResolutionDependencies) || got.SiteText != nil || got.SiteID != 0 || got.LookupSite {
		t.Fatalf("missing configuration became default deployment: %#v %v", got, err)
	}
}
