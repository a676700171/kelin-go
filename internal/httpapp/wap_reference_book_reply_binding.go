package httpapp

import (
	"context"
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// These bindings are lazy. Neither wiring nor rendering can perform a second
// Page_Load, Book_View increment, or content conversion per reply row.
func (f LegacyFlow) bindReferenceBookReplyShowClass(ctx context.Context, s *auth.WAPReferenceBookReplyState, h *WAPHomepageHTTP, base auth.WAPHomepageSteps, p auth.WAPReferenceBookReplyShowClassSteps) auth.WAPReferenceBookReplyShowClassSteps {
	p = f.WAPCache.BindReferenceBookReplyShowClass(p)
	if p.RequestValue == nil {
		p.RequestValue = h.RequestValue
	}
	if p.SiteNumber == nil {
		p.SiteNumber = base.Body.User.UserNumber
	}
	if p.SiteText == nil {
		p.SiteText = base.Body.User.UserText
	}
	if p.NewRandom == nil {
		p.NewRandom = f.newWAPRandom
	}
	if p.NewReply == nil {
		p.NewReply = func(instance legacy.Text) (any, error) { return f.WAPBLL.NewBBSReplyBLL(ctx, instance) }
	}
	reply := func(owner any) (*repository.WAPBBSReplyBLL, error) {
		if owner == nil {
			return nil, legacy.ErrCLRNullString
		}
		b, ok := owner.(*repository.WAPBBSReplyBLL)
		if !ok || b == nil {
			return nil, auth.ErrWAPBookReplyPending
		}
		return b, nil
	}
	if p.GetListVo == nil {
		p.GetListVo = func(owner any, size, page int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSReplyList, error) {
			b, err := reply(owner)
			if err != nil {
				return nil, err
			}
			return b.GetReferenceListVo(size, page, where, fields, order, total, direction)
		}
	}
	if p.GetListTopVo == nil {
		p.GetListTopVo = func(owner any, where legacy.Text, direction int32) (*auth.WAPBBSReplyList, error) {
			b, err := reply(owner)
			if err != nil {
				return nil, err
			}
			return b.GetReferenceListTopVo(where, direction)
		}
	}
	if p.GetListCount == nil {
		p.GetListCount = func(owner any, where legacy.Text) (int32, error) {
			b, err := reply(owner)
			if err != nil {
				return 0, err
			}
			return b.GetReferenceListCount(where)
		}
	}
	if p.GetUsers == nil {
		p.GetUsers = func(site legacy.Text, ids []int64) ([]*auth.WAPUserModel, error) {
			if s == nil || s.Page == nil || s.Page.WAPLoadBodyState == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := s.Page.BLL.(*repository.WAPUserBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPBookReplyPending
			}
			return b.GetReferenceBookReplyUsers(ctx, site, ids)
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	if p.PageLink == nil {
		p.PageLink = func(ver, lang legacy.Text, total, size, page int64, url, style legacy.Text) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			if f.WAPSettings == nil {
				return nil, auth.ErrWAPLayoutPaginationPending
			}
			return auth.RenderWAPLayoutPagination(auth.WAPLayoutPaginationInput{Version: ver, Language: lang, Total: total, PageSize: size, CurrentPage: page, URL: url, Style: style}, auth.WAPLayoutPaginationSteps{AppString: f.WAPSettings.GetAppString, IndexOf: culture.IndexOf})
		}
	}
	if p.ArrayPart == nil {
		p.ArrayPart = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return auth.BasePageArrayPart(value, delimiter, index), nil
		}
	}
	if p.SiteDefault == nil {
		p.SiteDefault = func(value legacy.Text, index int32) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, index), nil
		}
	}
	prior := p.IsPending
	p.IsPending = func(err error) bool {
		return errors.Is(err, ErrWAPHomepageResponseEnded) || errors.Is(err, repository.ErrWAPBBSReplyStoragePending) || errors.Is(err, repository.ErrWAPBBSListStoragePending) || errors.Is(err, auth.ErrWAPBootstrapPending) || errors.Is(err, auth.ErrWAPBBSAccessPending) || prior != nil && prior(err)
	}
	return p
}

func (f LegacyFlow) bindReferenceBookReplyPage(ctx context.Context, s *auth.WAPReferenceBookReplyState, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps, p auth.WAPReferenceBookReplyPageSteps) auth.WAPReferenceBookReplyPageSteps {
	if p.GetModel == nil {
		p.GetModel = func(owner any, id int64) (*auth.WAPBBSModel, error) {
			b, ok := owner.(*repository.WAPBBSListBLL)
			if !ok || b == nil {
				return nil, auth.ErrWAPBookReplyPending
			}
			book, err := b.GetReferenceModel(id)
			if err != nil || book == nil {
				return nil, err
			}
			return book.Model, nil
		}
	}
	// Bind shared request/config leaves, not the retained ShowClass lifecycle.
	p.WAPBookReplyPageSteps = f.bindBookReplyPage(ctx, h, base, p.WAPBookReplyPageSteps)
	if p.GetShowImg == nil {
		p.GetShowImg = func(title, size, module legacy.Text) (legacy.Text, error) {
			return auth.ShowWAPTitleImage(title, size, module, auth.NewWAPCultureSteps(f.Culture).IndexOf, legacy.CLRLowerZhCN)
		}
	}
	if p.CheckManager == nil {
		p.CheckManager = func(allow, admin legacy.Text) (bool, error) {
			if s == nil || s.Page == nil {
				return false, legacy.ErrCLRNullString
			}
			return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.Page.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: auth.NewWAPCultureSteps(f.Culture).IndexOf}))
		}
	}
	// Server.Transfer has no qualified HTTP adapter yet. Keep that uncommon
	// cross-module branch explicit rather than silently converting it to 302.
	if p.End == nil {
		p.End = h.End
	}
	if p.ShowReferenceClass == nil {
		show := f.bindReferenceBookReplyShowClass(ctx, s, h, base, auth.WAPReferenceBookReplyShowClassSteps{})
		p.ShowReferenceClass = func(current *auth.WAPReferenceBookReplyState) error {
			if current != s {
				return auth.ErrWAPBookReplyPending
			}
			return auth.LoadWAPReferenceBookReplyShowClass(current, show)
		}
	}
	if p.AddReference == nil && bookReplyNormalFlowVerified {
		show := func(page *auth.WAPBookReplyState) error {
			if s == nil || s.Page != page {
				return auth.ErrWAPBookReplyPending
			}
			return p.ShowReferenceClass(s)
		}
		add := f.bindBookReplyAdd(ctx, s.Page, h, base, session, auth.WAPBookReplyAddSteps{ShowClass: show})
		p.AddReference = func(current *auth.WAPReferenceBookReplyState) error {
			if current != s {
				return auth.ErrWAPBookReplyPending
			}
			return auth.LoadWAPReferenceBookReplySubmission(current.Page, f.bindReferenceBookReplySubmission(h, session, show, add))
		}
	}
	return p
}
