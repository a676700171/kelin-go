package httpapp

import (
	"context"
	"errors"
	"math"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func nativeActivationPresentationPage() frontend.PageContext {
	return frontend.PageContext{SiteID: "1000", ClassID: "17", SiteName: "actual site", Lang: "0"}
}

func nativeActivationPresentationReceipt() repository.NativeRegistrationActivation {
	return repository.NativeRegistrationActivation{
		Matched: true, Activated: true, UserID: 1001, Nickname: "actual nickname",
		Mutation: repository.NativeRegistrationMutation{Attempted: true, Confirmed: true, Affected: 1},
	}
}

func nativeActivationPresentationReject(t *testing.T, ctx context.Context, page frontend.PageContext, receipt repository.NativeRegistrationActivation) {
	t.Helper()
	result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(ctx, page, receipt)
	if !errors.Is(err, ErrNativeRegistrationActivationPresentation) || !reflect.DeepEqual(result, frontend.RegistrationResult{}) {
		t.Fatalf("unconfirmed/private input produced a terminal result: %v", err)
	}
}

func TestNativeActivationPresentationActualConfirmedIdentity(t *testing.T) {
	page, receipt := nativeActivationPresentationPage(), nativeActivationPresentationReceipt()
	result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(context.Background(), page, receipt)
	if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.RegistrationActivationSucceeded ||
		result.View.Activation == nil || result.View.Activation.UserID != "1001" || result.View.Activation.Nickname != receipt.Nickname ||
		!reflect.DeepEqual(result.View.PageContext, page) {
		t.Fatal("actual confirmed activation did not map to the fixed terminal ABI", err)
	}
	if err := frontend.ValidateRegistrationView(result.View); err != nil {
		t.Fatal(err)
	}
}

func TestNativeActivationPresentationConfirmedNoMatchHasNoIdentity(t *testing.T) {
	// These are source branches with nil store error and the same zero receipt,
	// not independent SQL proofs of those branches.
	for _, branch := range []string{"absent user", "already active", "code mismatch"} {
		t.Run(branch, func(t *testing.T) {
			result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(
				context.Background(), nativeActivationPresentationPage(), repository.NativeRegistrationActivation{})
			if err != nil || result.Status != http.StatusOK || result.View.Outcome != frontend.RegistrationActivationFailed ||
				result.View.Activation == nil || result.View.Activation.UserID != "" || result.View.Activation.Nickname != "" {
				t.Fatal("confirmed negative read fabricated or leaked an identity", err)
			}
			if err := frontend.ValidateRegistrationView(result.View); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestNativeActivationPresentationUnknownAndAttemptedNeverBecomeFailure(t *testing.T) {
	cases := []repository.NativeRegistrationActivation{
		{Mutation: repository.NativeRegistrationMutation{Unknown: true}},
		{Mutation: repository.NativeRegistrationMutation{Attempted: true}},
		{Mutation: repository.NativeRegistrationMutation{Attempted: true, Unknown: true}},
		{Mutation: repository.NativeRegistrationMutation{Attempted: true, Confirmed: true, Unknown: true, Affected: 1}},
		{Mutation: repository.NativeRegistrationMutation{Confirmed: true, Affected: 1}},
	}
	for i, receipt := range cases {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
		})
	}
}

func TestNativeActivationPresentationMatchedReadbackIncompleteIsNotFailure(t *testing.T) {
	receipt := nativeActivationPresentationReceipt()
	receipt.Activated = false
	nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
	receipt.Mutation = repository.NativeRegistrationMutation{}
	nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
}

func TestNativeActivationPresentationSuccessRequiresCompleteMutationReceipt(t *testing.T) {
	changes := []func(*repository.NativeRegistrationActivation){
		func(v *repository.NativeRegistrationActivation) { v.Matched = false },
		func(v *repository.NativeRegistrationActivation) { v.UserID = 0 },
		func(v *repository.NativeRegistrationActivation) { v.UserID = -1 },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Attempted = false },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Confirmed = false },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Unknown = true },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Affected = 0 },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Affected = 2 },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Affected = -1 },
		func(v *repository.NativeRegistrationActivation) { v.Mutation.Identity = v.UserID },
	}
	for i, change := range changes {
		t.Run(strconv.Itoa(i), func(t *testing.T) {
			receipt := nativeActivationPresentationReceipt()
			change(&receipt)
			nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
		})
	}
}

