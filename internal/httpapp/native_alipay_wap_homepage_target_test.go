package httpapp

import (
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeAlipayWAPHomepageRecognizesOnlyOriginalEntry(t *testing.T) {
	for _, raw := range []string{"/chinabank_WAP/alipay_WAP_web.aspx?siteid=1000", "chinabank_wap/alipay_wap_web.html?siteid=1000"} {
		if path, ok := NativeAlipayWAPHomepageModulePath(raw); !ok || path != frontend.NativeAlipayWAPEntryPath {
			t.Fatal("original recharge entry was not classified", path, ok)
		}
	}
	for _, raw := range []string{"https://external.example/chinabank_wap/alipay_wap_web.html", "//external.example/chinabank_wap/alipay_wap_web.html", "/chinabank_wap/alipay_wap_web_default.html", "/chinabank_wap/selbank_wap.html", "/chinabank_wap/alipay_wap_web.html#fragment", "/chinabank_wap/alipay_wap_web.html?"} {
		if _, ok := NativeAlipayWAPHomepageModulePath(raw); ok {
			t.Fatal("foreign, processing or unowned parent link classified", raw)
		}
	}
}
