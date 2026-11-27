package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeClanPurchaseKind(kind frontend.ClanPageKind) (auth.NativeClanPurchaseKind, bool) {
	switch kind {
	case frontend.ClanBuyMembers:
		return auth.NativeClanPurchaseMembers, true
	case frontend.ClanBuyPower:
		return auth.NativeClanPurchasePower, true
	case frontend.ClanBuyAdminPower:
		return auth.NativeClanPurchaseAdminPower, true
	default:
		return "", false
	}
}

func (s *NativeClanService) purchaseBack(values legacy.RequestValues, page nativeMemberResolvedPage, id string, kind frontend.ClanPageKind) (string, error) {
	value := values.Query.Get("backurl")
	if len(value) == 0 {
		value = values.Form.Get("backurl")
	}
	if len(value) == 0 {
		path := "/clan/app.html"
		if kind == frontend.ClanBuyPower {
			path = "/clan/my.html"
		}
		value = legacy.TextFromString(s.link(path, page.context, url.Values{"id": {id}}).URL)
	}
	filtered, err := page.filter.ToHtm(value)
	if err != nil {
		return "", err
	}
	decoded, err := legacy.ReferenceURLDecode(filtered)
	if err != nil {
		return "", err
	}
	decoded, err = auth.AdminLayoutURLtoWAP(decoded)
	if err != nil {
		return "", err
	}
	return nativeClanNavigationFromWAP(decoded.String())
}

func nativeClanNavigationFromWAP(source string) (string, error) {
	// Keep the WAP spelling at source boundaries only. Typed links, hidden
	// fields and redirects carry raw navigation and escape it at their sink.
	back := strings.NewReplacer("&amp;amp;", "&", "&amp;", "&").Replace(source)
	if !nativeClanTerminalSecretFreeURL(back, 0) {
		return "", ErrNativeClanTerminalSource
	}
	return back, nil
}

