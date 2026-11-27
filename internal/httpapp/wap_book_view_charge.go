package httpapp

import (
	"context"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// Bind only reached leaves. No generic update adapter may execute a partial
// purchase before the complete original command family has been verified.
func (f LegacyFlow) bindBookViewCharge(ctx context.Context, s *auth.WAPBookViewState, bbs any, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, body auth.WAPBookViewBodySteps, p auth.WAPBookViewChargeSteps) auth.WAPBookViewChargeSteps {
	p.BBS = bbs
	if p.BookText == nil {
		p.BookText = body.BookText
	}
	if p.BookNumber == nil {
		p.BookNumber = body.BookNumber
	}
	if p.ClassText == nil {
		p.ClassText = body.ClassText
	}
	if p.IndexOf == nil {
		p.IndexOf = body.IndexOf
	}
	if p.RequestValue == nil {
		p.RequestValue = body.RequestValue
	}
	if p.FcountFlag == nil {
		p.FcountFlag = body.FcountFlag
	}
	if p.Observe == nil {
		p.Observe = body.Observe
	}
	if p.AdminPassword == nil {
		p.AdminPassword = f.bookViewAdminPassword(ctx, s, h, base, body)
	}
	if p.CheckManagerLvl == nil {
		culture := auth.NewWAPCultureSteps(f.Culture)
		managerSteps := auth.WAPInputManagerSteps{
			IndexOf: culture.IndexOf, Lower: legacy.CLRLowerZhCN, StartsWith: culture.StartsWith,
			RequestURL: func() (legacy.Text, error) {
				if h == nil {
					return nil, wapHomepageHTTPPending("Book_View charge manager URL")
				}
				return h.ServerVariable(legacy.TextFromString("URL"))
			},
		}
		p.CheckManagerLvl = func(allow, admin legacy.Text) (bool, error) {
			if s == nil {
				return false, legacy.ErrCLRNullString
			}
			manager := auth.WAPInputManagerFromState(s.WAPLoadBodyState, managerSteps)
			return auth.CheckWAPInputManager(allow, admin, manager)
		}
	}
	access := f.WAPCache.BBSAccessSteps(ctx)
	access.IndexOf = p.IndexOf
	access.Config = func(name legacy.Text) (legacy.Text, error) {
		if f.WAPSettings == nil {
			return nil, fmt.Errorf("%w: Book_View access settings", auth.ErrWAPBBSAccessPending)
		}
		return f.WAPSettings.GetAppString(name)
	}
	if p.AllowUA == nil {
		p.AllowUA = func(value legacy.Text) (bool, error) { return auth.IsWAPBBSAllowUA(value, access) }
	}
	if p.AllowIP == nil {
		p.AllowIP = func(value legacy.Text) (bool, error) { return auth.IsWAPBBSAllowIP(value, access) }
	}
	if p.HasReply == nil {
		p.HasReply = func(site, user, id legacy.Text) (bool, error) {
			return auth.IsWAPBBSHasReply(site, user, id, access)
		}
	}
	if p.ToWML == nil {
		p.ToWML = f.wapRendering(ctx).Convert
	}
	cache := body.Navigation.ReplyCache
	if cache.Observe == nil {
		cache.Observe = p.Observe
	}
	if cache.AfterOperation == nil {
		cache.AfterOperation = p.AfterOperation
	}
	if cache.AfterStore == nil {
		cache.AfterStore = p.AfterStore
	}
	cache = f.bindBookViewFaces(body, base, cache)
	cache = f.WAPCache.BindBookViewReplyCache(cache)
	replies := body.Navigation.ReplyList
	if replies.BookNumber == nil {
		replies.BookNumber = body.BookNumber
	}
	if replies.FaceGetter == nil {
		replies.FaceGetter = cache.FaceGetter
	}
	if replies.Observe == nil {
		replies.Observe = cache.Observe
	}
	if replies.AfterOperation == nil {
		replies.AfterOperation = cache.AfterOperation
	}
	if replies.AfterStore == nil {
		replies.AfterStore = cache.AfterStore
	}
	replies = f.WAPCache.BindBookViewReplyList(replies)
	if cache.ReplyConstructor == nil {
		cache.ReplyConstructor = func(frame *auth.WAPBookViewState, user, ad, owner any, instance legacy.Text) error {
			if body.Navigation.LoadReplyList != nil {
				return body.Navigation.LoadReplyList(frame, user, ad, owner, replies)
			}
			return auth.LoadWAPBookViewReplyList(frame, user, ad, owner, replies)
		}
	}
	if p.PreNext == nil {
		p.PreNext = func(frame *auth.WAPBookViewState, user, ad, owner any, ver, lang, url, site, class, id, order legacy.Text) error {
			if body.Navigation.GetPreNextTitle == nil {
				return fmt.Errorf("%w: Book_View saved navigation adapter", auth.ErrWAPBBSPreNextPending)
			}
			title, err := body.Navigation.GetPreNextTitle(owner, ver, lang, url, site, class, id, order)
			if err != nil {
				return err
			}
			return auth.LoadWAPBookViewReplyCacheAfterPreNext(frame, user, ad, owner, title, cache)
		}
	}
	if p.CachePolicy == nil {
		p.CachePolicy = func(frame *auth.WAPBookViewState, user, ad any) error {
			return auth.LoadWAPBookViewReplyCache(frame, user, ad, bbs, cache)
		}
	}
	if p.Attachment == nil {
		attachment := f.WAPBLL.BindBookViewAttachment(ctx, auth.WAPBookViewAttachmentSteps{
			Intrinsics: p,
			Lower:      legacy.CLRLowerZhCN,
			Continue: func(frame *auth.WAPBookViewState, user, ad any) error {
				return auth.LoadWAPBookViewContentGate(frame, user, ad, p)
			},
		})
		p.Attachment = func(frame *auth.WAPBookViewState, user, ad any, _ legacy.Text) error {
			return auth.LoadWAPBookViewAttachment(frame, user, ad, attachment)
		}
	}
	return p
}
