package httpapp

import (
	"context"
	"net/http"
	"slices"
	"sync/atomic"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

type NativeMemberLoginVisitPreparer interface {
	PrepareNativeMemberLoginVisit(context.Context, NativeMemberLoginVisit) (NativeMemberLoginVisit, error)
}

type nativeMemberLoginPreparedVisit struct {
	owner *NativeMemberLoginVisitsAdapter
	frame NativeMemberVisitFrame
	used  atomic.Bool
}

// Bind the complete executor and shared Application, never an online-only
// substitute. The sealed input is single-use even after partial execution.
type NativeMemberLoginVisitsAdapter struct {
	executor    *NativeMemberVisitExecutor
	application *auth.WAPApplicationState
}

var _ NativeMemberLoginVisits = (*NativeMemberLoginVisitsAdapter)(nil)
var _ NativeMemberLoginVisitPreparer = (*NativeMemberLoginVisitsAdapter)(nil)

func NewNativeMemberLoginVisitsAdapter(executor *NativeMemberVisitExecutor, application *auth.WAPApplicationState) (*NativeMemberLoginVisitsAdapter, error) {
	a := &NativeMemberLoginVisitsAdapter{executor: executor, application: application}
	if err := a.preflightDependencies(); err != nil {
		return nil, err
	}
	return a, nil
}

func (a *NativeMemberLoginVisitsAdapter) preflightDependencies() error {
	if a == nil || a.executor == nil || a.application == nil {
		return ErrNativeMemberVisitUnavailable
	}
	s := a.executor
	if s.binding.ServerUUID == "" || s.binding.Schema == "" || s.binding.Actor == "" ||
		nativeMemberLoginMissing(s.count) || nativeMemberLoginMissing(s.online) || s.now == nil {
		return ErrNativeMemberVisitUnavailable
	}
	// Check immutable production configuration without opening connections or
	// changing state. Live SQL scope/metadata guards remain in the repositories.
	if count, ok := s.count.(*NativeMemberCountService); ok {
		if count == nil || count.binding != s.binding || nativeMemberLoginMissing(count.store) || count.now == nil ||
			count.matching.IndexOf == nil || count.matching.StartsWith == nil {
			return ErrNativeMemberVisitUnavailable
		}
		switch store := count.store.(type) {
		case repository.NativeMemberCountRepository:
			if store.DB == nil || store.Timeout <= 0 || !nativeMemberLoginStorageBinding(s.binding, store.Binding) {
				return ErrNativeMemberVisitUnavailable
			}
		case *repository.NativeMemberCountRepository:
			if store == nil || store.DB == nil || store.Timeout <= 0 || !nativeMemberLoginStorageBinding(s.binding, store.Binding) {
				return ErrNativeMemberVisitUnavailable
			}
		}
	}
	switch online := s.online.(type) {
	case NativeMemberOnlineAdapter:
		if online.Storage.DB == nil || online.Storage.Timeout <= 0 || !nativeMemberLoginStorageBinding(s.binding, online.Storage.Binding) {
			return ErrNativeMemberVisitUnavailable
		}
	case *NativeMemberOnlineAdapter:
		if online == nil || online.Storage.DB == nil || online.Storage.Timeout <= 0 || !nativeMemberLoginStorageBinding(s.binding, online.Storage.Binding) {
			return ErrNativeMemberVisitUnavailable
		}
	}
	return nil
}

func nativeMemberLoginStorageBinding(binding NativeMemberVisitBinding, actual repository.NativeMemberOnlineVisitBinding) bool {
	return binding.ServerUUID == actual.ServerUUID && binding.Schema == actual.Schema && binding.Actor == actual.Actor
}

func (a *NativeMemberLoginVisitsAdapter) PrepareNativeMemberLoginVisit(ctx context.Context, visit NativeMemberLoginVisit) (NativeMemberLoginVisit, error) {
	if ctx == nil {
		return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
	}
	if err := ctx.Err(); err != nil {
		return NativeMemberLoginVisit{}, err
	}
	if err := a.preflightDependencies(); err != nil {
		return NativeMemberLoginVisit{}, err
	}
	if visit.Frame == nil {
		return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
	}
	frame := nativeMemberLoginCloneFrame(*visit.Frame)
	class, classErr := legacy.ParseCLRInt64ZhCN(visit.ClassID)
	site, siteErr := legacy.ParseCLRInt64ZhCN(frame.SiteText)
	if classErr != nil || siteErr != nil || site != frame.SiteID || frame.SiteID != visit.Key.SiteID ||
		frame.UserID != visit.Key.UserID || frame.ClassID != class || frame.SiteID <= 0 || frame.UserID < 0 || class < 0 ||
		frame.Session == nil || frame.Application != a.application || !nativeMemberLoginSessionPresent(frame.Session) ||
		!slices.Equal(frame.ClassText, visit.ClassID) || !slices.Equal(frame.IP, legacy.TextFromString(visit.Key.IP)) ||
		!slices.Equal(frame.Owner, visit.Owner) || !slices.Equal(frame.Nickname, visit.Nickname) || !slices.Equal(frame.Rule, visit.Rule) ||
		!slices.Equal(frame.Action, visit.Action) || !slices.Equal(frame.Referer, visit.Referer) || !slices.Equal(frame.UA, legacy.TextFromString(visit.UserAgent)) {
		return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
	}
	for _, value := range []legacy.Text{frame.SiteText, frame.ClassText, frame.Owner, frame.Nickname, frame.Rule, frame.Action,
		frame.URL, frame.Referer, frame.Host, frame.UA, frame.IP, frame.GUID, frame.City, frame.ClassName, frame.Title,
		frame.FilteredQR, frame.PageClose, frame.PageDetail, frame.CloseLogInfo} {
		if value == nil || !slices.Equal(value, legacy.TextFromString(value.String())) {
			return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
		}
	}
	for _, optional := range []legacy.Text{frame.QueryK, frame.CallingLine} {
		if optional != nil && !slices.Equal(optional, legacy.TextFromString(optional.String())) {
			return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
		}
	}
	if len(frame.URL) == 0 || len(frame.Host) == 0 || len(frame.IP) == 0 || len(frame.IP) > 200 || len(frame.Owner) > 50 || len(frame.Nickname) > 50 {
		return NativeMemberLoginVisit{}, ErrNativeMemberVisitUnavailable
	}
	visit.ClassID, visit.Owner, visit.Nickname = slices.Clone(visit.ClassID), slices.Clone(visit.Owner), slices.Clone(visit.Nickname)
	visit.Rule, visit.Action, visit.Referer = slices.Clone(visit.Rule), slices.Clone(visit.Action), slices.Clone(visit.Referer)
	visit.Frame = nil
	visit.prepared = &nativeMemberLoginPreparedVisit{owner: a, frame: frame}
	return visit, nil
}

func (a *NativeMemberLoginVisitsAdapter) RecordNativeMemberLoginVisit(ctx context.Context, visit NativeMemberLoginVisit) (bool, error) {
	if a == nil || visit.prepared == nil || visit.prepared.owner != a {
		return false, ErrNativeMemberVisitUnavailable
	}
	if !visit.prepared.used.CompareAndSwap(false, true) {
		return false, &NativeMemberVisitError{Stage: "single-use login Visit", RetryForbidden: true, Cause: ErrNativeMemberVisitUnconfirmed}
	}
	result, err := a.executor.ExecuteVisit(ctx, nativeMemberLoginCloneFrame(visit.prepared.frame))
	if err != nil {
		return false, err
	}
	if !nativeMemberVisitReturned(result, visit.prepared.frame.PageClose.String() != "1") {
		return false, ErrNativeMemberVisitUnconfirmed
	}
	return true, nil
}

func nativeMemberLoginSessionPresent(session *ASPNETSession) bool {
	if session == nil || session.store == nil {
		return false
	}
	session.store.mu.Lock()
	defer session.store.mu.Unlock()
	entry := session.store.entries[session.id]
	return entry != nil && entry == session.entry
}

// This uses the actual request authority, not caller-supplied proxy headers.
func NativeMemberVisitRequestURL(r *http.Request) (legacy.Text, error) {
	if r == nil || r.URL == nil || r.Host == "" {
		return nil, ErrNativeMemberVisitUnavailable
	}
	u := *r.URL
	u.Scheme = "http"
	if r.TLS != nil {
		u.Scheme = "https"
	}
	u.Host, u.User, u.Fragment, u.RawFragment = r.Host, nil, "", ""
	u.ForceQuery = true
	return legacy.TextFromString(u.String()).Replace("'", "\u2019"), nil
}

func nativeMemberLoginRequestFrame(page NativeMemberLoginPage, r *http.Request, session *ASPNETSession) (*NativeMemberVisitFrame, error) {
	if page.VisitFrame == nil || session == nil || page.VisitFrame.Session != nil && page.VisitFrame.Session != session {
		return nil, ErrNativeMemberVisitUnavailable
	}
	frame := nativeMemberLoginCloneFrame(*page.VisitFrame)
	requestURL, err := NativeMemberVisitRequestURL(r)
	if err != nil || !slices.Equal(frame.SiteText, page.SiteText) || !slices.Equal(frame.URL, requestURL) ||
		!slices.Equal(frame.Host, legacy.TextFromString(r.Host)) || !slices.Equal(frame.UA, legacy.TextFromString(r.UserAgent())) ||
		!slices.Equal(frame.Referer, legacy.TextFromString(r.Referer())) {
		return nil, ErrNativeMemberVisitUnavailable
	}
	frame.Session = session
	return &frame, nil
}

func nativeMemberLoginCloneFrame(frame NativeMemberVisitFrame) NativeMemberVisitFrame {
	for _, field := range []*legacy.Text{&frame.SiteText, &frame.ClassText, &frame.Owner, &frame.Nickname, &frame.Rule, &frame.Action,
		&frame.URL, &frame.Referer, &frame.Host, &frame.UA, &frame.IP, &frame.GUID, &frame.City, &frame.ClassName, &frame.Title,
		&frame.QueryK, &frame.FilteredQR, &frame.CallingLine, &frame.PageClose, &frame.PageDetail, &frame.CloseLogInfo} {
		*field = slices.Clone(*field)
	}
	return frame
}
