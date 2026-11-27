package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func groupPresentationFixture(t *testing.T) (context.Context, httpapp.NativeGroupBuyPageView) {
	t.Helper()
	buy, info, _ := groupBuyMainFixture(t)
	engine := gin.New()
	engine.GET(frontend.HomepagePath, func(*gin.Context) {})
	engine.GET(frontend.MyFilePath, func(*gin.Context) {})
	engine.GET("/bbs/tomoneyinfo.html", func(*gin.Context) {})
	groupBuyMainInstall(t, buy, info, engine)
	ctx := context.WithValue(context.Background(), nativeAccountGroupPresentationContextKey{}, nativeAccountGroupPresentationControls{purchase: buy, info: info})
	page := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "fixture-admitted-sid", Lang: "0",
		Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember, LoginURL: frontend.LoginPath + "?siteid=1000",
			MyFileURL: frontend.MyFilePath + "?siteid=1000", LogoutURL: frontend.LogoutPath + "?siteid=1000", RegistrationURL: "/wapreg.html?siteid=1000"}}
	return ctx, httpapp.NativeGroupBuyPageView{PageContext: page, SourceVersion: "2", ActorUserID: "1001", Num: "1000", ToID: "102",
		BackURL: "/myfile.html?siteid=1000", CurrentRMB: "123.455", CurrentIdentityName: "/NetImages/VIP.PNG#ff0000_2_3",
		TargetName: "/NetImages/VIP2.PNG#ff0000_2_3", Price: 5000, CurrentExpiry: "fixture-real-expiry-phase", ExpiryDisplayConfirmed: true}
}

func TestNativeGroupPresentationLatestIdentityAndTargetFormatting(t *testing.T) {
	for _, tc := range []struct{ input, lang, text, image, alt string }{
		{"", "0", "\u666e\u901a\u4f1a\u5458", "", ""}, {"#", "1", "\u666e\u901a\u6703\u54e1", "", ""},
		{"", "2", "Ordinary Members", "", ""}, {"Name#123_2_3", "0", "Name", "", ""},
		{"/NetImages/VIP.PNG#abc_2_3", "0", "", "/NetImages/VIP.PNG", "\u56fe"},
		{".gif", "0", ".gif", "", ""}, {"/VIP.JPEG", "0", "/VIP.JPEG", "", ""},
	} {
		v, err := nativeAccountGroupMyID(tc.input, tc.lang)
		if err != nil || v == nil || len(v.Parts) != 1 {
			t.Fatal(tc, v, err)
		}
		part := v.Parts[0]
		if tc.image == "" {
			if part.Image != nil || part.Text != tc.text {
				t.Fatal(tc, part)
			}
		} else if part.Image == nil || part.Image.URL != tc.image || part.Image.Alt != tc.alt {
			t.Fatal(tc, part)
		}
	}
	for _, tc := range []struct{ input, text, image string }{
		{"/NetImages/VIP.JPEG#abc_2_3", "", "/netimages/vip.jpeg"}, {"NAME#ABC", "name", ""},
		{"#ABC", "#abc", ""}, {"", "", ""}, {"Name.PNGsuffix", "name.pngsuffix", ""},
	} {
		v, err := nativeAccountGroupShowImg(tc.input)
		if err != nil || v == nil {
			t.Fatal(tc, err)
		}
		if tc.text == "" && tc.image == "" {
			if len(v.Parts) != 0 {
				t.Fatal(tc, v)
			}
			continue
		}
		if len(v.Parts) != 1 {
			t.Fatal(tc, v)
		}
		part := v.Parts[0]
		if tc.image == "" {
			if part.Image != nil || part.Text != tc.text {
				t.Fatal(tc, part)
			}
		} else if part.Image == nil || part.Image.URL != tc.image || part.Image.Alt != "load..." {
			t.Fatal(tc, part)
		}
	}
}

