package httpapp

import (
	"context"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeRegistrationRecentReader interface {
	ReadNativeRegistrationRecentUsers(context.Context, int64) ([]repository.NativeRegistrationRecentUser, error)
}
type NativeRegistrationSMSGateway interface {
	// Bind native resources backed by the actual gateway. A hard-coded status
	// image or inactive legacy ASP endpoint is not confirmation of SMS service.
	NativeRegistrationSMSLinks(context.Context, string, bool, frontend.PageContext) (*frontend.BookViewImage, frontend.BookListLink, error)
}
type NativeRegistrationConfiguredSMS struct {
	Numbers [3]string
	Recent  NativeRegistrationRecentReader
	Gateway NativeRegistrationSMSGateway
	Nonce   func() (int, error)
}

func (s NativeRegistrationConfiguredSMS) ReadNativeRegistrationSMS(ctx context.Context, p auth.NativeRegistrationPolicy, page frontend.PageContext, referral legacy.Text, source string) (*frontend.RegistrationSMSDisplay, error) {
	if nativeMemberLoginMissing(s.Recent) || nativeMemberLoginMissing(s.Gateway) {
		return nil, auth.ErrNativeRegistrationPending
	}
	var nonce int
	var err error
	if source != "" {
		nonce, err = strconv.Atoi(source)
	} else {
		if s.Nonce == nil {
			return nil, auth.ErrNativeRegistrationPending
		}
		nonce, err = s.Nonce()
	}
	if err != nil || nonce < 5000 || nonce >= 99999 {
		return nil, auth.ErrNativeRegistrationPending
	}
	numbers := s.Numbers
	if nonce%2 == 0 {
		numbers[0], numbers[2] = numbers[2], numbers[0]
	}
	order, orderID := p.Order, strconv.FormatInt(p.OrderID, 10)
	if p.SMSOverride != "" {
		parts := strings.Split(p.SMSOverride, "|")
		switch len(parts) {
		case 1:
			numbers = [3]string{parts[0], parts[0], parts[0]}
		case 2:
			numbers = [3]string{parts[0], parts[1], parts[0]}
		case 3:
			numbers = [3]string{parts[0], parts[1], parts[2]}
		}
		order, orderID = page.SiteID, p.SMSOverrideID
	}
	if len(referral) != 0 {
		order += "#" + referral.String() + "#"
	}
	for _, number := range numbers {
		if number == "" {
			return nil, auth.ErrNativeRegistrationPending
		}
	}
	status, errorsLink, err := s.Gateway.NativeRegistrationSMSLinks(ctx, orderID, p.SMSOverride != "", page)
	if err != nil {
		return nil, err
	}
	if p.SMSOverride != "" {
		status = nil
	}
	siteID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.SiteID))
	if err != nil {
		return nil, err
	}
	recent, err := s.Recent.ReadNativeRegistrationRecentUsers(ctx, siteID)
	if err != nil {
		return nil, err
	}
	out := &frontend.RegistrationSMSDisplay{Message: "\u901a\u8fc7\u77ed\u4fe1\u6ce8\u518c\u3001\u53d6\u56de\u5bc6\u7801\uff1a\u7f16\u8f91\u4ee5\u4e0b\u77ed\u4fe1\u5185\u5bb9\u53d1\u9001\u5230\u4efb\u4e00\u901a\u9053", StatusImage: status, Errors: errorsLink, Refresh: frontend.BookListLink{Key: "refresh", Label: "\u5237\u65b0", URL: frontend.RegistrationPath + "?siteid=" + page.SiteID}, Notes: []string{"\u7528\u6237\u540d\u4e3a\u60a8\u7684\u624b\u673a\u53f7\u7801\uff0c\u975e\u672c\u7ad9\u7684\u662f\u672c\u7ad9\u53f7\u52a011\u4f4d\u3002", "\u5bc6\u7801\u4e3a\u624b\u673a\u53f7\u7801\u540e\u516d\u4f4d\u3002", "\u5982\u65e0\u6cd5\u6ce8\u518c\u6210\u529f\u8bf7\u7b49\u5f85\u6216\u9009\u62e9\u4e0d\u540c\u901a\u9053\u3002\u7cfb\u7edf\u4e0d\u4f1a\u56de\u590d\u4fe1\u606f\uff0c\u6ce8\u518c\u4e0d\u6536\u53d6\u8d39\u7528\u3002"}}
	for i, number := range numbers {
		out.Channels = append(out.Channels, frontend.RegistrationSMSChannel{Label: "\u901a\u9053" + strconv.Itoa(i+1), Number: number, Message: order})
	}
	for _, user := range recent {
		name := user.Name
		masked := name.String() + "****"
		if len(name) > 7 {
			masked = name[:6].String() + "*****"
		}
		out.MaskedRecentNames = append(out.MaskedRecentNames, masked+" "+user.RegisteredAt.Format("01-02 15:04"))
	}
	return out, nil
}

var _ NativeRegistrationSMSProvider = NativeRegistrationConfiguredSMS{}
