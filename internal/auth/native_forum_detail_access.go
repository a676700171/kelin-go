package auth

import (
	"errors"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeForumDetailAccess = errors.New("native forum detail access input unavailable")
var ErrNativeForumDetailAction = errors.New("native forum detail action requires a migrated provider")

type NativeForumDetailRestriction string

const (
	NativeForumDetailNoRestriction NativeForumDetailRestriction = ""
	NativeForumDetailMissing       NativeForumDetailRestriction = "missing"
	NativeForumDetailReview        NativeForumDetailRestriction = "under-review"
	NativeForumDetailClassMismatch NativeForumDetailRestriction = "class-mismatch"
	NativeForumDetailRecycle       NativeForumDetailRestriction = "recycle-manager-required"
	NativeForumDetailLogin         NativeForumDetailRestriction = "login-required"
	NativeForumDetailMobile        NativeForumDetailRestriction = "mobile-required"
	NativeForumDetailReply         NativeForumDetailRestriction = "reply-required"
	NativeForumDetailMoney         NativeForumDetailRestriction = "money-required"
	NativeForumDetailExperience    NativeForumDetailRestriction = "experience-required"
	NativeForumDetailPayment       NativeForumDetailRestriction = "payment-confirmation"
	NativeForumDetailBalance       NativeForumDetailRestriction = "payment-balance-insufficient"
	NativeForumDetailClassModel    NativeForumDetailRestriction = "class-model-mismatch"
	NativeForumDetailClassClosed   NativeForumDetailRestriction = "class-closed"
)

type NativeForumDetailCurrency string

const (
	NativeForumDetailCoins NativeForumDetailCurrency = "money"
	NativeForumDetailRMB   NativeForumDetailCurrency = "rmb"
)

type NativeForumDetailInlineMode string

const (
	NativeForumDetailInlineNone  NativeForumDetailInlineMode = ""
	NativeForumDetailInlineReply NativeForumDetailInlineMode = "reply"
	NativeForumDetailInlineCoins NativeForumDetailInlineMode = "buy"
	NativeForumDetailInlineRMB   NativeForumDetailInlineMode = "buyrmb"
)

// These values must come from the actual admitted page, post and member reads.
// Manager booleans are separate decisions, not inferred from an arbitrary ID.
type NativeForumDetailAccessInput struct {
	SiteID, ClassID, PostID, PostSiteID, PostClassID int64
	PostFound                                        bool
	CheckState, LockState, ViewType, ViewMoney       int64
	UserID, Money, Experience                        int64
	UserIDText, AuthorID                             string
	RMB                                              legacy.Decimal
	SiteVersion, Content, FcountFlags                legacy.Text
	IsAdmin, CanManageRecycle, CanManageReply        bool
	AllowedUA, AllowedIP, HasReply, BuyConfirmed     bool
	IndexOf                                          WAPCultureIndexOf
}

// A plan describes the complete required command family. It grants no content
// and performs no mutation; the caller must bind all five witnessed stages.
type NativeForumDetailPurchasePlan struct {
	SiteID, PostID, BuyerID int64
	SellerIDText            string
	Currency                NativeForumDetailCurrency
	Price                   int64
	Flag                    string
	Inline                  bool
	PasswordRequired        bool
	OrderIDRequired         bool
}

func (p NativeForumDetailPurchasePlan) RequiredStages() []string {
	return []string{"fcount-purchase-flag", "buyer-debit", "seller-credit", "buyer-log", "seller-log"}
}

type NativeForumDetailAccessPlan struct {
	PageAllowed, ShowContent, Locked bool
	Restriction                      NativeForumDetailRestriction
	RedirectClassID                  int64
	Threshold, EffectivePrice        int64
	Currency                         NativeForumDetailCurrency
	Purchase                         *NativeForumDetailPurchasePlan
	InlineMode                       NativeForumDetailInlineMode
	AdminInlineAnnotation            bool
}

type NativeForumDetailEntryInput struct {
	SiteID, ClassID, UserID               int64
	ClassPath, ClassSettings, SiteVersion legacy.Text
	AnonymousReplyOpen                    bool
	ListPage, ContentPage                 legacy.Text
	MemberContentSize, SiteContentSize    int64
}

type NativeForumDetailEntryPlan struct {
	Allowed                  bool
	Restriction              NativeForumDetailRestriction
	ListPage, AddClick       legacy.Text
	ContentPage, ContentSize int64
	ReplyAllowed             bool
}

// This is an earlier page-entry policy, not proof of common/feature admission.
// AddClick remains exact text: the source defaults literal "0", not "00".
func PlanNativeForumDetailEntry(in NativeForumDetailEntryInput) (NativeForumDetailEntryPlan, error) {
	plan := NativeForumDetailEntryPlan{}
	if in.SiteID <= 0 || in.ClassID < 0 || in.UserID < 0 {
		return plan, ErrNativeForumDetailAccess
	}
	if in.ClassID != 0 {
		path, err := legacy.CLRLowerZhCN(in.ClassPath)
		if err != nil {
			return plan, err
		}
		if path.String() != "bbs/index.aspx" {
			plan.Restriction = NativeForumDetailClassModel
			return plan, nil
		}
	}
	if nativeForumDetailPart(in.ClassSettings, 0).String() == "1" {
		plan.Restriction = NativeForumDetailClassClosed
		return plan, nil
	}
	plan.ListPage = slices.Clone(in.ListPage)
	if plan.ListPage.String() == "" {
		plan.ListPage = legacy.TextFromString("1")
	}
	plan.ReplyAllowed = in.UserID != 0 || in.AnonymousReplyOpen && nativeForumDetailPart(in.ClassSettings, 12).String() == "1"
	plan.AddClick = nativeForumDetailPart(in.SiteVersion, 65)
	numeric, err := legacy.CLRIsNumericZhCN(plan.AddClick)
	if err != nil {
		return NativeForumDetailEntryPlan{}, err
	}
	if !numeric || plan.AddClick.String() == "0" {
		plan.AddClick = legacy.TextFromString("1")
	}
	plan.ContentSize = in.MemberContentSize
	if plan.ContentSize < -2147483648 || plan.ContentSize > 2147483647 {
		return NativeForumDetailEntryPlan{}, ErrNativeForumDetailAccess
	}
	if plan.ContentSize < 100 {
		plan.ContentSize = in.SiteContentSize
		if plan.ContentSize < -2147483648 || plan.ContentSize > 2147483647 {
			return NativeForumDetailEntryPlan{}, ErrNativeForumDetailAccess
		}
	}
	plan.ContentSize = max(100, plan.ContentSize)
	plan.ContentPage = 1
	if in.ContentPage.String() != "" {
		plan.ContentPage, err = legacy.ParseCLRInt64ZhCN(in.ContentPage)
		if err != nil {
			return NativeForumDetailEntryPlan{}, err
		}
		if plan.ContentPage < -2147483648 || plan.ContentPage > 2147483647 {
			return NativeForumDetailEntryPlan{}, ErrNativeForumDetailAccess
		}
		plan.ContentPage = max(1, plan.ContentPage)
	}
	plan.Allowed = true
	return plan, nil
}

func nativeForumDetailUserText(in NativeForumDetailAccessInput) (string, error) {
	if in.UserID < 0 {
		return "", ErrNativeForumDetailAccess
	}
	if in.UserIDText == "" {
		return strconv.FormatInt(in.UserID, 10), nil
	}
	id, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(in.UserIDText))
	if err != nil || id != in.UserID {
		return "", ErrNativeForumDetailAccess
	}
	return in.UserIDText, nil
}

