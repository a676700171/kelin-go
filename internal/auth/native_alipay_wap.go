package auth

import (
	"context"
	"crypto/md5"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/legacy"
)

var ErrNativeAlipayWAP = errors.New("native alipay WEB dependency, order or provider unavailable")
var ErrNativeAlipayWAPClosed = errors.New("native alipay WEB interface closed")
var ErrNativeAlipayWAPInvalidTrade = errors.New("native alipay WEB trade verification failed")

type NativeAlipayWAPConfig struct {
	SiteID                          int64
	IsClose, Remark, Partner, Email string
}

type NativeAlipayWAPOrder struct {
	ID, SiteID, UserID, BankType                                   int64
	OrderID, Amount, LeftMoney, Nickname, IP, FRPID, Code, TradeNo string
}

type NativeAlipayWAPStore interface {
	AlipayWAPConfig(context.Context, int64) (*NativeAlipayWAPConfig, error)
	CreateAlipayWAPOrder(context.Context, *NativeMemberRelationOwner, NativeAlipayWAPOrder) (NativeAlipayWAPOrder, error)
	AlipayWAPOrder(context.Context, string) (*NativeAlipayWAPOrder, error)
	SettleAlipayWAPTrade(context.Context, *NativeAlipayWAPVerifiedTrade) (bool, error)
}

// Keys come from the application's explicit merchant dependency. No ZIP key or
// process-global mutable Alipay Config is carried into the native implementation.
type NativeAlipayWAPCredentials struct {
	Partner, SellerEmail, Key string
}

type NativeAlipayWAPProvider struct {
	Credentials                 func(context.Context, int64) (NativeAlipayWAPCredentials, error)
	Client                      *http.Client
	GatewayURL, NotifyVerifyURL string
}

type NativeAlipayWAPSubmission struct {
	Endpoint, Method string
	Fields           map[string]string
	Order            NativeAlipayWAPOrder
}

type NativeAlipayWAPVerifiedTrade struct {
	order   NativeAlipayWAPOrder
	tradeNo string
}

func (v *NativeAlipayWAPVerifiedTrade) Order() (NativeAlipayWAPOrder, string, error) {
	if v == nil || v.order.SiteID <= 0 || v.order.UserID <= 0 || v.order.ID <= 0 || v.tradeNo == "" {
		return NativeAlipayWAPOrder{}, "", ErrNativeAlipayWAPInvalidTrade
	}
	return v.order, v.tradeNo, nil
}

var alipayWAPDecimal = regexp.MustCompile(`^[+]?[0-9]+(?:\.[0-9]*)?$`)

// The WEB default checks only the integer prefix and falls back to 100. Do not
// reuse the entry's unrelated dead WAP branch's f2 rounding or add a fee rule.
func NativeAlipayWAPAmount(raw legacy.Text) (string, error) {
	parts := strings.SplitN(raw.String(), ".", 2)
	ok, err := NativeAlbumIsNumeric(legacy.TextFromString(parts[0]))
	if err != nil {
		return "", err
	}
	if !ok {
		return "100", nil
	}
	value := raw.Trim().String()
	if !alipayWAPDecimal.MatchString(value) {
		return "", ErrNativeAlipayWAP
	}
	if _, err := legacy.ParseDecimal(value); err != nil {
		return "", err
	}
	return value, nil
}

func NativeAlipayWAPSameAmount(a, b string) bool {
	x, ok := new(big.Rat).SetString(a)
	y, ok2 := new(big.Rat).SetString(b)
	return ok && ok2 && x.Cmp(y) == 0
}

func nativeAlipayWAPEndpoint(value string) (*url.URL, error) {
	u, err := url.Parse(value)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.RawQuery != "" || u.ForceQuery || strings.ContainsAny(value, "\\\r\n\t\x00") || strings.HasSuffix(strings.ToLower(u.Path), ".aspx") {
		return nil, ErrNativeAlipayWAP
	}
	return u, nil
}

