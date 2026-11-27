package frontend

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// Ordinary authored tests: NOTRUN. All values/bindings here are test fixtures,
// never real purchase results, production defaults or a backend fallback.
func groupBuyFixture() GroupBuyView {
	v := GroupBuyView{PageContext: PageContext{SiteID: "1000", ClassID: "0", SID: "actual-fixture-sid", Lang: "0",
		Navigation: &NativeAccountNavigation{State: NativeAccountMember, LoginURL: LoginPath + "?siteid=1000", MyFileURL: MyFilePath + "?siteid=1000", LogoutURL: LogoutPath + "?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}},
		SourceVersion: "2", Outcome: GroupBuyReady, ActorUserID: "1001", AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true,
		Purchase: &GroupBuyPurchaseDisplay{Num: "2", ToID: "102", BackURL: "/myfile.html?siteid=1000", CurrentRMBF2: "123.45", CurrentExpiry: "actual-original-expiry", PriceRank: "14", FormattingConfirmed: true,
			CurrentIdentity: &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "actual-current-identity"}}}, TargetName: &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "actual-formatted-target"}}},
			Preview: GroupBuyControl{URL: GroupBuyPath, Bound: true}, Payment: GroupBuyControl{URL: GroupBuyPath, Bound: true}}}
	groupBuyFixtureLinks(&v)
	return v
}

func groupBuyFixtureLinks(v *GroupBuyView) {
	v.Links = make(map[string]GroupBuyControl)
	for key, spec := range groupBuyLinkSpecs(*v) {
		v.Links[key] = GroupBuyControl{URL: spec.Path + "?" + spec.Query.Encode(), Bound: true}
	}
	v.Links["up"] = GroupBuyControl{PendingReason: "actual-group-info-provider-pending"}
}

func groupBuyHTML(t *testing.T, v GroupBuyView) string {
	t.Helper()
	var body bytes.Buffer
	if err := RenderGroupBuyPage(&body, v); err != nil {
		t.Fatal(err)
	}
	return body.String()
}

func groupBuyForm(t *testing.T, body, name string) string {
	t.Helper()
	start := strings.Index(body, "<form name=\""+name+"\"")
	if start < 0 {
		t.Fatalf("original form missing: %s", name)
	}
	end := strings.Index(body[start:], "</form>")
	if end < 0 {
		t.Fatal("original form not closed")
	}
	return body[start : start+end+len("</form>")]
}

func groupBuyOrder(t *testing.T, body string, markers ...string) {
	t.Helper()
	last := -1
	for _, marker := range markers {
		at := strings.Index(body, marker)
		if at <= last {
			t.Fatalf("original group purchase order changed at %s", marker)
		}
		last = at
	}
}

func groupBuyError(text string) *HomepageContent {
	return &HomepageContent{Template: "{{index .Values \"error\"}}", Values: map[string]string{"error": text}}
}

func TestGroupBuyOriginalDynamicHTMLAndFormOrder(t *testing.T) {
	v := groupBuyFixture()
	v.Error = groupBuyError("actual-ERROR")
	body := groupBuyHTML(t, v)
	groupBuyOrder(t, body, "data-native-slot=\"header\"", "class=\"subtitle\">\u8d2d\u4e70\u8eab\u4efd\u7ea7\u522b", "class=\"tip\">actual-ERROR", "\u6211\u5f53\u524dRMB:", "123.45", "\u5145\u503c", "actual-current-identity", "actual-original-expiry", "actual-formatted-target", "name=\"g1\"", "\u4e00\u5171\u9700\u8981RMB:", "14.00", "name=\"f\"", "\u6709\u6548\u671f\u4ece\u8d2d\u4e70\u65e5\u7b97\u8d77", "class=\"btBox\"", "\u8fd4\u56de\u4e0a\u7ea7", "\u8fd4\u56de\u9996\u9875", "data-native-slot=\"footer\"")
	preview := groupBuyForm(t, body, "g1")
	payment := groupBuyForm(t, body, "f")
	groupBuyOrder(t, preview, "method=\"get\"", "type=\"text\" name=\"num\"", "size=\"2\"", "name=\"classid\"", "name=\"siteid\"", "name=\"toid\"", "name=\"sid\"", "name=\"bt\"")
	groupBuyOrder(t, payment, "method=\"post\"", "type=\"text\" name=\"changePW\" value=\"\"", "name=\"siteid\"", "name=\"backurl\"", "name=\"toid\"", "name=\"num\"", "name=\"sid\"", "name=\"action\" value=\"add\"", "name=\"g\"")
	if strings.Contains(preview, "name=\"action\"") || strings.Contains(preview, "name=\"backurl\"") || strings.Contains(payment, "name=\"classid\"") || strings.Contains(payment, "type=\"password\"") || strings.Contains(strings.ToLower(body), ".aspx") {
		t.Fatal("original HTML fields/types or native targets silently changed")
	}
}

