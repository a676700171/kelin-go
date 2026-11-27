package httpapp

import (
	"context"
	"net/http"
	"slices"

	"kelin-go/internal/legacy"
)

// VisitFrame contains the incoming identity, not any account subsequently
// authenticated by the login handler. It never reopens the request body.
func (s NativeMemberPages) VisitFrame(ctx context.Context, r *http.Request, values legacy.RequestValues, session *ASPNETSession, page nativeMemberResolvedPage, action, title legacy.Text) (NativeMemberVisitFrame, error) {
	if ctx == nil || r == nil || r.URL == nil || session == nil || s.Application == nil || page.envelope.Site == nil || page.access != NativeMemberLoginAllowed || page.guid == nil || page.nickname == nil || action == nil {
		return NativeMemberVisitFrame{}, ErrNativeMemberPageSource
	}
	if err := ctx.Err(); err != nil {
		return NativeMemberVisitFrame{}, err
	}
	url, err := NativeMemberVisitRequestURL(r)
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	classID, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(page.context.ClassID))
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	qr, err := legacy.NativeMemberRequestValue(values, "_QR", page.filter)
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	close, err := s.setting("KL_VisiteCount_Close")
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	detail, err := s.setting("KL_VisiteCount_Detail")
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	log, err := s.setting("KL_CLOSE_LOG_INFO")
	if err != nil {
		return NativeMemberVisitFrame{}, err
	}
	userID := int64(0)
	if page.user != nil {
		userID = page.user.UserID
	}
	className := ""
	if page.class != nil {
		className = page.class.Name
	}
	var callingLine legacy.Text
	if header, found := r.Header[http.CanonicalHeaderKey("x-up-calling-line-id")]; found {
		callingLine = legacy.TextFromString("")
		if len(header) > 0 {
			callingLine = legacy.TextFromString(header[0])
		}
	}
	return NativeMemberVisitFrame{SiteID: page.envelope.Site.SiteID, UserID: userID, ClassID: classID,
		SiteText: legacy.TextFromString(page.context.SiteID), ClassText: legacy.TextFromString(page.context.ClassID),
		Owner: legacy.TextFromString(page.envelope.Site.Username), Nickname: slices.Clone(page.nickname), Rule: legacy.TextFromString(page.envelope.Site.LvlRegular), Action: slices.Clone(action),
		URL: url, Referer: legacy.TextFromString(r.Referer()), Host: legacy.TextFromString(r.Host), UA: legacy.TextFromString(r.UserAgent()), IP: legacy.TextFromString(page.ip),
		GUID: slices.Clone(page.guid), City: slices.Clone(page.city), ClassName: legacy.TextFromString(className), Title: slices.Clone(title),
		QueryK: slices.Clone(values.Query.Get("_K")), FilteredQR: qr, CallingLine: callingLine, PageClose: close, PageDetail: detail, CloseLogInfo: log, Session: session, Application: s.Application}, nil
}
