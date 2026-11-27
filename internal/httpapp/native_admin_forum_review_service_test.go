package httpapp

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func TestNativeAdminForumReviewHTTPInputPreservesOriginalCSVAndCheckboxOrder(t *testing.T) {
	form := url.Values{"CommandType": {"UnCheck"}, "hidHangBiaoShis": {"71,7,71"}, "csrf": {"token"}, "chkSelect": {"71", "7", "71"}, "TextBox3": {"99"}, "TextBox1": {"999"}}
	values, err := legacy.ParseRequestValues("page=2", []byte(form.Encode()), "utf-8")
	if err != nil { t.Fatal(err) }
	request, err := nativeAdminForumReviewInput(values)
	if err != nil || request.Command != "uncheck" || request.Selection != "71,7,71" { t.Fatal(request, err) }
}

func TestNativeAdminForumReviewHTTPFilterRunsOnWholeCSVBeforeSplitting(t *testing.T) {
	input := auth.NativeAdminForumReviewRequest{Command: "check", Selection: "71,72,73"}
	out, err := nativeAdminForumReviewFilterIntent(input, legacy.InputFilter{KLIn: "72"})
	if err != nil || out.Selection != "71,*,73" || input.Selection != "71,72,73" { t.Fatal(out, input, err) }
	if _, err := nativeAdminForumReviewFilterIntent(input, legacy.InputFilter{KLIn: "check"}); !errors.Is(err, auth.ErrNativeAdminForumReviewInput) { t.Fatal("filtered command still admitted", err) }
}

func TestNativeAdminForumReviewHTTPInputRejectsAuthorityAndDuplicateMutationControls(t *testing.T) {
	base := url.Values{"CommandType": {"Check"}, "hidHangBiaoShis": {"71,72"}, "csrf": {"token"}}
	for _, attack := range []string{"ActorRole", "siteid", "userid", "ownerid", "expected_ischeck", "needpassword", "action", "DDL", "__VIEWSTATE"} {
		form := url.Values{}; for key, value := range base { form[key] = value }; form.Set(attack, "1")
		parsed, _ := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
		if _, err := nativeAdminForumReviewInput(parsed); !errors.Is(err, auth.ErrNativeAdminForumReviewInput) { t.Fatal(attack, err) }
	}
	for _, field := range []string{"CommandType", "hidHangBiaoShis", "csrf"} {
		form := url.Values{}; for key, value := range base { form[key] = value }; form[field] = []string{form.Get(field), form.Get(field)}
		parsed, _ := legacy.ParseRequestValues("", []byte(form.Encode()), "utf-8")
		if _, err := nativeAdminForumReviewInput(parsed); err == nil { t.Fatal("duplicate control accepted", field) }
	}
	parsed, _ := legacy.ParseRequestValues("CommandType=UnCheck", []byte(base.Encode()), "utf-8")
	if _, err := nativeAdminForumReviewInput(parsed); err == nil { t.Fatal("query mutation control accepted") }
}

func TestNativeAdminForumReviewHTTPConstructorCannotInventBinderOrCommandPool(t *testing.T) {
	if _, err := NewNativeAdminForumReviewService(nil, repository.NativeAdminDirectPool{}, repository.NativeAdminForumReviewSchema{}, nil); err == nil { t.Fatal("missing native producer enabled") }
	reads := &NativeAdminReads{}
	if err := reads.InstallNativeAdminForumReview(&NativeAdminForumReviewService{reads: reads}); err == nil { t.Fatal("empty binder/command installed") }
	if err := reads.InstallNativeAdminForumReview(&NativeAdminForumReviewService{reads: &NativeAdminReads{}}); err == nil { t.Fatal("foreign native owner installed") }
}

func TestNativeAdminForumReviewHTTPMessagePreservesPrefixAndMarksUnconfirmed(t *testing.T) {
	out := auth.NativeAdminForumReviewResult{Version: 1, FailedIndex: 1, Unconfirmed: true, Entries: []auth.NativeAdminForumReviewEntry{{Confirmed: true, Matched: true, Changed: true}}}
	message := nativeAdminForumReviewMessage(out)
	if !strings.Contains(message, "1") || strings.Contains(message, "transport") || nativeAdminForumReviewStatus(out, errors.New("transport")) != 503 { t.Fatal(message) }
	if nativeAdminForumReviewStatus(auth.NativeAdminForumReviewResult{}, repository.ErrNativeAdminDirectForumReviewDenied) != 403 { t.Fatal("authority denial lost") }
}
