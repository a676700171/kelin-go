package frontend

import (
	"net/url"
	"testing"
)

func TestNativeAlipayWAPOriginalParentBackurlIsScoped(t *testing.T) {
	for _, back := range []string{NativeAlipayWAPParentPath + "?siteid=1000", NativeAlipayWAPEntryPath + "?siteid=1000"} {
		if !nativeAlipayWAPAdmissionRedirect(LoginPath + "?" + url.Values{"siteid": {"1000"}, "backurl": {back}}.Encode()) {
			t.Fatal("fixed original same-site admission backurl rejected")
		}
	}
	for _, back := range []string{NativeAlipayWAPParentPath + "?siteid=2000", NativeAlipayWAPParentPath + "?siteid=1000&siteid=1000", NativeAlipayWAPParentPath + "?siteid=1000&return=https://external.example/", "https://external.example" + NativeAlipayWAPParentPath + "?siteid=1000"} {
		if nativeAlipayWAPAdmissionRedirect(LoginPath + "?" + url.Values{"siteid": {"1000"}, "backurl": {back}}.Encode()) {
			t.Fatal("unadmitted parent admission accepted", back)
		}
	}
}
