package repository

import (
	"context"
	"strconv"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Each step must admit and execute one original command. Admission must also
// cover the whole selected path before the first INSERT, including uniqueness
// and concurrent writers. No production binding is supplied by this sequence.
type registrationWriteSteps struct {
	Admit      func(context.Context, RegistrationInput, auth.SiteInfo) error
	InsertUser func(context.Context, registrationWritePlan) (int64, error)
	Insert     func(context.Context, registrationWritePlan) error
	Reward     func(context.Context, int64, int64, int64) error
	Invite     func(context.Context, int64, int64, string) error
}

// executeRegistrationWriteSequence preserves WapReg's committed prefix. It
// never retries a command, wraps the sequence in a transaction, or compensates
// an INSERT. Later literal plans deliberately remain at their original stages.
func executeRegistrationWriteSequence(ctx context.Context, in RegistrationInput, site *auth.SiteInfo, steps registrationWriteSteps) (int64, error) {
	if site == nil || steps.Admit == nil || steps.InsertUser == nil {
		return 0, registrationWritePending("registration writer binding")
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	config := *site
	if in.InitialMoneyLiteral != nil {
		moneyLiteral := *in.InitialMoneyLiteral
		in.InitialMoneyLiteral = &moneyLiteral
	}
	var referrerID int64
	hasReferrer := in.ReferrerID != nil
	if hasReferrer {
		referrerID = *in.ReferrerID
		// Callbacks cannot change the remaining commands through the input pointer.
		copiedReferrer := referrerID
		in.ReferrerID = &copiedReferrer
	}
	var referrerLiteral string
	if in.ReferrerLiteral != nil {
		referrerLiteral = *in.ReferrerLiteral
		if !utf8.ValidString(referrerLiteral) {
			return 0, registrationWritePending("referrer UTF8 transport")
		}
		copiedLiteral := referrerLiteral
		in.ReferrerLiteral = &copiedLiteral
		hasReferrer, _ = legacy.CLRIsNumericZhCN(legacy.TextFromString(referrerLiteral))
	}
	welcome := len(legacy.TextFromString(config.MailServer).Trim()) != 0
	money, experience := int64(0), int64(0)
	if hasReferrer {
		// Both original helpers use Int64.Parse and independent catch-to-zero.
		money = legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(config.MoneyRegular), 4)
		experience = legacy.CLRVisitLevelRegularZhCN(legacy.TextFromString(config.LvlRegular), 4)
	}
	reward := hasReferrer && money != 0
	if (welcome || reward) && steps.Insert == nil || reward && steps.Reward == nil || in.InviteMode && steps.Invite == nil {
		return 0, registrationWritePending("registration continuation binding")
	}
	userPlan, err := planRegistrationUserInsert(in)
	if err != nil {
		return 0, err
	}
	if err := steps.Admit(ctx, in, config); err != nil {
		return 0, err
	}
	userID, err := steps.InsertUser(ctx, userPlan)
	if err != nil {
		return userID, err
	}
	if userID <= 0 {
		return 0, registrationWritePending("registration returned identity domain")
	}
	if welcome {
		plan, err := planRegistrationSystemMessage(in.SiteID, in.SiteID, userID,
			config.Nickname, config.SiteName+" \u6b22\u8fce\u60a8\uff01", config.MailServer)
		if err != nil {
			return userID, err
		}
		if err := steps.Insert(ctx, plan); err != nil {
			return userID, err
		}
	}
	if reward {
		if in.ReferrerLiteral != nil {
			referrerID, err = registrationReferrerIntegerLiteral(referrerLiteral)
			if err != nil {
				return userID, err
			}
		}
		if err := steps.Reward(ctx, referrerID, money, experience); err != nil {
			return userID, err
		}
		friend, err := planRegistrationFriendInsert(in.SiteID, referrerID, userID, in.Nickname)
		if err != nil {
			return userID, err
		}
		if err := steps.Insert(ctx, friend); err != nil {
			return userID, err
		}
		title := "\u65b0\u4f1a\u5458 " + in.Nickname + " \u6ce8\u518c\u6210\u529f\uff0c\u4f60\u83b7\u5f97" + strconv.FormatInt(money, 10) +
			"\u4e2a" + config.SiteMoneyName + "\u5956\u52b1\uff01\u7ecf\u9a8c\u83b7\u5f97\uff1a" + strconv.FormatInt(experience, 10)
		message, err := planRegistrationSystemMessage(in.SiteID, in.SiteID, referrerID,
			config.Nickname, title, "\u63a8\u8350\u6210\u529f")
		if err != nil {
			return userID, err
		}
		if err := steps.Insert(ctx, message); err != nil {
			return userID, err
		}
	}
	if in.InviteMode {
		if err := steps.Invite(ctx, in.SiteID, userID, in.RegCode); err != nil {
			return userID, err
		}
	}
	return userID, nil
}