func TestNativeActivationPresentationUnmatchedResidualIdentityIsNotConfirmedNegative(t *testing.T) {
	for _, receipt := range []repository.NativeRegistrationActivation{
		{UserID: 1001}, {Nickname: "private residual nickname"},
		{Mutation: repository.NativeRegistrationMutation{Stage: "late write"}},
	} {
		nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
	}
}

func TestNativeActivationPresentationAffectedKnownMatchesSealedStoreContract(t *testing.T) {
	for _, known := range []bool{false, true} {
		receipt := nativeActivationPresentationReceipt()
		receipt.Mutation.AffectedKnown = known
		result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(
			context.Background(), nativeActivationPresentationPage(), receipt)
		if err != nil || result.View.Outcome != frontend.RegistrationActivationSucceeded {
			t.Fatal("AffectedKnown fabricated an incompatible sealed-store requirement", err)
		}
	}
}

func TestNativeActivationPresentationCanonicalSelectedSiteAndPublicSID(t *testing.T) {
	for _, site := range []string{"", "0", "-1", "01000", "+1000", " 1000", "1000&sid=private", "9223372036854775808"} {
		page := nativeActivationPresentationPage()
		page.SiteID = site
		nativeActivationPresentationReject(t, context.Background(), page, nativeActivationPresentationReceipt())
	}
	page := nativeActivationPresentationPage()
	page.SID = "private incoming SID"
	nativeActivationPresentationReject(t, context.Background(), page, nativeActivationPresentationReceipt())
}

func TestNativeActivationPresentationOnlyOriginalSameSiteLogin(t *testing.T) {
	for _, site := range []string{"1000", "123", "9223372036854775807"} {
		page := nativeActivationPresentationPage()
		page.SiteID = site
		for _, receipt := range []repository.NativeRegistrationActivation{nativeActivationPresentationReceipt(), {}} {
			result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(context.Background(), page, receipt)
			if err != nil {
				t.Fatal(err)
			}
			link := result.View.Activation.Login
			parsed, err := url.Parse(link.URL)
			if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" || parsed.Path != frontend.LoginPath ||
				len(parsed.Query()) != 1 || parsed.Query().Get("siteid") != site || len(parsed.Query()["siteid"]) != 1 ||
				link.Key != "login" || link.Label != "\u70b9\u51fb\u6b64\u767b\u5f55" ||
				link.PendingReason != "" {
				t.Fatal("activation login added SID/class/body query, duplicate or external capability")
			}
		}
	}
}

func TestNativeActivationPresentationNoCreationRetryRedirectCookieOrExtraBody(t *testing.T) {
	for _, receipt := range []repository.NativeRegistrationActivation{nativeActivationPresentationReceipt(), {}} {
		result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(
			context.Background(), nativeActivationPresentationPage(), receipt)
		if err != nil {
			t.Fatal(err)
		}
		view := result.View
		if result.RedirectURL != "" || len(result.SetCookies) != 0 || view.Form != nil || view.SMS != nil || view.Receipt != nil ||
			view.CustomLayout != nil || view.Message != "" || view.Remark != "" || len(view.ReturnLinks) != 0 ||
			view.Mode != "" || view.SMSOverride || view.SID != "" || view.Outcome == frontend.RegistrationCreated {
			t.Fatal("activation became creation, replay, login or an extra terminal body")
		}
	}
}

