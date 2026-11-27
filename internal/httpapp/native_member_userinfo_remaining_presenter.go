package httpapp

import (
	"context"
	"slices"
	"strconv"

	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

// The old presenter remains available for its historical v1 contract. This
// adapter consumes the completed source projection once for the reviewed UI.
type NativeMemberUserInfoRemainingPresenter struct {
	NativeMemberUserInfoPresenter
}

var _ NativeMemberUserInfoPresentationProvider = NativeMemberUserInfoRemainingPresenter{}

func (p NativeMemberUserInfoRemainingPresenter) PresentNativeMemberUserInfo(ctx context.Context, input NativeMemberUserInfoPresentationInput) (*frontend.MemberUserInfoData, bool, error) {
	projection, err := p.Produce(ctx, input)
	if err != nil {
		return nil, false, err
	}
	data := projection.Data
	data.Profile.LevelContent = &projection.LevelContent
	data.Profile.RankContent = &projection.RankContent
	data.Profile.IdentityContent = &projection.IdentityContent
	data.SuppressNilGuestbookPlaceholder = projection.SuppressNilGuestbookPlaceholder
	for _, slot := range projection.PendingSlots {
		data.PendingSlots = append(data.PendingSlots, frontend.MemberUserInfoPendingSlot{Key: slot.Key, Reason: slot.Reason})
		if slot.Key == "guestbook-form" && data.GuestbookForm == nil {
			if data.GuestbookFormPendingReason != "" {
				data.GuestbookFormPendingReason += "; "
			}
			data.GuestbookFormPendingReason += slot.Reason
		}
	}
	return &data, false, nil
}

func nativeMemberUserInfoAdmission(viewer, target int64, viewerText, targetText legacy.Text) *frontend.MemberUserInfoAdmission {
	self := slices.Equal(viewerText, targetText)
	return &frontend.MemberUserInfoAdmission{
		ViewerUserID: strconv.FormatInt(viewer, 10), TargetUserID: strconv.FormatInt(target, 10),
		ViewerUserIDText: viewerText.String(), TargetUserIDText: targetText.String(),
		SourceSelf: &self, PageFlowCompleted: true,
	}
}