func TestGroupBuyBackendNumAndPriceNotRecomputed(t *testing.T) {
	v := groupBuyFixture()
	v.Purchase.Num, v.Purchase.PriceRank, v.Purchase.CurrentRMBF2 = "1000", "7000", "-0.00"
	body := groupBuyHTML(t, v)
	if strings.Count(body, "name=\"num\" value=\"1000\"") != 2 || !strings.Contains(body, "\uffe57000.00") || !strings.Contains(body, "\uffe5-0.00") || strings.Contains(body, "max=\"100\"") || strings.Contains(body, "<script") || strings.Contains(body, "onchange=") {
		t.Fatal("backend >100=>1000 value/price/f2 altered or invented JavaScript clamp")
	}
	for _, id := range []string{"102", "104", "105", "106", "999"} {
		v.Purchase.ToID = id
		if strings.Count(groupBuyHTML(t, v), "name=\"toid\" value=\""+id+"\"") != 2 {
			t.Fatal("target ID restricted to a hardcoded four-group price table")
		}
	}
	v.Purchase.Num, v.Purchase.PriceRank = " -3 ", "-41"
	body = groupBuyHTML(t, v)
	if strings.Count(body, "name=\"num\" value=\" -3 \"") != 2 || !strings.Contains(body, "\uffe5-41.00") {
		t.Fatal("backend business display values normalized by frontend")
	}
}

func TestGroupBuyOriginalInfoAndNoVersionOneBanner(t *testing.T) {
	for code, marker := range map[string]string{"PWERR": "\u5bc6\u7801\u9519\u8bef", "NUM": "\u91d1\u989d\u9700\u8981\u6570\u5b57", "NOTMONEY": "\u4f60\u7684RMB\u53ea\u6709123.45"} {
		v := groupBuyFixture()
		v.Info = code
		body := groupBuyHTML(t, v)
		if !strings.Contains(body, marker) || !strings.Contains(body, "name=\"f\"") {
			t.Fatal("source INFO banner or original purchase content removed")
		}
	}
	for _, code := range []string{"WAITING", "NOTUSER", "original-unknown"} {
		v := groupBuyFixture()
		v.Info = code
		body := groupBuyHTML(t, v)
		if strings.Contains(body, "\u79d2\u540e\u8d2d\u4e70") || strings.Contains(body, "\u7528\u6237\u4e0d\u5b58") || strings.Contains(body, code) || !strings.Contains(body, "name=\"f\"") {
			t.Fatal("ver1/unknown banner invented in original ver2")
		}
	}
	v := groupBuyFixture()
	v.SourceVersion = "1"
	var body bytes.Buffer
	if err := RenderGroupBuyPage(&body, v); err == nil || body.Len() != 0 {
		t.Fatal("unsupported WML protocol silently rendered as version2 HTML")
	}
}

func TestGroupBuyFourSuppressionBranchesAndRealCommit(t *testing.T) {
	for _, code := range []string{"OK", "CLOSE", "NOTRIGHT", "MASTERNO"} {
		v := groupBuyFixture()
		v.Info, v.Purchase = code, nil
		if code == "OK" {
			v.PurchaseCommitted, v.VisitReached, v.RetryForbidden = true, true, true
		}
		groupBuyFixtureLinks(&v)
		body := groupBuyHTML(t, v)
		if strings.Contains(body, "name=\"f\"") || strings.Contains(body, "name=\"g1\"") || strings.Contains(body, "\u6211\u5f53\u524dRMB") || !strings.Contains(body, "<b>") || !strings.Contains(body, "\u8fd4\u56de\u4e0a\u7ea7") {
			t.Fatal("original INFO suppression or return navigation changed")
		}
	}
	v := groupBuyFixture()
	v.Info, v.Purchase = "OK", nil
	groupBuyFixtureLinks(&v)
	for _, state := range []struct{ Commit, Visit, Retry bool }{{false, false, false}, {true, false, true}, {true, true, false}} {
		v.PurchaseCommitted, v.VisitReached, v.RetryForbidden = state.Commit, state.Visit, state.Retry
		var body bytes.Buffer
		if err := RenderGroupBuyPage(&body, v); err == nil || body.Len() != 0 {
			t.Fatal("unconfirmed/partial backend writes produced purchase success")
		}
	}
	v = groupBuyFixture()
	v.PurchaseCommitted, v.RetryForbidden = true, true
	if _, err := RenderGroupBuyHTML(context.Background(), v); err == nil {
		t.Fatal("partial debit failure exposed a retry/payment form")
	}
}

