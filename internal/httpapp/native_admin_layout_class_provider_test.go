package httpapp

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/frontend"
	"kelin-go/internal/repository"
)

func TestNativeAdminLayoutDescriptorInventoryIsNotInstalledPermission(t *testing.T) {
	page := frontend.PageContext{SiteID: "1000", ClassID: "7"}
	layout := frontend.AdminLayoutClassLayoutView{AddClass: nativeAdminLayoutLink(NativeAdminWAPClassAddPath, "1000", "7")}
	frame := &nativeAdminLayoutFrame{page: nativeMemberResolvedPage{context: page}, descriptors: map[string]bool{}}
	collectNativeAdminLayoutDescriptors(reflect.ValueOf(layout), frame.descriptors)
	if !frame.OriginalNativeDescriptor("GET", layout.AddClass.URL, page) {
		t.Fatal("visible original descriptor incorrectly required an installed handler")
	}
	for _, target := range []string{NativeAdminWAPClassAddPath + "?siteid=2000&classid=7", NativeAdminWAPClassAddPath + "?siteid=1000&classid=8", NativeAdminWAPClassAddPath + "?siteid=1000&classid=7&action=gomod", "/admin/arbitrary.html?siteid=1000&classid=7"} {
		if frame.OriginalNativeDescriptor("GET", target, page) {
			t.Fatal("descriptor inventory admitted another target/scope/action", target)
		}
	}
	if frame.OriginalNativeDescriptor("POST", layout.AddClass.URL, page) {
		t.Fatal("a visible GET link manufactured a POST capability")
	}
}

func TestNativeAdminLayoutEditorSuccessSkipsCategoriesAndPreservesRealReturn(t *testing.T) {
	p := &NativeAdminLayoutClassProvider{Class: &NativeAdminWAPClassService{}}
	result := &NativeAdminWAPClassPageResult{}
	result.View.Info, result.View.ActionURL = "OK", NativeAdminWAPClassModifyPath
	result.View.Class.ClassID, result.View.Class.ParentID = 71, 7
	result.View.Modules = []repository.NativeAdminWAPClassModule{{TypeID: 9, Name: "must not consume"}}
	view := frontend.AdminLayoutClassPageView{Kind: frontend.AdminLayoutClassModify, SiteID: "1000", ClassID: "71"}
	if err := p.editorPage(result, &view); err != nil {
		t.Fatal(err)
	}
	if view.Modify == nil || !view.Modify.SuccessConfirmed || view.Modify.Info != "OK" || view.Modify.CategoriesConfirmed || view.Modify.FormOperationConfirmed || len(view.Modify.Categories) != 0 || view.Modify.MemberIdentity.URL != "" || view.Modify.ParentID != "7" || view.Modify.Return.URL != NativeAdminWAPLayoutPath+"?classid=7&siteid=1000" {
		t.Fatal("success ran extra category matching or returned fabricated parent", view.Modify)
	}
}

func TestNativeAdminLayoutWholeConversionRequiresRequestFrameAndNeverRetries(t *testing.T) {
	p := &NativeAdminLayoutClassProvider{}
	page := frontend.PageContext{SiteID: "1000", ClassID: "7"}
	if _, err := p.ConvertAdminLayoutBody(context.Background(), page, "raw"); !errors.Is(err, ErrNativeAdminWAPClass) {
		t.Fatal("whole conversion accepted an unattached context")
	}
	frame := &nativeAdminLayoutFrame{provider: p, page: nativeMemberResolvedPage{context: page}, raw: "raw"}
	ctx := context.WithValue(context.Background(), nativeAdminLayoutFrameKey{}, frame)
	// An absent real prepared conversion fails; no formatter/SQL callback or
	// identity/raw fallback may be invoked by the final presentation converter.
	if _, err := p.ConvertAdminLayoutBody(ctx, page, "raw"); !errors.Is(err, ErrNativeMemberRulesFormatting) {
		t.Fatal("missing prepared result became an identity conversion", err)
	}
	if !frame.converted.Load() {
		t.Fatal("actual attempted conversion prefix was not retained")
	}
	if _, err := p.ConvertAdminLayoutBody(ctx, page, "raw"); !errors.Is(err, ErrNativeAdminWAPClass) {
		t.Fatal("whole body conversion was retried")
	}
}

func TestNativeAdminLayoutPreparedConversionIsRequestLocalPureAndCloned(t *testing.T) {
	p := &NativeAdminLayoutClassProvider{}
	page := frontend.PageContext{SiteID: "1000", ClassID: "7", SID: "actual-first-request"}
	prepared := &frontend.HomepageContent{Template: "{{.Values.result}}", Values: map[string]string{"result": "already original ToWML output"}, Lists: map[string][]frontend.HomepageItem{}}
	frame := &nativeAdminLayoutFrame{provider: p, page: nativeMemberResolvedPage{context: frontend.ClonePageContext(page)}, raw: "actual complete native body", content: prepared}
	ctx := context.WithValue(context.Background(), nativeAdminLayoutFrameKey{}, frame)
	other := frontend.ClonePageContext(page)
	other.SID = "another-request"
	if _, err := p.ConvertAdminLayoutBody(ctx, other, frame.raw); !errors.Is(err, ErrNativeAdminWAPClass) || frame.converted.Load() {
		t.Fatal("prepared frame crossed request context", err)
	}
	if _, err := p.ConvertAdminLayoutBody(ctx, page, "changed whole body"); !errors.Is(err, ErrNativeAdminWAPClass) || frame.converted.Load() {
		t.Fatal("prepared whole body changed before final renderer", err)
	}
	result, err := p.ConvertAdminLayoutBody(ctx, page, frame.raw)
	if err != nil || !reflect.DeepEqual(result, prepared) || result == prepared {
		t.Fatal("pure converter did not return a fresh clone of exact prepared result", result, err)
	}
	result.Values["result"] = "caller mutation"
	if prepared.Values["result"] == "caller mutation" {
		t.Fatal("caller mutated request-local prepared conversion")
	}
	if _, err := p.ConvertAdminLayoutBody(ctx, page, frame.raw); !errors.Is(err, ErrNativeAdminWAPClass) {
		t.Fatal("prepared result was reused for a second render", err)
	}
}

func TestNativeAdminLayoutNormalViewClonesActualSelectedCustomLayout(t *testing.T) {
	page := nativeAdminWAPGateTestPage()
	page.user.UserID = 1000
	page.context.Stylesheets = []string{"/actual.css"}
	view := nativeAdminLayoutNormalView(page, frontend.AdminLayoutClassLayout, page.layout)
	if view.CustomLayout == page.layout || !reflect.DeepEqual(view.CustomLayout, page.layout) || view.SiteID != page.context.SiteID || view.SID != page.context.SID || view.UserID != "1000" {
		t.Fatal("normal page did not clone real selected layout/context", view)
	}
	view.CustomLayout.Template = "frontend mutation"
	view.Stylesheets[0] = "/changed.css"
	if page.layout.Template == "frontend mutation" || page.context.Stylesheets[0] != "/actual.css" {
		t.Fatal("normal frontend projection mutated the resolver's captured page")
	}
	defaultView := nativeAdminLayoutNormalView(page, frontend.AdminLayoutClassLayout, nil)
	if defaultView.CustomLayout != nil {
		t.Fatal("actual default shell acquired a fabricated custom layout")
	}
}
