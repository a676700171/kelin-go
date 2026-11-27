package auth

import (
	"kelin-go/internal/legacy"
	"slices"
	"strconv"
)

type WAPReferenceUserInfoActionSteps struct {
	Now      func() (legacy.CLRDateTimeValue, error)
	Progress func(int32) error
	Count    func() (int64, error)
	Reward   func(legacy.Text, legacy.Text) error
	BankLog  func(legacy.Text, legacy.Text, legacy.Text) error
	ShowTip  func(legacy.Text, legacy.Text) error
}

// The prepared viewer row is intentionally not reloaded after Progress/Reward.
// PageWap never wrapped these writes in a transaction or retried them.
func RunWAPReferenceUserInfoAction(s *WAPReferenceUserInfoState, viewer *WAPReferenceUserInfoUser, action int32, p WAPReferenceUserInfoActionSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	if textEqual(s.UserID, "0") {
		return nil
	}
	if viewer == nil || viewer.WAPUserModel == nil {
		return legacy.ErrCLRNullString
	}
	r := referenceUserInfoRun{}
	date := wapBookActionMust(legacy.CLRBusinessDateTime(viewer.ActionTime, 0))
	format := legacy.TextFromString("{0:yyyy-MM-dd}")
	previous := wapBookActionMust(legacy.FormatCLRMembershipDateZhCN(format, date))
	r.need(p.Now != nil, "Action DateTime.Now")
	now := wapBookActionMust(p.Now())
	today := wapBookActionMust(legacy.FormatCLRMembershipDateZhCN(format, now))
	if !slices.Equal(previous, today) {
		return nil
	}
	r.need(p.Progress != nil, "UpdateActionProgress")
	if err := p.Progress(action); err != nil {
		return err
	}
	if !textEqual(viewer.ActionState, "0") {
		return nil
	}
	r.need(p.Count != nil, "wap_action.GetListCount")
	count := wapBookActionMust(p.Count())
	version := wapBookActionMust(WAPReferenceUserInfoUserText(s.Site, "Version"))
	values := [3]legacy.Text{}
	for i := range values {
		values[i] = BasePageArrayPart(version, '|', 36+i)
	}
	for i := range values {
		if !wapBookActionMust(legacy.CLRIsNumericZhCN(values[i])) {
			values[i] = legacy.TextFromString("0")
		}
	}
	if textEqual(values[0], "0") || !textEqual(values[0], strconv.FormatInt(count, 10)) {
		return nil
	}
	r.need(p.Reward != nil, "RewardDailyActions")
	if err := p.Reward(values[1], values[2]); err != nil {
		return err
	}
	now = wapBookActionMust(p.Now())
	dateText := wapBookActionMust(legacy.FormatCLRVisitGeneralDateZhCN(now))
	t := legacy.TextFromString
	r.need(p.BankLog != nil, "SaveBankLog")
	if err := p.BankLog(t("\u5b8c\u6210\u4efb\u52a1"), values[1], concatWAPGateText(t("\u5b8c\u6210\u65f6\u95f4["), dateText, t("]"))); err != nil {
		return err
	}
	name := wapBookActionMust(WAPReferenceUserInfoUserText(s.Site, "sitemoneyname"))
	r.need(p.ShowTip != nil, "daily actions ShowTipInfo")
	return p.ShowTip(concatWAPGateText(t("\u606d\u559c\u60a8\u4eca\u5929\u5b8c\u6210"), values[0], t("\u4e2a\u4efb\u52a1\uff0c\u9001"), name, t(":"), values[1], t("\u4e2a\uff1b\u9001\u7ecf\u9a8c:"), values[2], t("\u4e2a\u3002")), t(""))
}