func nativeForumDetailPart(value legacy.Text, slot int) legacy.Text {
	start, current := 0, 0
	for end, unit := range value {
		if unit == '|' {
			if current == slot {
				return slices.Clone(value[start:end])
			}
			current++
			start = end + 1
		}
	}
	if current == slot {
		return slices.Clone(value[start:])
	}
	return legacy.Text{}
}

func nativeForumDetailMaximum(version legacy.Text) (int64, error) {
	value := nativeForumDetailPart(version, 22)
	numeric, err := legacy.CLRIsNumericZhCN(value)
	if err != nil {
		return 0, err
	}
	if !numeric {
		return 1000, nil
	}
	n, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if n < 2 {
		n = 1000
	}
	return n, nil
}

func nativeForumDetailPaid(in NativeForumDetailAccessInput, plan *NativeForumDetailAccessPlan, currency NativeForumDetailCurrency, price int64, inline bool) error {
	if in.FcountFlags == nil || in.IndexOf == nil {
		return ErrNativeForumDetailAccess
	}
	flag := "BBSNEED"
	if currency == NativeForumDetailRMB {
		flag += "RMB"
	}
	flag += strconv.FormatInt(in.PostID, 10)
	index, err := in.IndexOf(in.FcountFlags, legacy.TextFromString(flag))
	if err != nil {
		return err
	}
	plan.EffectivePrice, plan.Currency = price, currency
	if index >= 0 {
		return nil
	}
	plan.ShowContent, plan.Restriction = false, NativeForumDetailPayment
	if in.UserID == 0 {
		plan.Restriction = NativeForumDetailLogin
		return nil
	}
	affordable := in.Money >= price
	if currency == NativeForumDetailRMB {
		balance, ok := new(big.Rat).SetString(in.RMB.String())
		if !ok {
			return ErrNativeForumDetailAccess
		}
		affordable = balance.Cmp(new(big.Rat).SetInt64(price)) >= 0
	}
	if !affordable {
		plan.Restriction = NativeForumDetailBalance
		return nil
	}
	if in.BuyConfirmed {
		plan.Purchase = &NativeForumDetailPurchasePlan{SiteID: in.SiteID, PostID: in.PostID, BuyerID: in.UserID,
			SellerIDText: in.AuthorID, Currency: currency, Price: price, Flag: flag, Inline: inline,
			PasswordRequired: true, OrderIDRequired: currency == NativeForumDetailRMB}
	}
	return nil
}

