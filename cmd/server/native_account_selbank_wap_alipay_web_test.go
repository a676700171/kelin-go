package main

import (
	"context"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
)

func TestNativeSelBankWAPRealWEBRegistrarAdapterNeverAdmitsWAP(t *testing.T) {
	selector, engine := nativeSelBankWAPMainTestRegistrar(t)
	entry, err := frontend.NewNativeAlipayWAPEntryFrontend(httpapp.NativeAlipayWAPService{})
	if err != nil {
		t.Fatal(err)
	}
	// Test only the real registrar's active/engine/path boundary. No page or
	// provider request is executed, and this fixture is never wired in main.
	for _, path := range []string{frontend.NativeAlipayWAPEntryPath, frontend.NativeAlipayWAPEntryStylesheetPath, frontend.NativeAlipayWAPProcessingPath, httpapp.NativeAlipayWAPReturnResultPath, "/chinabank_wap/alipay_wap.html"} {
		engine.GET(path, func(*gin.Context) {})
	}
	web := &nativeAccountAlipayWAPRegistrar{entry: entry, engine: engine}
	selector.children = []nativeAccountSelBankWAPChildOwner{web}
	if err := selector.RegisterNativeRoutes(engine); err != nil {
		t.Fatal(err)
	}
	got, err := selector.NativeSelBankWAPChildMounted(context.Background(), frontend.NativeAlipayWAPEntryPath)
	if err != nil || !got || web.service.VerifiedSettlementEnabled {
		t.Fatal("real WEB owner requires settlement or did not admit its own path")
	}
	got, err = selector.NativeSelBankWAPChildMounted(context.Background(), "/chinabank_wap/alipay_wap.html")
	if err != nil || got || web.nativeSelBankWAPOwns(gin.New(), frontend.NativeAlipayWAPEntryPath) {
		t.Fatal("real WEB owner admitted WAP or a foreign engine")
	}
	web.engine = nil
	got, err = selector.NativeSelBankWAPChildMounted(context.Background(), frontend.NativeAlipayWAPEntryPath)
	if err != nil || got {
		t.Fatal("detached WEB owner remained available")
	}
}
