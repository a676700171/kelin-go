package auth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type alipayWAPTestStore struct {
	creates int
	order   NativeAlipayWAPOrder
	err     error
}

func (s *alipayWAPTestStore) AlipayWAPConfig(context.Context, int64) (*NativeAlipayWAPConfig, error) {
	return nil, s.err
}
func (s *alipayWAPTestStore) AlipayWAPOrder(context.Context, string) (*NativeAlipayWAPOrder, error) {
	return &s.order, s.err
}
func (s *alipayWAPTestStore) SettleAlipayWAPTrade(context.Context, *NativeAlipayWAPVerifiedTrade) (bool, error) {
	return false, s.err
}
func (s *alipayWAPTestStore) CreateAlipayWAPOrder(_ context.Context, _ *NativeMemberRelationOwner, in NativeAlipayWAPOrder) (NativeAlipayWAPOrder, error) {
	s.creates++
	if s.err != nil {
		return NativeAlipayWAPOrder{}, s.err
	}
	if s.order.ID == 0 {
		in.ID = 1
		s.order = in
	}
	return s.order, nil
}

func alipayWAPTestOwner() *NativeMemberRelationOwner {
	return &NativeMemberRelationOwner{site: 1000, user: 23, member: &NativeMemberIdentity{record: NativeMemberIdentityRecord{SiteID: 1000, UserID: 23}}}
}
func alipayWAPTestProvider() NativeAlipayWAPProvider {
	return NativeAlipayWAPProvider{GatewayURL: "https://provider.example/gateway.do", NotifyVerifyURL: "https://provider.example/gateway.do", Credentials: func(context.Context, int64) (NativeAlipayWAPCredentials, error) {
		return NativeAlipayWAPCredentials{Partner: "merchant-fixture", SellerEmail: "fixture@example.test", Key: "fixture-only-key"}, nil
	}}
}
func alipayWAPTestInput() NativeAlipayWAPCreateInput {
	rmb, _ := legacy.ParseDecimal("3.1415")
	return NativeAlipayWAPCreateInput{Owner: alipayWAPTestOwner(), Config: NativeAlipayWAPConfig{SiteID: 1000, IsClose: "1", Partner: "merchant-fixture", Email: " fixture@example.test "}, Amount: legacy.TextFromString("01.2300"), RMB: rmb, Nickname: "fixture", IP: "127.0.0.1", PublicBaseURL: "http://localhost:8080/", Now: time.Date(2026, 11, 19, 13, 4, 5, 0, legacy.Shanghai())}
}

func TestNativeAlipayWAPOriginalAmount(t *testing.T) {
	for _, tc := range []struct {
		raw, want string
		bad       bool
	}{{"", "100", false}, {"abc", "100", false}, {"-1.50", "100", false}, {".50", "100", false}, {"1e2", "100", false}, {"9223372036854775808", "100", false}, {" 01.2300 ", "01.2300", false}, {"+1.2", "+1.2", false}, {"1.", "1.", false}, {"0", "0", false}, {"1.2.3", "", true}, {"1.;DROP TABLE user", "", true}} {
		got, err := NativeAlipayWAPAmount(legacy.TextFromString(tc.raw))
		if tc.bad {
			if err == nil {
				t.Errorf("%q accepted", tc.raw)
			}
		} else if err != nil || got != tc.want {
			t.Errorf("%q got %q %v", tc.raw, got, err)
		}
	}
}

func TestNativeAlipayWAPOriginalMD5(t *testing.T) {
	input := map[string]string{"b": "2", "a": "1", "empty": "", "sign": "ignore", "sign_type": "RSA", "SIGN": "ignore-too"}
	if got := nativeAlipayWAPSign(input, "test"); got != "b4096ce6881f072d06b3f73860663599" {
		t.Fatalf("sort/filter/MD5 changed: %s", got)
	}
	if input["sign"] != "ignore" || input["sign_type"] != "RSA" {
		t.Fatal("caller fields mutated")
	}
}

func TestNativeAlipayWAPSubmissionOriginalWEB(t *testing.T) {
	store := &alipayWAPTestStore{}
	submit, err := CreateNativeAlipayWAPSubmission(context.Background(), alipayWAPTestInput(), store, alipayWAPTestProvider())
	if err != nil {
		t.Fatal(err)
	}
	if store.creates != 1 || submit.Order.OrderID != "20261119010405-23" || submit.Order.LeftMoney != "3.1415" || submit.Order.FRPID != "ShopAlipay_web" || submit.Order.BankType != 1 {
		t.Fatalf("original order changed: %+v", submit.Order)
	}
	f := submit.Fields
	if submit.Method != "get" || f["total_fee"] != "01.2300" || f["anti_phishing_key"] != "2026/11/19 13:04:05" || f["service"] != "create_direct_pay_by_user" || f["payment_type"] != "1" || f["sign_type"] != "MD5" {
		t.Fatalf("original WEB provider fields changed: %+v", f)
	}
	if f["subject"] != "\u5145\u503cRMB\u4f1a\u5458ID:23\uff0c\u8ba2\u5355ID:20261119010405-23" || f["body"] != f["subject"] {
		t.Fatal("original order description changed")
	}
	for _, key := range []string{"notify_url", "return_url", "show_url"} {
		if strings.Contains(f[key], ".aspx") || !strings.HasPrefix(f[key], "http://localhost:8080/") {
			t.Fatalf("non-native callback %s", f[key])
		}
	}
	second, err := CreateNativeAlipayWAPSubmission(context.Background(), alipayWAPTestInput(), store, alipayWAPTestProvider())
	if err != nil || second.Order.ID != submit.Order.ID {
		t.Fatal("same-second order not reused", err)
	}
}

