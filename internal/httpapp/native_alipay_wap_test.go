package httpapp

import (
	"bytes"
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/auth"
)

type alipayWAPHTTPTestStore struct{ lookups, settlements int }

func (s *alipayWAPHTTPTestStore) AlipayWAPConfig(context.Context, int64) (*auth.NativeAlipayWAPConfig, error) {
	return nil, nil
}
func (s *alipayWAPHTTPTestStore) CreateAlipayWAPOrder(context.Context, *auth.NativeMemberRelationOwner, auth.NativeAlipayWAPOrder) (auth.NativeAlipayWAPOrder, error) {
	return auth.NativeAlipayWAPOrder{}, auth.ErrNativeAlipayWAP
}
func (s *alipayWAPHTTPTestStore) AlipayWAPOrder(context.Context, string) (*auth.NativeAlipayWAPOrder, error) {
	s.lookups++
	return nil, nil
}
func (s *alipayWAPHTTPTestStore) SettleAlipayWAPTrade(context.Context, *auth.NativeAlipayWAPVerifiedTrade) (bool, error) {
	s.settlements++
	return false, nil
}

func TestNativeAlipayWAPReturnUnverifiedQueryCannotDisplaySuccess(t *testing.T) {
	for _, query := range []string{"", "?INFO=OK", "?trade_status=TRADE_SUCCESS", "?out_trade_no=unknown&trade_status=TRADE_SUCCESS", "?out_trade_no=a&out_trade_no=b"} {
		store := &alipayWAPHTTPTestStore{}
		s := NativeAlipayWAPService{Store: store}
		r := httptest.NewRequest("GET", NativeAlipayWAPReturnResultPath+query, nil)
		got, err := s.ResolveNativeAlipayWAPReturn(context.Background(), r)
		if err != nil || got.INFO != "ERR" || got.PaymentState != "NOT_ATTEMPTED" || store.lookups != 0 || store.settlements != 0 {
			t.Fatalf("unverified query became payment success: %s %+v %v", query, got, err)
		}
	}
}

func TestNativeAlipayWAPReturnEnabledPendingDoesNotSettle(t *testing.T) {
	store := &alipayWAPHTTPTestStore{}
	s := NativeAlipayWAPService{Store: store, VerifiedSettlementEnabled: true}
	r := httptest.NewRequest("GET", NativeAlipayWAPReturnResultPath+"?out_trade_no=fixture&trade_status=WAIT_BUYER_PAY", nil)
	got, err := s.ResolveNativeAlipayWAPReturn(context.Background(), r)
	if err != nil || got.INFO != "ERR" || got.PaymentState != "PENDING_OR_UNRECOGNIZED" || store.lookups != 0 || store.settlements != 0 {
		t.Fatal("pending display became credit", got, err)
	}
}

func TestNativeAlipayWAPReturnEnabledMissingOrderCannotDisplaySuccess(t *testing.T) {
	store := &alipayWAPHTTPTestStore{}
	s := NativeAlipayWAPService{Store: store, VerifiedSettlementEnabled: true}
	r := httptest.NewRequest("GET", NativeAlipayWAPReturnResultPath+"?out_trade_no=unknown&trade_status=TRADE_SUCCESS", nil)
	got, err := s.ResolveNativeAlipayWAPReturn(context.Background(), r)
	if err != nil || got.INFO != "ERR" || got.PaymentState != "ORDER_NOT_FOUND" || store.lookups != 1 || store.settlements != 0 {
		t.Fatal("missing order display became credit", got, err)
	}
}

func TestNativeAlipayWAPProcessingOriginalFormEscapes(t *testing.T) {
	var out bytes.Buffer
	order := auth.NativeAlipayWAPOrder{ID: 1, OrderID: "order-fixture"}
	in := &auth.NativeAlipayWAPSubmission{Endpoint: "https://provider.example/gateway.do?_input_charset=utf-8", Method: "get", Order: order, Fields: map[string]string{"out_trade_no": order.OrderID, "sign_type": "MD5", "sign": "fixture-sign", "subject": "'<script>bad()</script>"}}
	if err := RenderNativeAlipayWAPProcessing(&out, in); err != nil {
		t.Fatal(err)
	}
	body := out.String()
	for _, want := range []string{"XHTML 1.0 Transitional", "id='alipaysubmit'", "method='get'", "document.forms['alipaysubmit'].submit();", "style='display:none;'", "&#39;&lt;script&gt;bad()&lt;/script&gt;"} {
		if !strings.Contains(body, want) {
			t.Errorf("original/safe form missing %q", want)
		}
	}
	if strings.Contains(body, "<script>bad()") || strings.Contains(body, ".aspx") {
		t.Fatal("unsafe/legacy form output")
	}
	if strings.Contains(body, "&#25903;&#20184;&#25104;&#21151;") {
		t.Fatal("form claims settlement")
	}
}

func TestNativeAlipayWAPReturnOriginalMarkup(t *testing.T) {
	for _, info := range []string{"OK", "ERR", ""} {
		var out bytes.Buffer
		if err := RenderNativeAlipayWAPReturn(&out, info); err != nil {
			t.Fatal(err)
		}
		body := out.String()
		if strings.Contains(body, ".aspx") || !strings.Contains(body, "href=\"/myfile.html\"") {
			t.Fatal("return target changed")
		}
		if strings.Contains(body, "2;url=/myfile.html") != (info == "OK") {
			t.Fatal("failure auto-refreshes as success")
		}
		if !strings.Contains(body, "/Template/default/default.css?v=20140618") {
			t.Fatal("original return stylesheet changed")
		}
	}
}