func TestNativeGroupPresentationRealPairsOriginalFieldsAndPendingDestinations(t *testing.T) {
	ctx, source := groupPresentationFixture(t)
	v, err := nativeAccountGroupBuyView(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if v.Purchase.CurrentRMBF2 != "123.46" || v.Purchase.Num != "1000" || v.Purchase.PriceRank != "5000" || v.Purchase.CurrentExpiry != source.CurrentExpiry || !v.Purchase.Preview.Bound || !v.Links["up"].Bound || !v.Links["home"].Bound || v.Links["recharge"].Bound {
		t.Fatal(v)
	}
	body, err := nativeAccountRenderGroupBuy(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"123.46", "5000.00", "name=\"g1\"", "name=\"f\"", "name=\"changePW\" value=\"\"", "/NetImages/VIP.PNG", "/netimages/vip2.png", "fixture-real-expiry-phase"} {
		if !strings.Contains(string(body), marker) {
			t.Fatal("missing original display", marker)
		}
	}
	if strings.Contains(string(body), "#ff0000") || strings.Contains(string(body), ".aspx") {
		t.Fatal("raw metadata or old target leaked")
	}
}

func TestNativeGroupPresentationSuppressedExpiryAndHonestSuccessReceipts(t *testing.T) {
	ctx, source := groupPresentationFixture(t)
	for _, info := range []string{"CLOSE", "NOTRIGHT", "MASTERNO"} {
		source.Info, source.ExpiryDisplayConfirmed, source.CurrentRMB = info, false, "not-a-decimal"
		v, err := nativeAccountGroupBuyView(ctx, source)
		if err != nil || v.Purchase != nil || len(v.Links) != 2 {
			t.Fatal(info, v, err)
		}
	}
	source.Info, source.VisitReached, source.RetryForbidden = "OK", true, true
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("INFO alone declared a purchase")
	}
	source.Receipts = []auth.NativeGroupBuyReceipt{{Stage: "identity", Attempted: true, Committed: true, ReadBackVerified: true, Rows: 0}, {Stage: "log", Attempted: true, Committed: true, ReadBackVerified: true, Rows: 0}}
	v, err := nativeAccountGroupBuyView(ctx, source)
	if err != nil || !v.PurchaseCommitted || v.Purchase != nil {
		t.Fatal(v, err)
	}
	source.Receipts[1].ReadBackVerified = false
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("unverified second write displayed success")
	}
	source.Info = "PWERR"
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("partial purchase exposed retry fields")
	}
}

func TestNativeGroupPresentationInfoPreservesRowsContactsAndInstalledRules(t *testing.T) {
	ctx, buy := groupPresentationFixture(t)
	source := httpapp.NativeGroupInfoPageView{PageContext: buy.PageContext, SourceVersion: "2", CurrentIdentityName: buy.CurrentIdentityName,
		CurrentExpiry: buy.CurrentExpiry, ExpiryDisplayConfirmed: true, BackURL: buy.BackURL, Manager: true,
		ManageURL: "/bbs/smalltypelist.html?siteid=1000&systype=card", DefaultContactCount: 2,
		Rows: []httpapp.NativeGroupInfoRow{{ID: 102, Price: 5, Name: buy.TargetName, MoneyRate: "2", ExperienceRate: "3",
			PurchaseURL: "/bbs/togroupbuy.html?siteid=1000&classid=0&toid=102", PermissionURL: "/bbs/togroupview.html?siteid=1000&classid=0&toid=102"}}, ContactNames: []string{"", "contact#color"}}
	for _, path := range []string{"/bbs/tomoneyinfo.html", "/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html"} {
		source.RuleLinks = append(source.RuleLinks, httpapp.NativeGroupInfoLink{URL: path + "?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000"})
	}
	v, err := nativeAccountGroupInfoView(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	if !v.Rows[0].Purchase.Bound || v.Rows[0].Permission.Bound || v.Manage.Bound || !v.Return.Bound || !v.RuleLinks[0].Bound || v.RuleLinks[1].Bound || v.DefaultContactCount != 2 || len(v.ContactNames) != 2 || v.Rows[0].Name.Parts[0].Image.URL != "/netimages/vip2.png" {
		t.Fatal(v)
	}
	if _, err := nativeAccountRenderGroupInfo(ctx, source); err != nil {
		t.Fatal(err)
	}
	source.PageContext.Navigation.State, source.PageContext.SID = frontend.NativeAccountGuest, ""
	if _, err := nativeAccountGroupInfoView(ctx, source); err == nil {
		t.Fatal("guest context carrying member-only navigation was admitted")
	}
	source.PageContext.Navigation = &frontend.NativeAccountNavigation{
		State: frontend.NativeAccountGuest, LoginURL: buy.PageContext.Navigation.LoginURL,
		RegistrationURL: buy.PageContext.Navigation.RegistrationURL,
	}
	if _, err := nativeAccountGroupInfoView(ctx, source); err != nil {
		t.Fatal("original guest read was blocked", err)
	}
}

func TestNativeGroupPresentationRejectsUnboundRawExpiryUnsafeImageAndVersion(t *testing.T) {
	ctx, source := groupPresentationFixture(t)
	if _, err := nativeAccountGroupBuyView(context.Background(), source); err == nil {
		t.Fatal("source created actual route capability")
	}
	source.ExpiryDisplayConfirmed = false
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("raw date treated as original expiry result")
	}
	source.ExpiryDisplayConfirmed, source.TargetName = true, "javascript:evil.png"
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("unsafe image rendered")
	}
	// Isolate the version guard from the preceding unsafe-image rejection.
	source.TargetName, source.SourceVersion = "/NetImages/VIP2.PNG#ff0000_2_3", "1"
	if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
		t.Fatal("unmigrated source version was claimed")
	}
	_, good := groupPresentationFixture(t)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := nativeAccountRenderGroupBuy(canceled, good); err == nil {
		t.Fatal("canceled renderer produced bytes")
	}
}