func TestNativeAlipayWAPNoFakeOrBypass(t *testing.T) {
	for _, kind := range []string{"closed", "missing-owner", "missing-key", "wrong-merchant", "bad-base", "wrong-existing-amount", "write-error"} {
		t.Run(kind, func(t *testing.T) {
			in, p, store := alipayWAPTestInput(), alipayWAPTestProvider(), &alipayWAPTestStore{}
			switch kind {
			case "closed":
				in.Config.IsClose = "0"
			case "missing-owner":
				in.Owner = nil
			case "missing-key":
				p.Credentials = nil
			case "wrong-merchant":
				in.Config.Partner = "other"
			case "bad-base":
				in.PublicBaseURL = "http://localhost:8080/?toURL=evil"
			case "wrong-existing-amount":
				store.order = NativeAlipayWAPOrder{ID: 1, SiteID: 1000, UserID: 23, BankType: 1, OrderID: "20261119010405-23", Amount: "99", FRPID: "ShopAlipay_web", Code: "0"}
			case "write-error":
				store.err = errors.New("write failed")
			}
			if got, err := CreateNativeAlipayWAPSubmission(context.Background(), in, store, p); err == nil || got != nil {
				t.Fatal("failure became signed submission")
			}
			if kind != "wrong-existing-amount" && kind != "write-error" && store.creates != 0 {
				t.Fatal("unadmitted/unconfigured request created order")
			}
		})
	}
}

type alipayWAPRoundTripper func(*http.Request) (*http.Response, error)

func (f alipayWAPRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func alipayWAPTradeFields(order NativeAlipayWAPOrder) url.Values {
	q := url.Values{"out_trade_no": {order.OrderID}, "trade_no": {"trade-fixture"}, "trade_status": {"TRADE_SUCCESS"}, "total_fee": {"1.23"}, "seller_email": {"fixture@example.test"}, "partner": {"merchant-fixture"}, "notify_id": {"notify-fixture"}, "sign_type": {"MD5"}}
	m := map[string]string{}
	for k, v := range q {
		m[k] = v[0]
	}
	q.Set("sign", nativeAlipayWAPSign(m, "fixture-only-key"))
	return q
}

func TestNativeAlipayWAPVerifiedTradeRequiresBothChecks(t *testing.T) {
	order := NativeAlipayWAPOrder{ID: 1, SiteID: 1000, UserID: 23, BankType: 1, OrderID: "20261119010405-23", Amount: "1.2300", FRPID: "ShopAlipay_web", Code: "0"}
	for _, kind := range []string{"valid", "signature", "amount", "status", "duplicate", "remote-false", "remote-redirect", "remote-error"} {
		t.Run(kind, func(t *testing.T) {
			p := alipayWAPTestProvider()
			q := alipayWAPTradeFields(order)
			calls := 0
			p.Client = &http.Client{Transport: alipayWAPRoundTripper(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "provider.example" || r.URL.Query().Get("service") != "notify_verify" || r.URL.Query().Get("partner") != "merchant-fixture" || r.URL.Query().Get("notify_id") != "notify-fixture" {
					t.Fatal("verification endpoint/actor changed")
				}
				if kind == "remote-error" {
					return nil, errors.New("offline")
				}
				body, status := "true", 200
				if kind == "remote-false" {
					body = "false"
				}
				if kind == "remote-redirect" {
					status = 302
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header), Request: r}, nil
			})}
			switch kind {
			case "signature":
				q.Set("sign", "forged")
			case "amount":
				q.Set("total_fee", "999")
			case "status":
				q.Set("trade_status", "WAIT_BUYER_PAY")
			case "duplicate":
				q.Add("trade_no", "other")
			}
			v, err := p.VerifyTrade(context.Background(), order, q)
			if kind == "valid" {
				if err != nil || v == nil {
					t.Fatal("valid signature+notify rejected", err)
				}
				got, trade, e := v.Order()
				if e != nil || got.ID != 1 || trade != "trade-fixture" {
					t.Fatal("verified order changed")
				}
				if calls != 1 {
					t.Fatal("remote verification skipped")
				}
			} else if err == nil || v != nil {
				t.Fatal("unverified callback minted settlement")
			}
			if (kind == "signature" || kind == "amount" || kind == "status" || kind == "duplicate") && calls != 0 {
				t.Fatal("invalid callback reached remote provider")
			}
		})
	}
}

func TestNativeAlipayWAPTrustedEndpoints(t *testing.T) {
	for _, value := range []string{"http://provider.example/gateway.do", "https://x@y/gateway.do", "https://provider.example/gateway.do?toURL=evil", "https://provider.example/callback.aspx", "https://provider.example/gateway.do#x", "https://provider.example\\evil"} {
		if _, err := nativeAlipayWAPEndpoint(value); err == nil {
			t.Errorf("untrusted endpoint accepted: %q", value)
		}
	}
	if _, _, err := (*NativeAlipayWAPVerifiedTrade)(nil).Order(); err == nil {
		t.Fatal("nil verified trade accepted")
	}
}
