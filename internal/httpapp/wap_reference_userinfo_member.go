package httpapp

import (
	"context"
	"fmt"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"time"
)

func (f LegacyFlow) bindReferenceUserInfoMember(ctx context.Context, frame *wapReferenceUserInfoFrame, p auth.WAPReferenceUserInfoPageSteps) auth.WAPReferenceUserInfoPageSteps {
	s := frame.page
	// UserInfo.ConnStr reads WapTool._InstanceName, not its constructor field.
	pageConnection := f.referenceUserInfoConnection
	p.SaveVisitZone = func(viewer, target int64) error {
		site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
		if err != nil {
			return err
		}
		nickname, err := referenceBookLeft(s.Nickname, 16)
		if err != nil {
			return err
		}
		name, err := auth.WAPReferenceUserInfoUserText(s.Target, "nickname")
		if err != nil {
			return err
		}
		name, err = referenceBookLeft(name, 16)
		if err != nil {
			return err
		}
		c, err := pageConnection()
		if err != nil {
			return err
		}
		return c.SaveReferenceUserInfoVisit(ctx, site, viewer, target, nickname, name)
	}
	p.TodayZoneCount = func(site, target int64) (int64, error) {
		key := legacy.TextFromString(fmt.Sprintf("bbs_userinfo_today_zone_count:%d:%d", site, target))
		now, err := f.referenceUserInfoNow()
		if err != nil {
			return 0, err
		}
		cached, err := f.WAPReferenceUserInfo.getToday(key, now)
		if err != nil {
			return 0, err
		}
		if cached != nil {
			value, ok := cached.(int64)
			if !ok {
				return 0, referenceUserInfoHTTPPending("today Cache value type")
			}
			return value, nil
		}
		c, err := pageConnection()
		if err != nil {
			return 0, err
		}
		value, err := c.ReferenceUserInfoTodayCount(ctx, site, target)
		if err != nil {
			return 0, err
		}
		now, err = f.referenceUserInfoNow()
		if err != nil {
			return 0, err
		}
		if err := f.WAPReferenceUserInfo.insertToday(key, value, now.UTC().Add(20*time.Second)); err != nil {
			return 0, err
		}
		return value, nil
	}
	p.UpdateZoneCount = func(flag legacy.Text) error {
		target, err := legacy.ParseCLRInt64ZhCN(s.ToUserID)
		if err != nil {
			return err
		}
		site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
		if err != nil {
			return err
		}
		user, err := legacy.ParseCLRInt64ZhCN(s.UserID)
		if err != nil {
			return err
		}
		c, err := pageConnection()
		if err != nil {
			return err
		}
		return c.UpdateReferenceUserInfoZone(ctx, site, user, target, flag, s.IP)
	}
	p.ActionUserDo = f.bindReferenceUserInfoAction(ctx, frame, p.ShowTip)
	return p
}

// Reuse the prepared viewer without running the UserInfo visitor lifecycle.
func (f LegacyFlow) bindReferenceUserInfoAction(ctx context.Context, frame *wapReferenceUserInfoFrame, tip func(legacy.Text, legacy.Text) error) func(int32) error {
	s := frame.page
	ids := func() (int64, int64, error) {
		site, err := legacy.ParseCLRInt64ZhCN(s.SiteID)
		if err != nil {
			return 0, 0, err
		}
		user, err := legacy.ParseCLRInt64ZhCN(s.UserID)
		return site, user, err
	}
	return func(action int32) error {
		return auth.RunWAPReferenceUserInfoAction(s, frame.viewer, action, auth.WAPReferenceUserInfoActionSteps{
			Now: func() (legacy.CLRDateTimeValue, error) {
				now, err := f.referenceUserInfoNow()
				if err != nil {
					return legacy.CLRDateTimeValue{}, err
				}
				return legacy.CLRBusinessDateTime(now, 2)
			},
			Progress: func(action int32) error {
				site, user, err := ids()
				if err != nil {
					return err
				}
				c, err := f.referenceUserInfoConnection()
				if err != nil {
					return err
				}
				return c.UpdateReferenceUserInfoAction(ctx, site, user, action)
			},
			Count: func() (int64, error) {
				site, user, err := ids()
				if err != nil {
					return 0, err
				}
				c, err := f.referenceUserInfoConnection()
				if err != nil {
					return 0, err
				}
				return c.ReferenceUserInfoActionCount(ctx, site, user)
			},
			Reward: func(money, expr legacy.Text) error {
				site, user, err := ids()
				if err != nil {
					return err
				}
				m, err := legacy.ParseCLRInt64ZhCN(money)
				if err != nil {
					return err
				}
				e, err := legacy.ParseCLRInt64ZhCN(expr)
				if err != nil {
					return err
				}
				c, err := f.referenceUserInfoConnection()
				if err != nil {
					return err
				}
				return c.RewardReferenceUserInfoActions(ctx, site, user, m, e)
			},
			BankLog: func(action, money, remark legacy.Text) error {
				action, err := referenceBookLeft(action, 10)
				if err != nil {
					return err
				}
				remark, err = referenceBookLeft(remark, 200)
				if err != nil {
					return err
				}
				site, user, err := ids()
				if err != nil {
					return err
				}
				c, err := f.referenceUserInfoConnection()
				if err != nil {
					return err
				}
				return c.SaveReferenceUserInfoBankLog(ctx, site, user, action, money, s.Nickname, remark, s.IP)
			},
			ShowTip: tip,
		})
	}
}
