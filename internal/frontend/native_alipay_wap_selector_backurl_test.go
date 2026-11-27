package frontend

import (
	"net/url"
	"testing"
)

func TestNativeAlipayWAPAdmissionAcceptsActualSelectorParentBackURL(t *testing.T) {
	for _, path := range []string{NativeAlipayWAPParentPath, NativeAlipayWAPEntryPath} {
		back := path + "?" + url.Values{"siteid": {"1000"}}.Encode()
		redirect := LoginPath + "?" + url.Values{"siteid": {"1000"}, "backurl": {back}}.Encode()
		if !nativeAlipayWAPAdmissionRedirect(redirect) {
			t.Fatal("actual native login backurl rejected")
		}
	}
}

func TestNativeAlipayWAPAdmissionRejectsNonSourceSelectorBackURL(t *testing.T) {
	for _, back := range []string{
		NativeAlipayWAPParentPath + "?siteid=9999",
		NativeAlipayWAPParentPath + "?siteid=1000&sid=secret",
		NativeAlipayWAPParentPath + "?siteid=1000&classid=0",
		NativeAlipayWAPParentPath + "?siteid=1000&siteid=1000",
		NativeAlipayWAPParentPath + "?siteid=1000#fragment",
		"/chinabank_wap/selbank_wap.aspx?siteid=1000",
		"/other.html?siteid=1000",
		"https://example.test/chinabank_wap/selbank_wap.html?siteid=1000",
	} {
		redirect := LoginPath + "?" + url.Values{"siteid": {"1000"}, "backurl": {back}}.Encode()
		if nativeAlipayWAPAdmissionRedirect(redirect) {
			t.Fatal("non-source backurl admitted")
		}
	}
	for _, redirect := range []string{LoginPath, LoginPath + "?siteid=0", LoginPath + "?siteid=001000", LoginPath + "?siteid=999999999999999999999999999", LoginPath + "?siteid=1000&siteid=1000"} {
		if nativeAlipayWAPAdmissionRedirect(redirect) {
			t.Fatal("redirect without a single positive site context admitted")
		}
	}
}
