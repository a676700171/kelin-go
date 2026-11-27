package main

import (
	"context"
	"net/url"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
)

const homepageSigninActual299Href = "/Signin/Signin.aspx?action=index&siteid=1000&classid=885&sid="

func TestNativeHomepageSigninLiveMenuOriginal299ActivatesGuestAndMemberWithoutInventingSID(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	combined := nativeAccountCombinedHomepageTargets{Signin: &r}
	for _, page := range []frontend.PageContext{
		{SiteID: "1000", ClassID: "0", SID: "-3-original-guest-display", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest}},
		{SiteID: "1000", ClassID: "0", SID: "actual-current-member-sid", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}},
	} {
		target, err := combined.ResolveNativeHomepageModuleTarget(context.Background(), homepageSigninActual299Href, page)
		if err != nil {
			t.Fatal("actual siteuptip -> getwml299 href remained pending", err)
		}
		u, err := url.Parse(target)
		if err != nil || u.Path != frontend.SigninPath {
			t.Fatal(target, err)
		}
		q := u.Query()
		if len(q) != 4 || q.Get("action") != "index" || q.Has("Action") || q.Get("siteid") != "1000" || q.Get("classid") != "885" ||
			len(q["sid"]) != 1 || q["sid"][0] != "" {
			t.Fatal("original query spelling/context/empty SID changed", target)
		}
	}
	if calls != 0 {
		t.Fatal("menu resolution ran signin page business or restored a member", calls)
	}
}

func TestNativeHomepageSigninLiveMenuCaseInsensitiveKeysKeepValuesAndRejectAliases(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	raw := "Signin/index.aspx?ACTION=Page&mOd=New&MOD2=del&ID=00042&PAGE=0&GETTOTAL=-1&SITEID=1000&CLASSID=885&SID="
	target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), raw, page)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(target)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range map[string]string{"ACTION": "Page", "mOd": "New", "MOD2": "del", "ID": "00042", "PAGE": "0", "GETTOTAL": "-1", "SITEID": "1000", "CLASSID": "885", "SID": ""} {
		if len(u.Query()[key]) != 1 || u.Query()[key][0] != value {
			t.Fatal("source key/value case or numeric spelling was rewritten", key, target)
		}
	}
	for _, suffix := range []string{"action=index&Action=index", "siteid=1000&SITEID=1000", "classid=885&ClassID=885", "sid=&SID=", "mod=New&Mod=New", "Mod2=del&mod2=del", "getTotal=-1&GETTOTAL=-1", "page=0&page=0"} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?"+suffix, page); err == nil || target != "" {
			t.Fatal("ambiguous original case-alias query accepted", suffix)
		}
	}
	if calls != 0 {
		t.Fatal("dispatch values were executed during link resolution", calls)
	}
}

func TestNativeHomepageSigninLiveMenuExplicitDestinationClassIsNotCurrentRootClass(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	page := frontend.PageContext{SiteID: "1000", ClassID: "0"}
	for _, class := range []string{"885", "000885", "0"} {
		target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?siteid=1000&classid="+class, page)
		if err != nil {
			t.Fatal(class, err)
		}
		u, err := url.Parse(target)
		if err != nil || u.Query().Get("classid") != class {
			t.Fatal("source destination class was replaced with current root", class, target, err)
		}
	}
	for _, suffix := range []string{"siteid=999&classid=885", "SITEID=999&CLASSID=885", "classid=-885", "classid=other", "classid=9223372036854775808", "classid="} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?"+suffix, page); err == nil || target != "" {
			t.Fatal("foreign site or invalid destination became active", suffix)
		}
	}
	if calls != 0 {
		t.Fatal("navigation lookup substituted class authorization/business", calls)
	}
}

func TestNativeHomepageSigninLiveMenuNonemptySIDStillRequiresExactConfirmedCurrentMember(t *testing.T) {
	calls := 0
	r := homepageSigninMainTestRegistrar(t, &calls)
	if err := r.RegisterNativeRoutes(gin.New()); err != nil {
		t.Fatal(err)
	}
	member := frontend.PageContext{SiteID: "1000", ClassID: "0", SID: "current-sid", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountMember}}
	for _, suffix := range []string{"SID=current-sid", "backurl=" + url.QueryEscape("/myfile.html?SITEID=1000&SID=current-sid"), "BACKURL=" + url.QueryEscape("/myfile.html?SITEID=1000&SID=")} {
		if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?"+suffix, member); err != nil || target == "" {
			t.Fatal("original exact/empty SID context refused", suffix, err)
		}
	}
	for _, page := range []frontend.PageContext{member, {SiteID: "1000", ClassID: "0", SID: "current-sid"}, {SiteID: "1000", ClassID: "0", SID: "-3-original-guest-display", Navigation: &frontend.NativeAccountNavigation{State: frontend.NativeAccountGuest}}} {
		for _, suffix := range []string{"sid=foreign-sid", "SID=stale-sid", "sid=-3-original-guest-display", "backurl=" + url.QueryEscape("/myfile.html?siteid=1000&sid=foreign-sid"), "backurl=" + url.QueryEscape("/myfile.html?siteid=1000&sid=&SID=current-sid")} {
			if target, err := r.ResolveNativeHomepageModuleTarget(context.Background(), "signin/signin.aspx?"+suffix, page); err == nil || target != "" {
				t.Fatal("noncurrent/unconfirmed/guest/ambiguous SID accepted", suffix)
			}
		}
	}
	if calls != 0 {
		t.Fatal("menu recovered or executed a login session", calls)
	}
}