func nativeAlipayWAPFields(input map[string]string) map[string]string {
	out := make(map[string]string, len(input))
	for k, v := range input {
		lower := strings.ToLower(k)
		if lower != "sign" && lower != "sign_type" && v != "" {
			out[k] = v
		}
	}
	return out
}

func nativeAlipayWAPSign(input map[string]string, key string) string {
	fields := nativeAlipayWAPFields(input)
	keys := make([]string, 0, len(fields))
	for k := range fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+"="+fields[k])
	}
	// MD5 is the original provider protocol, not an application password hash.
	h := md5.Sum([]byte(strings.Join(parts, "&") + key))
	return hex.EncodeToString(h[:])
}

func (p NativeAlipayWAPProvider) credentials(ctx context.Context, site int64) (NativeAlipayWAPCredentials, error) {
	if ctx == nil || site <= 0 || p.Credentials == nil {
		return NativeAlipayWAPCredentials{}, ErrNativeAlipayWAP
	}
	c, err := p.Credentials(ctx, site)
	if err != nil {
		return NativeAlipayWAPCredentials{}, err
	}
	c.Partner, c.SellerEmail = strings.TrimSpace(c.Partner), strings.TrimSpace(c.SellerEmail)
	if c.Partner == "" || c.Key == "" || c.SellerEmail == "" {
		return NativeAlipayWAPCredentials{}, ErrNativeAlipayWAP
	}
	return c, nil
}

func (p NativeAlipayWAPProvider) Prepare(ctx context.Context, config NativeAlipayWAPConfig) (NativeAlipayWAPCredentials, error) {
	if _, err := nativeAlipayWAPEndpoint(p.GatewayURL); err != nil {
		return NativeAlipayWAPCredentials{}, err
	}
	c, err := p.credentials(ctx, config.SiteID)
	if err != nil {
		return c, err
	}
	if c.Partner != config.Partner || c.SellerEmail != strings.TrimSpace(config.Email) {
		return NativeAlipayWAPCredentials{}, ErrNativeAlipayWAP
	}
	return c, nil
}

type NativeAlipayWAPCreateInput struct {
	Owner                       *NativeMemberRelationOwner
	Config                      NativeAlipayWAPConfig
	Amount                      legacy.Text
	RMB                         legacy.Decimal
	Nickname, IP, PublicBaseURL string
	Now                         time.Time
}

func CreateNativeAlipayWAPSubmission(ctx context.Context, in NativeAlipayWAPCreateInput, store NativeAlipayWAPStore, provider NativeAlipayWAPProvider) (*NativeAlipayWAPSubmission, error) {
	site, user, err := in.Owner.IDs()
	if err != nil || ctx == nil || store == nil || site != in.Config.SiteID || in.Now.IsZero() {
		return nil, ErrNativeAlipayWAP
	}
	if in.Config.IsClose == "0" {
		return nil, ErrNativeAlipayWAPClosed
	}
	base, err := url.Parse(in.PublicBaseURL)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Hostname() == "" || base.User != nil || base.Opaque != "" || base.RawQuery != "" || base.Fragment != "" || base.Path != "/" || strings.ContainsAny(in.PublicBaseURL, "\\\r\n\t\x00") {
		return nil, ErrNativeAlipayWAP
	}
	c, err := provider.Prepare(ctx, in.Config)
	if err != nil {
		return nil, err
	}
	amount, err := NativeAlipayWAPAmount(in.Amount)
	if err != nil {
		return nil, err
	}
	now := in.Now.In(legacy.Shanghai())
	uid := strconv.FormatInt(user, 10)
	orderID := now.Format("20060102030405") + "-" + uid
	order, err := store.CreateAlipayWAPOrder(ctx, in.Owner, NativeAlipayWAPOrder{SiteID: site, UserID: user, BankType: 1, OrderID: orderID, Amount: amount, LeftMoney: in.RMB.String(), Nickname: in.Nickname, IP: in.IP, FRPID: "ShopAlipay_web", Code: "0"})
	if err != nil {
		return nil, err
	}
	if order.ID <= 0 || order.SiteID != site || order.UserID != user || order.BankType != 1 || order.OrderID != orderID || order.FRPID != "ShopAlipay_web" || !NativeAlipayWAPSameAmount(order.Amount, amount) || order.Code != "0" {
		return nil, ErrNativeAlipayWAP
	}
	subject := "\u5145\u503cRMB\u4f1a\u5458ID:" + uid + "\uff0c\u8ba2\u5355ID:" + orderID
	fields := nativeAlipayWAPFields(map[string]string{
		"partner": c.Partner, "seller_email": c.SellerEmail, "_input_charset": "utf-8", "service": "create_direct_pay_by_user", "payment_type": "1",
		"notify_url": in.PublicBaseURL + "chinabank_wap/alipay_wap_web_notify_url.html", "return_url": in.PublicBaseURL + "chinabank_wap/alipay_wap_web_return_url.html",
		"out_trade_no": orderID, "subject": subject, "total_fee": amount, "body": subject,
		"show_url":          in.PublicBaseURL + "myfile.html?siteid=" + strconv.FormatInt(site, 10),
		"anti_phishing_key": fmt.Sprintf("%04d/%d/%d %d:%02d:%02d", now.Year(), now.Month(), now.Day(), now.Hour(), now.Minute(), now.Second()), "exter_invoke_ip": in.IP,
	})
	fields["sign"], fields["sign_type"] = nativeAlipayWAPSign(fields, c.Key), "MD5"
	return &NativeAlipayWAPSubmission{Endpoint: provider.GatewayURL + "?_input_charset=utf-8", Method: "get", Fields: fields, Order: order}, nil
}