func NativeForumDetailInlineProtection(content legacy.Text, admin bool) NativeForumDetailInlineMode {
	if admin {
		return NativeForumDetailInlineNone
	}
	mode := NativeForumDetailInlineNone
	// The latest controller selects one mode, with RMB overriding coins/reply.
	for _, marker := range []struct {
		close string
		mode  NativeForumDetailInlineMode
	}{{"[/reply]", NativeForumDetailInlineReply}, {"[/buy]", NativeForumDetailInlineCoins}, {"[/buyrmb]", NativeForumDetailInlineRMB}} {
		if strings.Index(content.String(), marker.close) > 0 {
			mode = marker.mode
		}
	}
	return mode
}

// PlanNativeForumDetailAccess covers the witnessed post/content gates only.
// Page admission, CheckUserViewSubMoney, feature admission and first-page click
// accounting are caller-owned earlier stages, never bypassed by this plan.
func PlanNativeForumDetailAccess(in NativeForumDetailAccessInput) (NativeForumDetailAccessPlan, error) {
	plan := NativeForumDetailAccessPlan{}
	if in.SiteID <= 0 || in.ClassID < 0 || in.PostID <= 0 {
		return plan, ErrNativeForumDetailAccess
	}
	userText, err := nativeForumDetailUserText(in)
	if err != nil {
		return plan, err
	}
	if !in.PostFound {
		plan.Restriction = NativeForumDetailMissing
		return plan, nil
	}
	if in.PostSiteID != in.SiteID || in.PostClassID < 0 {
		return plan, ErrNativeForumDetailAccess
	}
	if in.CheckState == 1 {
		plan.Restriction = NativeForumDetailReview
		return plan, nil
	}
	if in.PostClassID != in.ClassID {
		plan.Restriction, plan.RedirectClassID = NativeForumDetailClassMismatch, in.PostClassID
		return plan, nil
	}
	if in.CheckState == 2 && !in.CanManageRecycle {
		plan.Restriction = NativeForumDetailRecycle
		return plan, nil
	}
	if in.Content == nil {
		return plan, legacy.ErrCLRNullString
	}
	plan.PageAllowed, plan.ShowContent, plan.Locked = true, true, in.LockState == 1
	plan.InlineMode = NativeForumDetailInlineProtection(in.Content, in.IsAdmin)
	plan.AdminInlineAnnotation = in.IsAdmin
	author := userText == in.AuthorID
	switch {
	case in.ViewType == 1 && in.UserID == 0:
		plan.ShowContent, plan.Restriction = false, NativeForumDetailLogin
	case in.ViewType == 2 && !in.IsAdmin && !author && !in.AllowedUA && !in.AllowedIP:
		plan.ShowContent, plan.Restriction = false, NativeForumDetailMobile
	case in.ViewType == 3 && !in.IsAdmin && !author && !in.HasReply && !in.CanManageReply:
		plan.ShowContent, plan.Restriction = false, NativeForumDetailReply
	case in.ViewType == 4 && !in.IsAdmin && !author && in.Money < in.ViewMoney:
		plan.ShowContent, plan.Restriction, plan.Threshold = false, NativeForumDetailMoney, in.ViewMoney
	case in.ViewType == 5 && !in.IsAdmin && !author && in.Experience < in.ViewMoney:
		plan.ShowContent, plan.Restriction, plan.Threshold = false, NativeForumDetailExperience, in.ViewMoney
	case (in.ViewType == 6 || in.ViewType == 7) && !in.IsAdmin && !author:
		maximum, err := nativeForumDetailMaximum(in.SiteVersion)
		if err != nil {
			return NativeForumDetailAccessPlan{}, err
		}
		price := max(0, min(in.ViewMoney, maximum))
		currency := NativeForumDetailCoins
		if in.ViewType == 7 {
			currency = NativeForumDetailRMB
		}
		if err := nativeForumDetailPaid(in, &plan, currency, price, false); err != nil {
			return NativeForumDetailAccessPlan{}, err
		}
	}
	if plan.Locked {
		plan.ShowContent = false
	}
	return plan, nil
}

