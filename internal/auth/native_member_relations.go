package auth

import (
	"context"
	"errors"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrNativeMemberRelations = errors.New("native member relations dependency or owner admission unavailable")

// Only a real SIDTimeOut admission and its matching loaded row can mint an owner.
type NativeMemberRelationOwner struct {
	member     *NativeMemberIdentity
	site, user int64
}

func AdmitNativeMemberRelationOwner(member *NativeMemberIdentity, site *SiteInfo, user *UserInfo) (*NativeMemberRelationOwner, error) {
	if member == nil || site == nil || user == nil {
		return nil, ErrNativeMemberRelations
	}
	record := member.Record()
	if record.SiteID <= 0 || record.UserID <= 0 || record.LockUser == 1 || site.UserID != record.SiteID ||
		user.SiteID != record.SiteID || user.UserID != record.UserID || user.LockUser == 1 ||
		!slices.Equal(record.SIDTimeOut, legacy.TextFromString(user.SIDTimeOut)) ||
		!slices.Equal(record.Password, legacy.TextFromString(user.Password)) ||
		!slices.Equal(record.ManagerLevel, legacy.TextFromString(user.ManagerLevel)) {
		return nil, ErrNativeMemberRelations
	}
	return &NativeMemberRelationOwner{member: member, site: record.SiteID, user: record.UserID}, nil
}

func (o *NativeMemberRelationOwner) IDs() (int64, int64, error) {
	if o == nil || o.member == nil || o.site <= 0 || o.user <= 0 {
		return 0, 0, ErrNativeMemberRelations
	}
	record := o.member.Record()
	if record.SiteID != o.site || record.UserID != o.user || record.LockUser == 1 {
		return 0, 0, ErrNativeMemberRelations
	}
	return o.site, o.user, nil
}

func (o *NativeMemberRelationOwner) Owns(site, user int64) bool {
	s, u, err := o.IDs()
	return err == nil && site == s && user == u
}

type NativeMemberFriendAddSteps struct {
	Lookup     func(legacy.Text) (legacy.Text, bool, error)
	TodayCount func() (int64, error)
	Locked     func() (int64, error)
	Exists     func(int64, int64) (bool, error)
	Insert     func(int64, legacy.Text, int64) error
	Notify     func(int64, legacy.Text, legacy.Text) error
	Action6    func() error
	Now        func() (legacy.CLRDateTimeValue, error)
	GetLang    func(legacy.Text) (legacy.Text, error)
}

type NativeMemberFriendAddResult struct {
	Info                               string
	Inserted, Notified, ActionReturned bool
	Target, Kind                       int64
}

// Latest ZIP: lookup -> today's kind-0 count -> count > configured limit ->
// self -> lock -> existence -> INSERT -> optional notification -> action 6.
// Session/CSRF and write receipts belong to the native caller, not this leaf.
func RunNativeMemberFriendAdd(ctx context.Context, owner *NativeMemberRelationOwner, target, kind, limit, nickname legacy.Text, p NativeMemberFriendAddSteps) (out NativeMemberFriendAddResult, err error) {
	_, _, err = owner.IDs()
	if err != nil || ctx == nil || p.Lookup == nil || p.TodayCount == nil || p.Locked == nil || p.Exists == nil ||
		p.Insert == nil || p.Notify == nil || p.Action6 == nil || p.Now == nil || p.GetLang == nil {
		return out, ErrNativeMemberRelations
	}
	if err := ctx.Err(); err != nil {
		return out, err
	}
	nick, found, err := p.Lookup(target)
	if err != nil {
		return out, err
	}
	numeric, err := NativeMemberRelationsIsNumeric(limit)
	if err != nil {
		return out, err
	}
	if !numeric {
		limit = legacy.TextFromString("10")
	}
	count, err := p.TodayCount()
	if err != nil {
		return out, err
	}
	// Short-circuit null target before parsing a numeric-looking bad config.
	if !found {
		out.Info = "NOTUSER"
		return out, nil
	}
	maximum, err := legacy.ParseCLRInt64ZhCN(limit)
	if err != nil {
		return out, err
	}
	if count > maximum {
		out.Info = "MAX"
		return out, nil
	}
	// PageWap preserves principal text (for example 01001); do not silently
	// replace its literal self comparison with numeric normalization.
	if slices.Equal(target, owner.member.PasswordIdentity().UserIDText) {
		out.Info = "MY"
		return out, nil
	}
	locked, err := p.Locked()
	if err != nil {
		return out, err
	}
	if locked > -1 {
		out.Info = "LOCK"
		return out, nil
	}
	out.Target, err = legacy.ParseCLRInt64ZhCN(target)
	if err != nil {
		return out, err
	}
	out.Kind, err = legacy.ParseCLRInt64ZhCN(kind)
	if err != nil {
		return out, err
	}
	exists, err := p.Exists(out.Target, out.Kind)
	if err != nil {
		return out, err
	}
	if exists {
		out.Info = "HASEXIST"
		return out, nil
	}
	if err := p.Insert(out.Target, nick, out.Kind); err != nil {
		return out, err
	}
	out.Inserted = true
	if !slices.Equal(kind, legacy.TextFromString("1")) {
		title := legacy.Text{}
		switch kind.String() {
		case "0":
			title = legacy.TextFromString("TA\u7684\u597d\u53cb|TA\u7684\u597d\u53cb|his friend")
		case "2":
			title = legacy.TextFromString("TA\u7684\u8ffd\u6c42|TA\u7684\u8ffd\u6c42|his love")
		}
		prefix, err := p.GetLang(legacy.TextFromString("\u5c06\u4f60\u52a0\u5165|\u5c06\u4f60\u52a0\u5165|to"))
		if err != nil {
			return out, err
		}
		title, err = p.GetLang(title)
		if err != nil {
			return out, err
		}
		subject := append(append(slices.Clone(nickname), prefix...), title...)
		caption, err := p.GetLang(legacy.TextFromString("\u64cd\u4f5c\u65f6\u95f4|\u64cd\u4f5c\u65f6\u95f4|Operation Time"))
		if err != nil {
			return out, err
		}
		now, err := p.Now()
		if err != nil {
			return out, err
		}
		date, err := legacy.FormatCLRVisitGeneralDateZhCN(now)
		if err != nil {
			return out, err
		}
		content := append(append(caption, ':'), date...)
		if err := p.Notify(out.Target, subject, content); err != nil {
			return out, err
		}
		out.Notified = true
	}
	out.Info = "OK"
	if err := p.Action6(); err != nil {
		return out, err
	}
	out.ActionReturned = true
	return out, nil
}