func (p NativeAlipayWAPProvider) VerifyTrade(ctx context.Context, order NativeAlipayWAPOrder, input url.Values) (*NativeAlipayWAPVerifiedTrade, error) {
	if ctx == nil || p.Client == nil || order.ID <= 0 || order.SiteID <= 0 || order.UserID <= 0 || order.BankType != 1 || order.FRPID != "ShopAlipay_web" || order.OrderID == "" {
		return nil, ErrNativeAlipayWAPInvalidTrade
	}
	fields := make(map[string]string, len(input))
	for k, values := range input {
		if k == "" || len(values) != 1 {
			return nil, ErrNativeAlipayWAPInvalidTrade
		}
		fields[k] = values[0]
	}
	if !slices.Contains([]string{"TRADE_SUCCESS", "TRADE_FINISHED"}, fields["trade_status"]) || fields["out_trade_no"] != order.OrderID || fields["trade_no"] == "" || len(fields["trade_no"]) > 50 || fields["sign_type"] != "MD5" || fields["notify_id"] == "" || !NativeAlipayWAPSameAmount(fields["total_fee"], order.Amount) {
		return nil, ErrNativeAlipayWAPInvalidTrade
	}
	c, err := p.credentials(ctx, order.SiteID)
	if err != nil {
		return nil, err
	}
	if fields["seller_email"] != c.SellerEmail || fields["partner"] != "" && fields["partner"] != c.Partner {
		return nil, ErrNativeAlipayWAPInvalidTrade
	}
	want := nativeAlipayWAPSign(fields, c.Key)
	if subtle.ConstantTimeCompare([]byte(want), []byte(fields["sign"])) != 1 {
		return nil, ErrNativeAlipayWAPInvalidTrade
	}
	u, err := nativeAlipayWAPEndpoint(p.NotifyVerifyURL)
	if err != nil {
		return nil, err
	}
	u.RawQuery = url.Values{"service": {"notify_verify"}, "partner": {c.Partner}, "notify_id": {fields["notify_id"]}}.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	// Verification cannot follow a provider redirect to a different host/service.
	client := *p.Client
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	if client.Timeout <= 0 || client.Timeout > 120*time.Second {
		client.Timeout = 120 * time.Second
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK || len(body) > 4096 || string(body) != "true" {
		return nil, ErrNativeAlipayWAPInvalidTrade
	}
	return &NativeAlipayWAPVerifiedTrade{order: order, tradeNo: fields["trade_no"]}, nil
}