// The inline renderer supplies the first witnessed regex match's price text.
// Unlike whole-post payments, the latest inline branch does not clamp negatives.
// Call only after post admission; this does not replace the whole-post gates.
func PlanNativeForumDetailInlinePurchase(in NativeForumDetailAccessInput, currency NativeForumDetailCurrency, priceText legacy.Text) (NativeForumDetailAccessPlan, error) {
	plan := NativeForumDetailAccessPlan{PageAllowed: true, ShowContent: true}
	if in.SiteID <= 0 || in.PostID <= 0 || currency != NativeForumDetailCoins && currency != NativeForumDetailRMB {
		return NativeForumDetailAccessPlan{}, ErrNativeForumDetailAccess
	}
	userText, err := nativeForumDetailUserText(in)
	if err != nil {
		return NativeForumDetailAccessPlan{}, err
	}
	if in.IsAdmin {
		plan.AdminInlineAnnotation = true
		plan.Locked = in.LockState == 1
		plan.ShowContent = !plan.Locked
		return plan, nil
	}
	numeric, err := legacy.CLRIsNumericZhCN(priceText)
	if err != nil {
		return NativeForumDetailAccessPlan{}, err
	}
	price := int64(0)
	if numeric {
		price, err = legacy.ParseCLRInt64ZhCN(priceText)
		if err != nil {
			return NativeForumDetailAccessPlan{}, err
		}
	}
	maximum, err := nativeForumDetailMaximum(in.SiteVersion)
	if err != nil {
		return NativeForumDetailAccessPlan{}, err
	}
	price = min(price, maximum)
	if err := nativeForumDetailPaid(in, &plan, currency, price, true); err != nil {
		return NativeForumDetailAccessPlan{}, err
	}
	if userText == in.AuthorID {
		plan.ShowContent, plan.Restriction = true, NativeForumDetailNoRestriction
	}
	plan.Locked = in.LockState == 1
	if plan.Locked {
		plan.ShowContent = false
	}
	return plan, nil
}

type NativeForumDetailReactionPlan struct {
	Required    bool
	State, Flag string
}

func PlanNativeForumDetailReaction(postID int64, state string, flags legacy.Text, indexOf WAPCultureIndexOf) (NativeForumDetailReactionPlan, error) {
	if postID <= 0 {
		return NativeForumDetailReactionPlan{}, ErrNativeForumDetailAccess
	}
	if state == "" {
		return NativeForumDetailReactionPlan{}, nil
	}
	if state != "0" && state != "1" && state != "2" {
		return NativeForumDetailReactionPlan{}, ErrNativeForumDetailAction
	}
	if flags == nil || indexOf == nil {
		return NativeForumDetailReactionPlan{}, ErrNativeForumDetailAccess
	}
	flag := "BBSH" + strconv.FormatInt(postID, 10)
	index, err := indexOf(flags, legacy.TextFromString(flag))
	if err != nil {
		return NativeForumDetailReactionPlan{}, err
	}
	return NativeForumDetailReactionPlan{Required: index < 0, State: state, Flag: flag}, nil
}
