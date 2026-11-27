package main

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/httpapp"
	"kelin-go/internal/legacy"
)

func nativeAccountGroupText(value string) *frontend.MyFileDisplayContent {
	out := &frontend.MyFileDisplayContent{}
	if value != "" {
		out.Parts = []frontend.MyFileDisplayPart{{Text: value}}
	}
	return out
}

// Latest GetMyID preserves the image path's case and discards metadata at #.
func nativeAccountGroupMyID(value, lang string) (*frontend.MyFileDisplayContent, error) {
	if value == "" || value == "#" {
		label, err := auth.GetWAPLang(legacy.TextFromString("\u666e\u901a\u4f1a\u5458|\u666e\u901a\u6703\u54e1|Ordinary Members"), legacy.TextFromString(lang))
		if err != nil {
			return nil, err
		}
		value = label.String()
	}
	value = strings.SplitN(value+"#", "#", 2)[0]
	lower, err := legacy.CLRLowerZhCN(legacy.TextFromString(value))
	if err != nil {
		return nil, err
	}
	for _, extension := range []string{".gif", ".jpg", ".png"} {
		if strings.Index(lower.String(), extension) > 0 {
			label, err := auth.GetWAPLang(legacy.TextFromString("\u56fe|\u5716|PIC"), legacy.TextFromString(lang))
			if err != nil {
				return nil, err
			}
			return &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Image: &frontend.MyFileDisplayImage{URL: value, Alt: label.String()}}}}, nil
		}
	}
	return nativeAccountGroupText(value), nil
}

// Latest showImg lowercases first; # is stripped only when its index is > 0.
func nativeAccountGroupShowImg(value string) (*frontend.MyFileDisplayContent, error) {
	lower, err := legacy.CLRLowerZhCN(legacy.TextFromString(value))
	if err != nil {
		return nil, err
	}
	value = lower.String()
	if index := strings.IndexByte(value, '#'); index > 0 {
		value = value[:index]
	}
	for _, extension := range []string{".gif", ".jpg", ".jpeg", ".png"} {
		if strings.HasSuffix(value, extension) {
			return &frontend.MyFileDisplayContent{Parts: []frontend.MyFileDisplayPart{{Image: &frontend.MyFileDisplayImage{URL: value, Alt: "load..."}}}}, nil
		}
	}
	return nativeAccountGroupText(value), nil
}

func nativeAccountGroupControl(ctx context.Context, raw string) frontend.GroupBuyControl {
	u, err := url.Parse(raw)
	if err == nil && nativeAccountGroupPresentationTargetInstalled(ctx, u.Path) {
		return frontend.GroupBuyControl{URL: raw, Bound: true}
	}
	return frontend.GroupBuyControl{PendingReason: "native destination is not installed"}
}

func nativeAccountGroupMessage(message string) *frontend.HomepageContent {
	return &frontend.HomepageContent{Template: "<span>{{.Values.message}}</span>", Values: map[string]string{"message": message}}
}

func nativeAccountGroupBuyView(ctx context.Context, source httpapp.NativeGroupBuyPageView) (frontend.GroupBuyView, error) {
	if !nativeAccountGroupPresentationTargetInstalled(ctx, httpapp.NativeGroupBuyPath) || source.PageContext.Navigation == nil || (source.SourceVersion != "2" && source.SourceVersion != "3") {
		return frontend.GroupBuyView{}, errors.New("native group purchase presentation is not bound")
	}
	v := frontend.GroupBuyView{PageContext: frontend.ClonePageContext(source.PageContext), CustomLayout: source.Layout,
		SourceVersion: source.SourceVersion, Outcome: frontend.GroupBuyReady, Info: source.Info, ActorUserID: source.ActorUserID,
		AdmissionConfirmed: true, DisplayConfirmed: true, InfoConfirmed: true,
		VisitReached: source.VisitReached, RetryForbidden: source.RetryForbidden}
	v.Links = map[string]frontend.GroupBuyControl{
		"up":   nativeAccountGroupControl(ctx, httpapp.NativeGroupInfoPath+"?"+url.Values{"siteid": {v.SiteID}}.Encode()),
		"home": nativeAccountGroupControl(ctx, frontend.HomepagePath+"?"+url.Values{"siteid": {v.SiteID}, "classid": {"0"}}.Encode()),
	}
	switch source.Info {
	case "DENIED", "NOTUSER":
		v.Outcome = frontend.GroupBuyDenied
		if source.Info == "NOTUSER" {
			v.Outcome = frontend.GroupBuyMissing
		}
		v.Error = nativeAccountGroupMessage(source.Error)
	case "OK":
		if len(source.Receipts) != 2 {
			return v, errors.New("native group purchase success lacks both write receipts")
		}
		for _, receipt := range source.Receipts {
			if !receipt.Attempted || !receipt.Committed || !receipt.ReadBackVerified {
				return v, errors.New("native group purchase write was not verified")
			}
		}
		v.PurchaseCommitted = true
	case "CLOSE", "NOTRIGHT", "MASTERNO":
	default:
		if !source.ExpiryDisplayConfirmed {
			return v, errors.New("native original expiry display phase is unconfirmed")
		}
		amount, err := legacy.ParseDecimal(source.CurrentRMB)
		if err != nil {
			return v, err
		}
		fixed, err := legacy.FormatCLRDecimalFixed2ZhCN(amount)
		if err != nil {
			return v, err
		}
		identity, err := nativeAccountGroupMyID(source.CurrentIdentityName, v.Lang)
		if err != nil {
			return v, err
		}
		target, err := nativeAccountGroupShowImg(source.TargetName)
		if err != nil {
			return v, err
		}
		v.Purchase = &frontend.GroupBuyPurchaseDisplay{Num: source.Num, ToID: source.ToID, BackURL: source.BackURL,
			CurrentRMBF2: fixed.String(), CurrentIdentity: identity, CurrentExpiry: source.CurrentExpiry, TargetName: target,
			PriceRank: strconv.FormatInt(source.Price, 10), FormattingConfirmed: true,
			Preview: nativeAccountGroupControl(ctx, httpapp.NativeGroupBuyPath), Payment: nativeAccountGroupControl(ctx, httpapp.NativeGroupBuyPath)}
		v.Links["recharge"] = nativeAccountGroupControl(ctx, "/chinabank_wap/selbank_wap.html?"+url.Values{"siteid": {v.SiteID}}.Encode())
	}
	if err := frontend.ValidateGroupBuyView(v); err != nil {
		return v, err
	}
	return v, nil
}