func TestGroupBuyBackendDeniedMissingAndReturnProviderPending(t *testing.T) {
	for _, outcome := range []GroupBuyOutcome{GroupBuyDenied, GroupBuyMissing} {
		v := groupBuyFixture()
		v.Outcome, v.Purchase = outcome, nil
		v.Error = groupBuyError("actual-backend-denied-or-missing<&>")
		groupBuyFixtureLinks(&v)
		body := groupBuyHTML(t, v)
		if !strings.Contains(body, "actual-backend-denied-or-missing&lt;&amp;&gt;") || strings.Contains(body, "name=\"f\"") || !strings.Contains(body, "actual-group-info-provider-pending") || strings.Contains(body, "href=\"/bbs/togroupinfo.html") {
			t.Fatal("backend denied/missing outcome guessed or group-info provider faked")
		}
		v.Error = nil
		if err := ValidateGroupBuyView(v); err == nil {
			t.Fatal("actual denied/missing error swallowed")
		}
	}
	v := groupBuyFixture()
	v.Purchase.TargetName = &MyFileDisplayContent{}
	if !strings.Contains(groupBuyHTML(t, v), "\u4f60\u8981\u8d2d\u4e70\u7684\u7ea7\u522b:<b></b>") {
		t.Fatal("actual empty formatted target became missing identity or placeholder")
	}
}

func TestGroupBuyExactF2AndOrderedSafeFormatterOutput(t *testing.T) {
	v := groupBuyFixture()
	v.Purchase.CurrentIdentity = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Text: "before<&>"}, {Image: &MyFileDisplayImage{URL: "/fixture/identity.gif", Alt: ""}}, {Text: "after"}}}
	v.Purchase.TargetName = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Image: &MyFileDisplayImage{URL: "/fixture/target.gif", Alt: "original-alt"}}, {Text: "actual-formatted-label"}}}
	body := groupBuyHTML(t, v)
	groupBuyOrder(t, body, "before&lt;&amp;&gt;", "/fixture/identity.gif", "after", "/fixture/target.gif", "actual-formatted-label")
	for _, raw := range []string{"123", "123.4", "123.456", "1e2", "1,234.00", "NaN"} {
		bad := groupBuyFixture()
		bad.Purchase.CurrentRMBF2 = raw
		if err := ValidateGroupBuyView(bad); err == nil {
			t.Fatal("raw/unformatted RMB falsely accepted as original f2")
		}
	}
	v.Purchase.FormattingConfirmed = false
	if err := ValidateGroupBuyView(v); err == nil {
		t.Fatal("raw backend subclassName metadata falsely claimed formatted")
	}
	v = groupBuyFixture()
	v.Purchase.CurrentIdentity = nil
	if err := ValidateGroupBuyView(v); err == nil {
		t.Fatal("missing identity formatter output became an empty string")
	}
	for _, raw := range []string{"javascript:alert(1)", "//example.invalid/private.gif", "/fixture/a.gif?sid=private", "/fixture/a.aspx", "/fixture/%61.gif", "/fixture/../private.gif"} {
		bad := groupBuyFixture()
		bad.Purchase.TargetName = &MyFileDisplayContent{Parts: []MyFileDisplayPart{{Image: &MyFileDisplayImage{URL: raw, Alt: "actual"}}}}
		if err := ValidateGroupBuyView(bad); err == nil {
			t.Fatal("unqualified/unsafe formatter image accepted")
		}
	}
}

func TestGroupBuyPendingControlsPreserveAllOriginalFields(t *testing.T) {
	v := groupBuyFixture()
	pending := GroupBuyControl{PendingReason: "real-payment-provider-pending"}
	v.Purchase.Preview, v.Purchase.Payment = pending, pending
	body := groupBuyHTML(t, v)
	for _, name := range []string{"g1", "f"} {
		form := groupBuyForm(t, body, name)
		if !strings.Contains(form, "<fieldset disabled>") || strings.Contains(form, " action=") || !strings.Contains(form, "type=\"submit\"") {
			t.Fatal("unbound purchase controls deleted or falsely activated")
		}
	}
	for _, field := range []string{"changePW", "siteid", "backurl", "toid", "num", "sid", "action", "g", "classid", "bt"} {
		if !strings.Contains(body, "name=\""+field+"\"") {
			t.Fatalf("original control disappeared: %s", field)
		}
	}
	if !strings.Contains(body, "real-payment-provider-pending") {
		t.Fatal("pending controls lacked actual reason")
	}
	v.Purchase.Payment = GroupBuyControl{URL: GroupBuyPath}
	if err := ValidateGroupBuyView(v); err == nil {
		t.Fatal("URL rewrite alone proved payment binding")
	}
}

