package httpapp

import (
	"context"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func (f LegacyFlow) bindReferenceBookViewRender(ctx context.Context, frame *wapReferenceBookViewFrame, h *WAPHomepageHTTP, session *ASPNETSession, base auth.WAPHomepageSteps, p render.WAPReferenceBookViewRenderSteps) (render.WAPReferenceBookViewRenderSteps, error) {
	if frame == nil || frame.Preparation == nil || frame.Preparation.Page == nil {
		return p, auth.ErrWAPBookViewPending
	}
	s := frame.Preparation.Page
	valid := func(current *auth.WAPBookViewState) error {
		if current != s || frame.Preparation == nil || frame.Preparation.Page != s {
			return auth.ErrWAPBookViewPending
		}
		return nil
	}
	transport := f.bindBookViewRender(ctx, s, h, base, render.WAPBookViewRenderSteps{Begin: p.Begin, Tail: p.Tail.Common})
	p.Begin, p.Tail.Common = transport.Begin, transport.Tail
	p.Actions.SynchronizeReplyToken = true
	common := func(value render.WAPBookViewUpperRenderSteps) render.WAPBookViewUpperRenderSteps {
		return f.bindBookViewRender(ctx, s, h, base, render.WAPBookViewRenderSteps{Upper: value}).Upper
	}
	p.Content.Common, p.Author.Common = common(p.Content.Common), common(p.Author.Common)
	p.Actions.Common, p.Replies.Common = common(p.Actions.Common), common(p.Replies.Common)
	if p.Content.MyGetMoney == nil {
		p.Content.MyGetMoney = func(book *auth.WAPBBSModel) (int64, error) {
			if err := valid(s); err != nil {
				return 0, err
			}
			return auth.ReadWAPReferenceBookMoney(frame.Book, book)
		}
	}
	if p.Author.SiteDefault == nil {
		p.Author.SiteDefault = func(value legacy.Text, index int) (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			return legacy.WAPSiteDefault(value, int32(index)), nil
		}
	}
	if p.Author.Left == nil {
		p.Author.Left = referenceBookLeft
	}
	if p.Author.IndexOf == nil {
		p.Author.IndexOf = func(value, needle legacy.Text) (int, error) {
			if value == nil {
				return 0, legacy.ErrCLRNullString
			}
			if !slices.Equal(needle, legacy.TextFromString("/")) {
				return 0, auth.ErrWAPBookViewPending
			}
			return slices.Index(value, uint16('/')), nil
		}
	}
	culture := auth.NewWAPCultureSteps(f.Culture)
	manager := func(allow, admin legacy.Text) (bool, error) {
		if err := valid(s); err != nil {
			return false, err
		}
		return auth.IsWAPCheckManagerLevel(allow, admin, auth.WAPInputManagerFromState(s.WAPLoadBodyState, auth.WAPInputManagerSteps{IndexOf: culture.IndexOf}))
	}
	if p.Actions.CheckManager == nil {
		p.Actions.CheckManager = manager
	}
	if p.Replies.CheckManager == nil {
		p.Replies.CheckManager = manager
	}
	if p.Actions.IsNeedSecret == nil {
		p.Actions.IsNeedSecret = func(current *auth.WAPBookViewState) (bool, error) {
			if err := valid(current); err != nil {
				return false, err
			}
			return frame.Preparation.IsNeedSecret, nil
		}
	}
	if p.Actions.ShowAjax == nil {
		p.Actions.ShowAjax = func(current *auth.WAPBookViewState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			return frame.Preparation.ShowAjax, nil
		}
	}
	if p.Actions.ReplyBeforeLogin == nil {
		p.Actions.ReplyBeforeLogin = func(current *auth.WAPBookViewState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			return frame.Preparation.ReplyBeforeLogin, nil
		}
	}
	if p.Actions.ReplyActionToken == nil {
		p.Actions.ReplyActionToken = func(current *auth.WAPBookViewState) (legacy.Text, error) {
			if err := valid(current); err != nil {
				return nil, err
			}
			return referenceBookReplyActionToken(current, session)
		}
	}
	if p.Replies.ReplyText == nil {
		p.Replies.ReplyText = auth.ReadWAPReferenceReplyText
	}
	if p.Tail.Rewrite == nil {
		p.Tail.Rewrite = func() (legacy.Text, error) {
			if err := f.WAPCache.Ensure(); err != nil {
				return nil, err
			}
			// AppSettings is an immutable startup snapshot; never assume rewrite=0.
			return f.WAPSettings.GetAppString(legacy.TextFromString("ISAPI_Rewrite3_Open"))
		}
	}
	p = f.bindReferenceBookProfile(s, func() ([]*auth.WAPUserModel, error) {
		if err := valid(s); err != nil {
			return nil, err
		}
		if frame.ReplyUsers == nil || frame.ReplyUsers.Page != s || !frame.ReplyUsers.Prepared {
			return nil, auth.ErrWAPBookViewPending
		}
		return frame.ReplyUsers.Users, nil
	}, p)
	return p, nil
}

// WapTool.left uses UTF-16 Substring without adding an ellipsis.
func referenceBookLeft(value legacy.Text, count int) (legacy.Text, error) {
	if value == nil {
		return legacy.Text{}, nil
	}
	if len(value) > count {
		if count < 0 {
			return nil, &render.WAPBookViewReplyRenderError{Kind: "System.ArgumentOutOfRangeException"}
		}
		return slices.Clone(value[:count]), nil
	}
	return value, nil
}
