package httpapp

import (
	"context"
	"strconv"

	"kelin-go/internal/legacy"
)

// Gourl's SaveCount second argument is the already-loaded link record ID,
// not a member type flag. Actor and totals owner are source constants (0,wap).
// The latest SaveCount body does not consume its AppPath argument. No request
// path is accepted as a schema-migration capability for its repair catch.
type NativeLinkCountFrame struct {
	SiteID, LinkID, ClassID                int64
	URL, WelcomeURL, UA, IP, UserStartTime legacy.Text
	Host, Mobile, GUID, City, Title        legacy.Text
}

type NativeLinkCountExecutor interface {
	ExecuteNativeLinkCount(context.Context, NativeMemberVisitBinding, NativeLinkCountFrame) (NativeMemberVisitResult, error)
}

var _ NativeLinkCountExecutor = (*NativeMemberCountService)(nil)

// Call this on the SAME service instance as ExecuteNativeMemberCount so both
// domains share Count's process-static classification/IP state and lock. The
// incoming LinkID/ClassID must be from the captured GetLatestModel, not request
// UID or a second opportunistic model lookup. This method is not row admission.
func (s *NativeMemberCountService) ExecuteNativeLinkCount(ctx context.Context, binding NativeMemberVisitBinding, frame NativeLinkCountFrame) (NativeMemberVisitResult, error) {
	if frame.LinkID <= 0 || frame.ClassID < 0 {
		return NativeMemberVisitResult{Stage: "Count link type scope"}, ErrNativeMemberVisitUnavailable
	}
	return s.executeNativeCount(ctx, binding, NativeMemberCountFrame{
		SiteID: frame.SiteID, UserID: 0, OtherPageCount: 0,
		URL: nativeMemberVisitLeft(frame.URL, 300), WelcomeURL: nativeMemberVisitLeft(frame.WelcomeURL, 300), UA: nativeMemberVisitLeft(frame.UA, 100),
		IP: frame.IP, UserStartTime: frame.UserStartTime, Host: frame.Host,
		Owner: legacy.TextFromString("wap"), Mobile: frame.Mobile, GUID: frame.GUID,
		City: frame.City, ClassName: legacy.TextFromString(strconv.FormatInt(frame.ClassID, 10)), Title: frame.Title,
	}, frame.LinkID)
}