func TestNativeGroupPresentationModernVersionsPreserveSourceAndOriginalDisplay(t *testing.T) {
	for _, version := range []string{"2", "3"} {
		t.Run(version, func(t *testing.T) {
			ctx, source := groupPresentationFixture(t)
			source.SourceVersion = version
			buy, err := nativeAccountGroupBuyView(ctx, source)
			if err != nil || buy.SourceVersion != version || buy.Purchase == nil || buy.Purchase.CurrentRMBF2 != "123.46" ||
				buy.Purchase.CurrentExpiry != source.CurrentExpiry || buy.Purchase.TargetName.Parts[0].Image.URL != "/netimages/vip2.png" ||
				!buy.Links["up"].Bound || !buy.Links["home"].Bound || !buy.Purchase.Preview.Bound {
				t.Fatal("modern source was rewritten or original purchase projection changed", version, buy, err)
			}
			if _, err := nativeAccountRenderGroupBuy(ctx, source); err != nil {
				t.Fatal("modern purchase could not use its real renderer", version, err)
			}
			infoSource := httpapp.NativeGroupInfoPageView{PageContext: source.PageContext, SourceVersion: version,
				CurrentIdentityName: source.CurrentIdentityName, CurrentExpiry: source.CurrentExpiry, ExpiryDisplayConfirmed: true,
				BackURL: source.BackURL, Manager: true, ManageURL: "/bbs/smalltypelist.html?siteid=1000&systype=card", DefaultContactCount: 2,
				Rows: []httpapp.NativeGroupInfoRow{{ID: 102, Price: 5, Name: source.TargetName, MoneyRate: "2", ExperienceRate: "3",
					PurchaseURL: "/bbs/togroupbuy.html?siteid=1000&classid=0&toid=102", PermissionURL: "/bbs/togroupview.html?siteid=1000&classid=0&toid=102"}},
				ContactNames: []string{"", "contact#color"}}
			for _, path := range []string{"/bbs/tomoneyinfo.html", "/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html"} {
				infoSource.RuleLinks = append(infoSource.RuleLinks, httpapp.NativeGroupInfoLink{URL: path + "?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000"})
			}
			info, err := nativeAccountGroupInfoView(ctx, infoSource)
			if err != nil || info.SourceVersion != version || len(info.Rows) != 1 || len(info.ContactNames) != 2 || info.DefaultContactCount != 2 ||
				info.CurrentExpiry != source.CurrentExpiry || !info.Return.Bound || !info.Rows[0].Purchase.Bound || !info.RuleLinks[0].Bound ||
				info.Rows[0].Name.Parts[0].Image.URL != "/netimages/vip2.png" {
				t.Fatal("modern source was rewritten or original group-info projection changed", version, info, err)
			}
			if _, err := nativeAccountRenderGroupInfo(ctx, infoSource); err != nil {
				t.Fatal("modern group-info could not use its real renderer", version, err)
			}
		})
	}
}

