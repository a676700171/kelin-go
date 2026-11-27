package httpapp

import (
	"context"
	"net/http"
	"net/url"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (s *NativeClanService) attackPage(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), open func(bool) (*repository.NativeClanLease, error), receipts *[]repository.NativeClanReceipt) (step nativeClanAdminStep, err error) {
	step.View = view
	if _, err = read("action"); err != nil {
		return step, err
	}
	number, err := read("page")
	if err != nil {
		return step, err
	}
	view.PageNumber = number.String()
	id, err := read("id")
	if err != nil {
		return step, err
	}
	view.ID = id.String()
	target, err := read("touserid")
	if err != nil {
		return step, err
	}
	view.ToUserID = target.String()
	step.View = view
	back := s.link("/clan/user_pk_list.html", view.PageContext, url.Values{"page": {view.PageNumber}, "id": {view.ID}}).URL
	step.BackURL = back
	identity := nativeClanPasswordIdentity(page)
	if identity == nil || identity.UserID == 0 {
		step.Terminal = nativeClanAdminLogin
		return step, nil
	}
	lease, err := open(true)
	if err != nil {
		return step, err
	}
	site := page.envelope.Site.SiteID
	if _, err = lease.Setting(site); err != nil {
		return step, err
	}
	if identity.UserIDText.String() == target.String() {
		return nativeClanAdminTipStep(step, "\u62b1\u6b49\uff0c\u4e0d\u80fd\u653b\u51fb\u81ea\u5df1\u3002", back), nil
	}
	targetID, err := legacy.ParseCLRInt64ZhCN(target)
	if err != nil {
		return step, err
	}
	same, err := lease.SameClanMembers(site, identity.UserID, targetID)
	if err != nil {
		return step, err
	}
	if same > 0 {
		return nativeClanAdminTipStep(step, "\u62b1\u6b49\uff0c\u5bf9\u65b9\u4e0e\u81ea\u5df1\u5728\u540c\u4e00\u4e2a\u5bb6\u65cf\u4e2d\uff0c\u4e0d\u80fd\u653b\u51fb\u81ea\u5df1\u540c\u80de\u3002", back), nil
	}
	ownPK, err := lease.PK(site, identity.UserID)
	if err != nil {
		return step, err
	}
	otherPK, err := lease.PK(site, targetID)
	if err != nil {
		return step, err
	}
	if ownPK == nil {
		return step, legacy.ErrCLRNullString
	}
	if ownPK.PassTime < 5 {
		return nativeClanAdminTipStep(step, "\u5bf9\u4e0d\u8d77,5\u79d2\u5185\u4e0d\u53ef\u4ee5\u8fdb\u884c\u591a\u6b21\u653b\u51fb,\u8bf7\u7a0d\u5019\u518d\u8bd5!", back), nil
	}
	if otherPK == nil {
		return nativeClanAdminTipStep(step, "\u5bf9\u4e0d\u8d77,\u5bf9\u65b9\u5df2\u79bb\u7ebf!", back), nil
	}
	own, err := lease.AnyBaseMember(site, identity.UserID)
	if err != nil {
		return step, err
	}
	other, err := lease.AnyBaseMember(site, targetID)
	if err != nil {
		return step, err
	}
	if own == nil {
		return step, legacy.ErrCLRNullString
	}
	if own.Power < 1 {
		return nativeClanAdminTipStep(step, "\u5bf9\u4e0d\u8d77,\u4f60\u7684\u80fd\u91cf\u5df2\u7a7a,\u4e0d\u80fd\u7ee7\u7eed\u653b\u51fb!", back), nil
	}
	if other == nil {
		return step, legacy.ErrCLRNullString
	}
	if other.Power < 1 {
		return nativeClanAdminTipStep(step, "\u5bf9\u4e0d\u8d77,\u5bf9\u65b9\u7684\u80fd\u91cf\u4e0d\u8db3,\u4e0d\u80fd\u7ee7\u7eed\u653b\u51fb!", back), nil
	}
	delta, err := auth.NativeClanAttackDamage(own.Mark, other.Mark, own.Power, other.Power, func(min, max int32) (int32, error) {
		if nativeMemberLoginMissing(s.RemainingStages) {
			return 0, auth.ErrNativeClanArithmetic
		}
		return s.RemainingStages.AttackRandom(ctx, r, min, max)
	})
	if err != nil {
		return step, err
	}
	if err = nativeClanContinuationToken(session, page, view, "attack", values); err != nil {
		return step, err
	}
	ownPK.AttackTime, err = s.now()
	if err != nil {
		return step, err
	}
	ownPK.JoinTime, err = s.now()
	if err != nil {
		return step, err
	}
	if err = nativeClanConsumeToken(session, page, view, "attack"); err != nil {
		return step, err
	}
	appendReceipt := func(receipt repository.NativeClanReceipt, e error) error {
		*receipts = append(*receipts, receipt)
		return e
	}
	if err = appendReceipt(lease.SavePK(*ownPK, false)); err != nil {
		return step, err
	}
	if err = appendReceipt(lease.AttackMember(site, identity.UserID, delta, false)); err != nil {
		return step, err
	}
	if err = appendReceipt(lease.AttackClans(site, identity.UserID, delta.OwnMark)); err != nil {
		return step, err
	}
	if err = appendReceipt(lease.AttackMember(site, targetID, delta, true)); err != nil {
		return step, err
	}
	if err = appendReceipt(lease.AddPKMessage(site, identity.UserID, targetID, 2, page.nickname.String(), otherPK.Nickname, "\u6210\u529f\u653b\u51fb", nil, false)); err != nil {
		return step, err
	}
	if !repository.NativeClanReceiptsVerified(*receipts) {
		return step, repository.ErrNativeClan
	}
	message := "\u653b\u51fb\u6210\u529f,\u5bf9\u65b9\u80fd\u529b\u80fd\u91cf\u51cf\u5c0f" + nativeClanInt(delta.VictimPower) + "!<br />\u81ea\u5df1:<br />\u6218\u6597\u80fd\u91cf-" + nativeClanInt(delta.OwnPower) + "<br />\u6218\u6597\u79ef\u5206+" + nativeClanInt(delta.OwnMark) + "<br />"
	return nativeClanAdminTipStep(step, message, back), nil
}
