package repository

import (
	"database/sql"
	"errors"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var (
	ErrNativeAdminUserAccessExpiryDependency  = errors.New("native user access expiry dependency is unavailable")
	ErrNativeAdminUserAccessExpiryDenied      = errors.New("native user access expiry authorization changed")
	ErrNativeAdminUserAccessExpiryConflict    = errors.New("native user access expiry snapshot changed")
	ErrNativeAdminUserAccessExpiryUnconfirmed = errors.New("native user access expiry write unconfirmed; do not retry")
)

// Raw storage is retained for CAS. The WEB DataBinder.ToString -> Parse seam
// supplies whole seconds to the helper, unlike MyFile's direct DateTime input.
type NativeAdminUserAccessExpirySnapshot struct {
	UserID, SiteID int64
	Identity       sql.NullString
	RawEndTime     sql.NullString
	HelperEndTime  *legacy.CLRDateTimeValue
}

func nativeAdminUserAccessExpiryCivil(raw sql.NullString) (*legacy.CLRDateTimeValue, error) {
	if !raw.Valid {
		return nil, nil
	}
	value := raw.String
	if len(value) != 19 && (len(value) < 21 || len(value) > 23) {
		return nil, legacy.ErrCLRFormat
	}
	for i, b := range []byte(value) {
		separator := map[int]byte{4: '-', 7: '-', 10: ' ', 13: ':', 16: ':', 19: '.'}
		if expected, ok := separator[i]; ok {
			if b != expected {
				return nil, legacy.ErrCLRFormat
			}
			continue
		}
		if b < '0' || b > '9' {
			return nil, legacy.ErrCLRFormat
		}
	}
	// Parse civil fields in UTC, without Shanghai DST-gap normalization. This
	// is not an instant or a conversion of database text to the host timezone.
	date, err := time.Parse("2006-01-02 15:04:05.999", value)
	if err != nil || date.Year() < 1 || date.Year() > 9999 {
		return nil, legacy.ErrCLRFormat
	}
	ticks := date.Unix()*10000000 + 621355968000000000 + int64(date.Nanosecond()/100)
	result := legacy.CLRDateTimeValue{Ticks: ticks - ticks%10000000}
	if err := result.Validate(); err != nil {
		return nil, err
	}
	return &result, nil
}

func nativeAdminUserAccessExpirySnapshot(user, site int64, identity, end sql.NullString) (NativeAdminUserAccessExpirySnapshot, error) {
	snapshot := NativeAdminUserAccessExpirySnapshot{UserID: user, SiteID: site, Identity: identity, RawEndTime: end}
	var err error
	snapshot.HelperEndTime, err = nativeAdminUserAccessExpiryCivil(end)
	if err != nil {
		return NativeAdminUserAccessExpirySnapshot{}, err
	}
	return snapshot, snapshot.Validate()
}

func (s NativeAdminUserAccessExpirySnapshot) Validate() error {
	if s.UserID <= 0 || s.SiteID <= 0 {
		return ErrNativeAdminUserAccessExpiryDependency
	}
	if !s.Identity.Valid && s.Identity.String != "" || !s.RawEndTime.Valid && s.RawEndTime.String != "" {
		return ErrNativeAdminUserAccessExpiryDependency
	}
	if s.Identity.Valid {
		value, err := strconv.ParseInt(s.Identity.String, 10, 64)
		if err != nil || strconv.FormatInt(value, 10) != s.Identity.String {
			return ErrNativeAdminUserAccessExpiryDependency
		}
	}
	parsed, err := nativeAdminUserAccessExpiryCivil(s.RawEndTime)
	if err != nil {
		return err
	}
	if (parsed == nil) != (s.HelperEndTime == nil) || parsed != nil && *parsed != *s.HelperEndTime {
		return ErrNativeAdminUserAccessExpiryConflict
	}
	return nil
}

func (s NativeAdminUserAccessExpirySnapshot) Clone() NativeAdminUserAccessExpirySnapshot {
	if s.HelperEndTime != nil {
		end := *s.HelperEndTime
		s.HelperEndTime = &end
	}
	return s
}

type NativeAdminUserAccessExpiryPlan struct {
	Snapshot                 NativeAdminUserAccessExpirySnapshot
	Text                     string
	Unlimited, RequiresClear bool
	RoundedDays              int64
}

// Latest four-argument showIDEndTime rules only. Its required clear effect is
// executed by the installed command service before publishing this text.
func PlanNativeAdminUserAccessExpiry(snapshot NativeAdminUserAccessExpirySnapshot, now func() (legacy.CLRDateTimeValue, error)) (NativeAdminUserAccessExpiryPlan, error) {
	plan := NativeAdminUserAccessExpiryPlan{Snapshot: snapshot.Clone()}
	if err := snapshot.Validate(); err != nil {
		return plan, err
	}
	if snapshot.SiteID == snapshot.UserID || snapshot.HelperEndTime == nil || snapshot.HelperEndTime.Ticks == 0 {
		plan.Unlimited, plan.Text = true, "\u6709\u6548\u671f\u81f3:\u65e0\u671f\u9650"
		return plan, nil
	}
	date, err := legacy.FormatCLRMembershipDateZhCN(legacy.TextFromString("{0:yyyy-MM-dd}"), *snapshot.HelperEndTime)
	if err != nil {
		return plan, err
	}
	if now == nil {
		return plan, ErrNativeAdminUserAccessExpiryDependency
	}
	current, err := now()
	if err != nil {
		return plan, err
	}
	ticks, err := legacy.CLRDateTimeSubtract(*snapshot.HelperEndTime, current)
	if err != nil {
		return plan, err
	}
	fixed, err := legacy.FormatCLRMembershipDoubleZhCN(legacy.CLRTimeSpanTotalDays(ticks), legacy.TextFromString("f0"))
	if err != nil {
		return plan, err
	}
	plan.RoundedDays, err = legacy.ParseCLRMembershipInt64ZhCN(fixed)
	if err != nil {
		return plan, err
	}
	plan.RequiresClear = plan.RoundedDays < 1
	label := " \u8fd8\u6709:"
	if plan.RequiresClear {
		label = " \u5df2\u8fc7:"
	}
	plan.Text = "\u6709\u6548\u671f\u81f3:" + date.String() + label + strconv.FormatInt(plan.RoundedDays, 10) + "\u5929"
	return plan, nil
}