func TestNativeGroupPresentationModernThreeKeepsAdmissionReceiptAndDisplayGuards(t *testing.T) {
	for _, scenario := range []string{"unbound", "navigation", "expiry", "image", "cross-site-purchase", "missing-receipts", "unverified-receipt"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, source := groupPresentationFixture(t)
			source.SourceVersion = "3"
			if scenario == "missing-receipts" || scenario == "unverified-receipt" {
				source.Info, source.VisitReached, source.RetryForbidden = "OK", true, true
				source.Receipts = []auth.NativeGroupBuyReceipt{{Stage: "identity", Attempted: true, Committed: true, ReadBackVerified: true}, {Stage: "log", Attempted: true, Committed: true, ReadBackVerified: true}}
			}
			if _, err := nativeAccountGroupBuyView(ctx, source); err != nil {
				t.Fatal("modern purchase guard baseline is invalid", scenario, err)
			}
			switch scenario {
			case "unbound":
				ctx = context.Background()
			case "navigation":
				source.PageContext.Navigation = nil
			case "expiry":
				source.ExpiryDisplayConfirmed = false
			case "image":
				source.TargetName = "javascript:evil.png"
			case "cross-site-purchase":
				source.BackURL = "/myfile.html?siteid=1001"
			case "missing-receipts":
				source.Receipts = nil
			case "unverified-receipt":
				source.Receipts[1].ReadBackVerified = false
			}
			if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
				t.Fatal("modern version bypassed original purchase guard", scenario)
			}
		})
	}
	ctx, source := groupPresentationFixture(t)
	source.SourceVersion, source.Info, source.VisitReached, source.RetryForbidden = "3", "OK", true, true
	source.Receipts = []auth.NativeGroupBuyReceipt{{Stage: "identity", Attempted: true, Committed: true, ReadBackVerified: true}, {Stage: "log", Attempted: true, Committed: true, ReadBackVerified: true}}
	view, err := nativeAccountGroupBuyView(ctx, source)
	if err != nil || view.SourceVersion != "3" || !view.PurchaseCommitted || view.Purchase != nil {
		t.Fatal("modern version failed honest success receipt projection", view, err)
	}
	infoSource := httpapp.NativeGroupInfoPageView{PageContext: source.PageContext, SourceVersion: "3", CurrentIdentityName: source.CurrentIdentityName,
		CurrentExpiry: source.CurrentExpiry, ExpiryDisplayConfirmed: true, BackURL: source.BackURL}
	for _, path := range []string{"/bbs/tomoneyinfo.html", "/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html"} {
		infoSource.RuleLinks = append(infoSource.RuleLinks, httpapp.NativeGroupInfoLink{URL: path + "?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000"})
	}
	if baseline, err := nativeAccountGroupInfoView(ctx, infoSource); err != nil || baseline.SourceVersion != "3" {
		t.Fatal("modern group-info guard baseline is invalid", baseline, err)
	}
	for _, scenario := range []string{"unbound", "navigation", "expiry", "image"} {
		current, currentContext := infoSource, ctx
		switch scenario {
		case "unbound":
			currentContext = context.Background()
		case "navigation":
			current.PageContext.Navigation = nil
		case "expiry":
			current.ExpiryDisplayConfirmed = false
		case "image":
			current.CurrentIdentityName = "javascript:evil.png"
		}
		if _, err := nativeAccountGroupInfoView(currentContext, current); err == nil {
			t.Fatal("modern version bypassed original group-info guard", scenario)
		}
	}
}

func TestNativeGroupPresentationRejectsOnlyUnsupportedSourceVersions(t *testing.T) {
	for _, version := range []string{"", "0", "1", "4", "5"} {
		ctx, source := groupPresentationFixture(t)
		if _, err := nativeAccountGroupBuyView(ctx, source); err != nil {
			t.Fatal("unsupported-version purchase baseline is invalid", err)
		}
		source.SourceVersion = version
		if _, err := nativeAccountGroupBuyView(ctx, source); err == nil {
			t.Fatal("unsupported purchase source was admitted", version)
		}
		infoSource := httpapp.NativeGroupInfoPageView{PageContext: source.PageContext, SourceVersion: "2", CurrentIdentityName: source.CurrentIdentityName,
			CurrentExpiry: source.CurrentExpiry, ExpiryDisplayConfirmed: true, BackURL: source.BackURL}
		for _, path := range []string{"/bbs/tomoneyinfo.html", "/bbs/totimeinfo.html", "/bbs/tolvlinfo.html", "/bbs/toxunzhanginfo.html"} {
			infoSource.RuleLinks = append(infoSource.RuleLinks, httpapp.NativeGroupInfoLink{URL: path + "?siteid=1000&backurl=%2Fmyfile.html%3Fsiteid%3D1000"})
		}
		if _, err := nativeAccountGroupInfoView(ctx, infoSource); err != nil {
			t.Fatal("unsupported-version group-info baseline is invalid", err)
		}
		infoSource.SourceVersion = version
		if _, err := nativeAccountGroupInfoView(ctx, infoSource); err == nil {
			t.Fatal("unsupported group-info source was admitted", version)
		}
	}
}

func TestNativeGroupPresentationProductionMainInjectsBothOriginalRenderers(t *testing.T) {
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(source), "configuredNativeAccountHandlerWithStorageGroupBuyWaBaoForumWebAndLinks(users, commandDB, settings, culture, authority, sessions, time.Now, manifest, resourceRoot, storage, siteFiles, nativeAccountRenderGroupBuy, nativeAccountRenderGroupInfo, nativeAccountWaBaoMemberPresentation, forumWeb, linkOptions)") != 1 {
		t.Fatal("production native account still omitted the original renderers or native friend-link options")
	}
}
