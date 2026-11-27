package httpapp

import (
	"errors"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f LegacyFlow) referenceBookRewrite() (legacy.Text, error) {
	if err := f.WAPReferenceChrome.ensure(f); err != nil {
		return nil, err
	}
	return f.WAPReferenceChrome.rewriteText()
}

func (f LegacyFlow) bindReferenceBookNavigation(p auth.WAPBookViewPageSteps) auth.WAPBookViewPageSteps {
	if p.Business.Content.PrepareContent == nil {
		p.Business.Content.PrepareContent = auth.PrepareWAPReferenceBookViewContent
	}
	if p.Business.Content.PageLink == nil {
		p.Business.Content.PageLink = auth.WAPReferenceGetPageContentLink
	}
	if p.Business.Charge.ReplyDeniedMessage == nil {
		p.Business.Charge.ReplyDeniedMessage = auth.WAPReferenceReplyDeniedMessage
	}
	prior := p.Business.IsPending
	p.Business.IsPending = func(err error) bool {
		return errors.Is(err, auth.ErrWAPReferenceChromePending) || prior != nil && prior(err)
	}
	if p.SetListPage == nil {
		p.SetListPage = auth.SetWAPReferenceBookViewListPage
	}
	if p.Pagination == nil {
		p.Pagination = auth.PrepareWAPReferenceBookViewPagination
	}
	if p.Business.TitleAuthor.PrepareURL == nil {
		p.Business.TitleAuthor.PrepareURL = func(s *auth.WAPBookViewState, steps auth.WAPBookViewTitleAuthorSteps) error {
			return auth.PrepareWAPReferenceBookViewURL(s, steps, f.referenceBookRewrite)
		}
	}
	if p.Business.Content.BuildPageLink == nil {
		p.Business.Content.BuildPageLink = func(s *auth.WAPBookViewState, steps auth.WAPBookViewContentSteps) (legacy.Text, error) {
			return auth.BuildWAPReferenceBookViewPageLink(s, steps, f.referenceBookRewrite)
		}
	}
	if p.Business.Navigation.GetPreNextTitle == nil {
		p.Business.Navigation.GetPreNextTitle = func(owner any, ver, lang, url, site, class, id, order legacy.Text) (*legacy.Text, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			b, ok := owner.(*repository.WAPBBSListBLL)
			if !ok {
				return nil, auth.ErrWAPBBSPreNextPending
			}
			value, err := b.GetReferencePreNextTitle(ver, lang, url, site, class, id, order, f.referenceBookRewrite)
			if err != nil {
				return nil, err
			}
			return &value, nil
		}
	}
	return p
}