func TestNativeActivationPresentationPlainNicknameAndCanonicalMaximumUserID(t *testing.T) {
	for _, nickname := range []string{"", " actual nickname ", "<script>alert(1)</script>&", "\u6635\u79f0"} {
		receipt := nativeActivationPresentationReceipt()
		receipt.UserID, receipt.Nickname = math.MaxInt64, nickname
		result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(
			context.Background(), nativeActivationPresentationPage(), receipt)
		if err != nil || result.View.Activation == nil || result.View.Activation.Nickname != nickname ||
			result.View.Activation.UserID != "9223372036854775807" {
			t.Fatal("actual nickname was trimmed/pre-escaped or actual ID was replaced", err)
		}
	}
}

func TestNativeActivationPresentationUsesActualFrontendValidator(t *testing.T) {
	for _, nickname := range []string{string([]byte{0xff}), "private\x00nickname"} {
		receipt := nativeActivationPresentationReceipt()
		receipt.Nickname = nickname
		nativeActivationPresentationReject(t, context.Background(), nativeActivationPresentationPage(), receipt)
	}
	page := nativeActivationPresentationPage()
	page.Stylesheets = []string{"https://outside.test/private.css"}
	nativeActivationPresentationReject(t, context.Background(), page, nativeActivationPresentationReceipt())
	page = nativeActivationPresentationPage()
	page.Navigation = &frontend.NativeAccountNavigation{
		State: frontend.NativeAccountGuest, LoginURL: "/waplogin.html?siteid=9999",
		RegistrationPendingReason: "pending",
	}
	nativeActivationPresentationReject(t, context.Background(), page, nativeActivationPresentationReceipt())
	page.Navigation.LoginURL = "/waplogin.html?siteid=1000&sid=private"
	nativeActivationPresentationReject(t, context.Background(), page, nativeActivationPresentationReceipt())
}

func TestNativeActivationPresentationContextAndErrorPrivacy(t *testing.T) {
	page, receipt := nativeActivationPresentationPage(), nativeActivationPresentationReceipt()
	receipt.Nickname = "private\x00identity-code"
	result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(context.Background(), page, receipt)
	if !reflect.DeepEqual(result, frontend.RegistrationResult{}) || !errors.Is(err, ErrNativeRegistrationActivationPresentation) ||
		strings.Contains(err.Error(), "identity-code") {
		t.Fatal("unconfirmed presentation leaked private input")
	}
	nativeActivationPresentationReject(t, nil, page, nativeActivationPresentationReceipt())
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	result, err = (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(canceled, page, nativeActivationPresentationReceipt())
	if !errors.Is(err, context.Canceled) || !errors.Is(err, ErrNativeRegistrationActivationPresentation) ||
		!reflect.DeepEqual(result, frontend.RegistrationResult{}) {
		t.Fatal("canceled presentation produced a terminal outcome")
	}
}

func TestNativeActivationPresentationClonesSharedContextWithoutMutation(t *testing.T) {
	page := nativeActivationPresentationPage()
	page.Stylesheets = []string{frontend.StylesheetPath}
	page.InlineCSS = []string{"body { color: #123; }"}
	navigation, err := PlanNativeMemberNavigation(page, false)
	if err != nil {
		t.Fatal(err)
	}
	page.Navigation = navigation
	original := frontend.ClonePageContext(page)
	result, err := (NativeRegistrationActivationPresentation{}).PresentNativeRegistrationActivation(
		context.Background(), page, nativeActivationPresentationReceipt())
	if err != nil || !reflect.DeepEqual(page, original) {
		t.Fatal("shared admitted context was modified", err)
	}
	result.View.Stylesheets[0] = "/changed.css"
	result.View.InlineCSS[0] = "body { color: #456; }"
	result.View.Navigation.LoginURL = "/changed.html"
	if !reflect.DeepEqual(page, original) {
		t.Fatal("returned context aliases the shared admitted context")
	}
}