func nativeAccountGroupInfoView(ctx context.Context, source httpapp.NativeGroupInfoPageView) (frontend.GroupInfoView, error) {
	if !nativeAccountGroupPresentationTargetInstalled(ctx, httpapp.NativeGroupInfoPath) || source.PageContext.Navigation == nil || (source.SourceVersion != "2" && source.SourceVersion != "3") {
		return frontend.GroupInfoView{}, errors.New("native group return presentation is not bound")
	}
	v := frontend.GroupInfoView{PageContext: frontend.ClonePageContext(source.PageContext), CustomLayout: source.Layout,
		SourceVersion: source.SourceVersion, AdmissionConfirmed: true, DisplayConfirmed: true, FormattingConfirmed: true, ManagerConfirmed: true}
	if source.Error != "" {
		v.Denied, v.Message = true, nativeAccountGroupMessage(source.Error)
		return v, frontend.ValidateGroupInfoView(v)
	}
	if !source.ExpiryDisplayConfirmed {
		return v, errors.New("native original group return expiry phase is unconfirmed")
	}
	var err error
	v.CurrentIdentity, err = nativeAccountGroupMyID(source.CurrentIdentityName, v.Lang)
	if err != nil {
		return v, err
	}
	v.CurrentExpiry, v.BackURL, v.Manager, v.NullList = source.CurrentExpiry, source.BackURL, source.Manager, source.NullList
	v.Return = nativeAccountGroupControl(ctx, source.BackURL)
	if v.Manager {
		v.Manage = nativeAccountGroupControl(ctx, source.ManageURL)
	}
	for _, row := range source.Rows {
		name, err := nativeAccountGroupShowImg(row.Name)
		if err != nil {
			return v, err
		}
		v.Rows = append(v.Rows, frontend.GroupInfoRow{ID: strconv.FormatInt(row.ID, 10), PriceRank: strconv.FormatInt(row.Price, 10),
			Name: name, MoneyRate: row.MoneyRate, ExperienceRate: row.ExperienceRate,
			Purchase: nativeAccountGroupControl(ctx, row.PurchaseURL), Permission: nativeAccountGroupControl(ctx, row.PermissionURL)})
	}
	v.DefaultContactCount, v.ContactSpaceFallback = source.DefaultContactCount, source.ContactSpaceFallback
	for _, raw := range source.ContactNames {
		name, err := nativeAccountGroupMyID(raw, v.Lang)
		if err != nil {
			return v, err
		}
		v.ContactNames = append(v.ContactNames, name)
	}
	for _, link := range source.RuleLinks {
		v.RuleLinks = append(v.RuleLinks, nativeAccountGroupControl(ctx, link.URL))
	}
	return v, frontend.ValidateGroupInfoView(v)
}

func nativeAccountRenderGroupBuy(ctx context.Context, source httpapp.NativeGroupBuyPageView) ([]byte, error) {
	v, err := nativeAccountGroupBuyView(ctx, source)
	if err != nil {
		return nil, err
	}
	return frontend.RenderGroupBuyHTML(ctx, v)
}

func nativeAccountRenderGroupInfo(ctx context.Context, source httpapp.NativeGroupInfoPageView) ([]byte, error) {
	v, err := nativeAccountGroupInfoView(ctx, source)
	if err != nil {
		return nil, err
	}
	return frontend.RenderGroupInfoHTML(ctx, v)
}