func (s *NativeClanService) purchasePage(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, mode frontend.ClanBodyMode, err error) {
	step.View = view
	mode = frontend.ClanBodyPurchase
	operation, ok := nativeClanPurchaseKind(view.Kind)
	if !ok {
		return step, mode, repository.ErrNativeClan
	}
	action, err := read("action")
	if err != nil {
		return step, mode, err
	}
	money, err := read("tomoney")
	if err != nil {
		return step, mode, err
	}
	password, err := read("changePW")
	if err != nil {
		return step, mode, err
	}
	id, err := read("id")
	if err != nil {
		return step, mode, err
	}
	var lease *repository.NativeClanLease
	var book *repository.NativeClan
	if view.Kind != frontend.ClanBuyPower {
		id, err = auth.NativeClanNumeric(id, "0")
		if err != nil {
			return step, mode, err
		}
		number, e := legacy.ParseCLRInt32(id)
		if e != nil {
			return step, mode, e
		}
		lease, err = open(action.String() == "add")
		if err != nil {
			return step, mode, err
		}
		book, err = lease.Clan(int64(number))
		if err != nil {
			return step, mode, err
		}
		if book == nil {
			return nativeClanAdminTipStep(step, "\u65e0\u6b64\u5bb6\u65cf\uff01", ""), mode, nil
		}
		if book.SiteID != page.envelope.Site.SiteID {
			return nativeClanAdminTipStep(step, "\u672c\u7ad9\u65e0\u6b64\u5bb6\u65cf\uff01", ""), mode, nil
		}
	}
	view.ID = id.String()
	step.View = view
	back, err := s.purchaseBack(values, page, view.ID, view.Kind)
	if err != nil {
		return step, mode, err
	}
	step.BackURL = back
	identity := nativeClanPasswordIdentity(page)
	if identity == nil || identity.UserID == 0 {
		step.Terminal = nativeClanAdminLogin
		return step, mode, nil
	}
	if lease == nil {
		lease, err = open(action.String() == "add")
		if err != nil {
			return step, mode, err
		}
	}
	site := page.envelope.Site.SiteID
	setting, err := lease.Setting(site)
	if err != nil {
		return step, mode, err
	}
	if setting == nil {
		return nativeClanAdminTipStep(step, "\u7ad9\u957f\u8fd8\u6ca1\u6709\u914d\u5236\u6b64\u53c2\u6570\u3002", back), mode, nil
	}
	rate := setting.AddPowerNeedMoney
	balance := page.user.Money
	power := int64(0)
	if view.Kind == frontend.ClanBuyPower {
		member, e := lease.AnyBaseMember(site, identity.UserID)
		if e != nil {
			return step, mode, e
		}
		if member == nil {
			return nativeClanAdminTipStep(step, "\u60a8\u4e0d\u662f\u672c\u65cf\u6210\u5458\uff0c\u65e0\u6743\u64cd\u4f5c\u3002", back), mode, nil
		}
		power = member.Power
	} else {
		if nativeClanInt(book.CreateID) != identity.UserIDText.String() {
			return nativeClanAdminTipStep(step, "\u62b1\u6b49\uff0c\u53ea\u6709\u5f53\u524d\u5bb6\u65cf\u7684\u65cf\u957f\u624d\u6709\u6743\u9650\u64cd\u4f5c\uff01", back), mode, nil
		}
		balance = book.Money
		if view.Kind == frontend.ClanBuyMembers {
			rate = setting.AddMemberNeedMoney
		}
	}
	csrf, err := nativeClanToken(session, page, view, "add", true)
	if err != nil {
		return step, mode, err
	}
	if action.String() == "add" {
		if err = nativeClanContinuationToken(session, page, view, "add", values); err != nil {
			return step, mode, err
		}
		count := int64(0)
		if book != nil {
			count = book.MemberCount
		}
		consume := func() error { return nativeClanConsumeToken(session, page, view, "add") }
		appendReceipt := func(receipt repository.NativeClanReceipt, e error) error {
			*receipts = append(*receipts, receipt)
			return e
		}
		steps := auth.NativeClanPurchaseRunSteps{
			Numeric: auth.NativeMemberRelationsIsNumeric,
			Waiting: func() (bool, error) {
				value, e := s.Pages.setting("KL_CheckIPTime")
				if e != nil {
					return false, e
				}
				view.WaitingSeconds = value.String()
				threshold, e := legacy.ParseCLRInt64ZhCN(value)
				if e != nil {
					return false, e
				}
				if threshold == 0 {
					return false, nil
				}
				seconds, e := lease.ActionSeconds(site, identity.UserID, page.ip)
				return threshold > seconds, e
			},
			Members: func(spend, delta int64) error {
				if e := consume(); e != nil {
					return e
				}
				book.Money -= spend
				book.MaxMemberCount += delta
				book.Notice = "\u65cf\u957f\u589e\u52a0\u6210\u5458\u6570:" + nativeClanInt(delta) + "\u4e2a[br]" + book.Notice
				return appendReceipt(lease.UpdateClan(*book))
			},
			AdminPower: func(spend, delta int64) error {
				if e := consume(); e != nil {
					return e
				}
				book.Money -= spend
				book.Notice = "\u65cf\u957f\u8d2d\u4e70\u80fd\u91cf\u5e73\u5747\u6bcf\u4eba\u5f97\u5230:" + nativeClanInt(delta) + "\u4e2a[br]" + book.Notice
				if e := appendReceipt(lease.UpdateClan(*book)); e != nil {
					return e
				}
				return appendReceipt(lease.AddPurchasePowerForClan(site, book.ID, delta))
			},
			Power: func(spend, delta int64) error {
				if e := consume(); e != nil {
					return e
				}
				if e := appendReceipt(lease.ChangePurchaseMoney(site, identity.UserID, -spend)); e != nil {
					return e
				}
				if e := appendReceipt(lease.AddPurchasePowerForUser(site, identity.UserID, delta)); e != nil {
					return e
				}
				return appendReceipt(lease.RemainingBankLog(site, identity.UserID, "\u8d2d\u4e70\u80fd\u91cf", "-"+money.String(), identity.UserID, page.nickname.String(), "\u8d2d\u4e70\u5bb6\u65cf\u6218\u6597\u80fd\u91cf"+nativeClanInt(delta), page.ip))
			},
			Visit: func() error {
				return s.remainingVisit(ctx, r, page, session, values, "\u8d2d\u4e70\u4e86\u6218\u6597\u80fd\u91cf")
			},
		}
		result, e := auth.RunNativeClanPurchase(auth.NativeClanPurchaseRunInput{Kind: operation, Password: password, StoredPassword: identity.Password, ToMoney: money, Balance: balance, Rate: rate, Members: count}, steps)
		if e != nil {
			return step, mode, e
		}
		view.Info, view.InfoConfirmed = result.Info, true
		if result.Info == "OK" {
			if !repository.NativeClanReceiptsVerified(*receipts) {
				return step, mode, repository.ErrNativeClan
			}
			view.MutationCommitted = true
			csrf, err = nativeClanToken(session, page, view, "add", true)
			if err != nil {
				return step, mode, err
			}
		}
	}
	if (view.SourceVersion != "1" || view.Info != "OK" && view.Info != "CLOSE") && nativeMemberLoginMissing(s.RemainingStages) {
		return step, mode, ErrNativeClanTerminalSource
	}
	var web frontend.ClanSourceText
	if view.SourceVersion != "1" {
		selected, e := s.RemainingStages.PurchaseWEB(ctx, r, view.Kind, view.PageContext)
		if e != nil {
			return step, mode, e
		}
		if selected == nil {
			return step, mode, ErrNativeClanTerminalSource
		}
		web = nativeClanText(selected.String())
		if selected.String() != "" {
			mode = frontend.ClanBodyPurchaseWeb
		}
	}
	if view.SourceVersion == "1" && view.Info != "OK" && view.Info != "CLOSE" {
		target, e := s.RemainingStages.CompactPurchaseTarget(ctx, r, view.Kind, view.PageContext)
		if e != nil {
			return step, mode, e
		}
		if target == nil {
			return step, mode, ErrNativeClanTerminalSource
		}
		value := target.String()
		view.Text.PurchaseToUserID = &value
	}
	parsedBack, err := url.Parse(back)
	if err != nil {
		return step, mode, err
	}
	backPath := "/" + strings.TrimPrefix(parsedBack.Path, "/")
	purchase := &frontend.ClanPurchasePage{MoneyName: page.display.MoneyName.String(), Balance: nativeClanInt(page.user.Money), Power: nativeClanInt(power), State: nativeClanInt(rate), ToMoney: money.String(), BackURL: back, WebTemplate: web, Form: frontend.ClanFormBinding{URL: nativeClanPath(view.Kind), CSRF: csrf, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodPost, nativeClanPath(view.Kind))}, Return: frontend.ClanLink{URL: back, Bound: s.Controls != nil && s.Controls.OriginalGamesControlInstalled(http.MethodGet, backPath)}, Home: s.link(frontend.HomepagePath, view.PageContext, url.Values{"classid": {"0"}})}
	if book != nil {
		purchase.ClanMoney = nativeClanInt(book.Money)
		purchase.MemberCount = nativeClanInt(book.MemberCount)
		purchase.MaxMemberCount = nativeClanInt(book.MaxMemberCount)
		purchase.MinimumSpend = nativeClanInt(rate * book.MemberCount)
	}
	switch view.Kind {
	case frontend.ClanBuyMembers:
		view.BuyMembers = purchase
	case frontend.ClanBuyPower:
		view.BuyPower = purchase
	case frontend.ClanBuyAdminPower:
		view.BuyAdminPower = purchase
	}
	step.View = view
	return step, mode, nil
}