func TestGroupBuyNativeContextAndBackendIdentityNotSID(t *testing.T) {
	v := groupBuyFixture()
	v.SID = ""
	if err := ValidateGroupBuyView(v); err != nil {
		t.Fatal("backend member with original empty SID rejected", err)
	}
	v.Navigation.State, v.Navigation.MyFileURL, v.Navigation.LogoutURL = NativeAccountGuest, "", ""
	if err := ValidateGroupBuyView(v); err == nil {
		t.Fatal("nonempty actor field fabricated backend member state")
	}
	for _, raw := range []string{"/chinabank_wap/selbank_wap.aspx?siteid=1000", "/chinabank_wap/selbank_wap.html?siteid=2000", "/chinabank_wap/selbank_wap.html?siteid=1000&classid=0", "/chinabank_wap/selbank_wap.html?siteid=1000&siteid=1000", "https://example.invalid/selbank_wap.html?siteid=1000"} {
		bad := groupBuyFixture()
		bad.Links["recharge"] = GroupBuyControl{URL: raw, Bound: true}
		if err := ValidateGroupBuyView(bad); err == nil {
			t.Fatal("original recharge role/query or native provider changed")
		}
	}
	v = groupBuyFixture()
	v.Purchase.BackURL = "/myfile.html?siteid=1000&sid=actual-fixture-sid"
	if err := ValidateGroupBuyView(v); err != nil {
		t.Fatal("actual native return SID was dropped", err)
	}
	v.Purchase.BackURL = "/myfile.html?siteid=1000&sid=other"
	if err := ValidateGroupBuyView(v); err == nil {
		t.Fatal("foreign return SID accepted")
	}
	v.Purchase.BackURL = ""
	if !strings.Contains(groupBuyForm(t, groupBuyHTML(t, v), "f"), "name=\"backurl\" value=\"\"") {
		t.Fatal("frontend invented an empty-backurl business default")
	}
}

func TestGroupBuyCustomLayoutPreservesWholeOriginalBody(t *testing.T) {
	v := groupBuyFixture()
	v.CustomLayout = &NativePageLayout{Template: "<!doctype html><html lang=\"{{.Layout.HTMLLang}}\" data-kelin-unified=\"1\"><head>{{template \"native-page-head\" .}}</head><body class=\"kl-native\">{{template \"native-header\" .Layout}}<section class=\"actual-native-custom-shell\">{{template \"native-page-body\" .Page}}</section>{{template \"native-footer\" .Layout}}</body></html>"}
	body := groupBuyHTML(t, v)
	if !strings.Contains(body, "actual-native-custom-shell") || !strings.Contains(body, "name=\"g1\"") || !strings.Contains(body, "name=\"f\"") || !strings.Contains(body, ".kl-group-buy fieldset") {
		t.Fatal("custom native layout lost source body or scoped form reset")
	}
	v.CustomLayout.Template = strings.Replace(v.CustomLayout.Template, "{{template \"native-page-body\" .Page}}", "<div>fake purchase ready</div>", 1)
	var out bytes.Buffer
	if err := RenderGroupBuyPage(&out, v); err == nil || out.Len() != 0 {
		t.Fatal("custom layout replaced original business body or leaked partial output")
	}
}

func TestGroupBuyRendererClosureContextAndNoMutationOfInput(t *testing.T) {
	v := groupBuyFixture()
	beforeCSS := len(v.InlineCSS)
	beforeText := v.Purchase.TargetName.Parts[0].Text
	body, err := RenderGroupBuyHTML(context.Background(), v)
	if err != nil || len(body) == 0 || len(v.InlineCSS) != beforeCSS || v.Purchase.TargetName.Parts[0].Text != beforeText || v.Purchase.Num != "2" {
		t.Fatal("byte renderer did not buffer complete page or changed backend-owned data")
	}
	sharedCSS, err := files.ReadFile("assets/frontend.css")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), ".kl-group-buy input[type=text]{width:auto;max-width:100%}") || strings.Contains(string(sharedCSS), ".kl-group-buy input[type=text]") {
		t.Fatal("page-scoped compact width missing or shared CSS was modified")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if body, err := RenderGroupBuyHTML(ctx, v); err == nil || body != nil {
		t.Fatal("cancelled renderer published a body")
	}
	if body, err := RenderGroupBuyHTML(nil, v); err == nil || body != nil {
		t.Fatal("missing renderer context silently defaulted")
	}
	v.DisplayConfirmed = false
	if body, err := RenderGroupBuyHTML(context.Background(), v); err == nil || body != nil {
		t.Fatal("unconfirmed backend display became a fake page")
	}
}
