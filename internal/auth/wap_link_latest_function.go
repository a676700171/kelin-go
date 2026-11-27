package auth

import (
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

// The latest Book_List calls a CheckFunction variant that only limits trial
// pagination when the function is present. It does not grant a feature or
// use a separate source for the verified deployment claims.
func CheckWAPLatestLinkSelfFunction(s *WAPLoadBodyState, fun legacy.Text, page int64, p WAPCheckFunctionSteps) error {
	if s == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	functions := legacy.Text{}
	if s.SelfAuthorization.Active {
		var err error
		functions, err = legacy.CLRLowerZhCN(legacy.TextFromString(strings.Join(s.SelfAuthorization.Claims.Features, "|")))
		if err != nil {
			return err
		}
	}
	pending := func(owner string) error { return fmt.Errorf("%w: %s", ErrWAPCheckFunctionPending, owner) }
	if p.IndexOf == nil {
		return pending("function IndexOf")
	}
	index, err := p.IndexOf(functions, fun)
	if err != nil {
		return err
	}
	if index < 0 || page <= 2 {
		return nil
	}
	if p.Registration == nil {
		return pending("KL_ISREG")
	}
	reg, err := p.Registration()
	if err != nil {
		return err
	}
	if !textEqual(reg, "0") {
		return nil
	}
	if p.ShowTip == nil {
		return pending("ShowTipInfo")
	}
	message := p.TrialMessage
	if message == nil {
		message = legacy.TextFromString("<!--listS-->\u62b1\u6b49\uff0c\u514d\u8d39\u7248\u9650\u5236\u4e86\u6b64\u529f\u80fd\uff0c\u89e3\u9664\u9650\u5236\u8bf7\u767b\u5f55\u67ef\u6797\u5b98\u65b9\u7f51\u7ad9\u8d2d\u4e70\u6b63\u7248\u67ef\u6797WAP\u5efa\u7ad9\u7cfb\u7edf:<a href=\"http://site.example.invalid\">site.example.invalid</a><!--listE-->")
	}
	return p.ShowTip(message, legacy.Text{})
}
