package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

// Latest is an explicit presentation capability. It does not load missing
// model columns, authorize an editor, or validate a submitted CSRF token.
type WAPLinkModifyLatestDisplay struct {
	CSRF            legacy.Text
	ImageEditorPath string
}

func ValidateWAPLinkModifyLatestDisplay(s *WAPLinkModifyState, p *WAPLinkModifyLatestDisplay) error {
	denied := func() error { return fmt.Errorf("%w: latest friend-link modify display", ErrWAPLinkPending) }
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil || s.Book == nil || p == nil || s.Ver.String() == "1" ||
		!wapNativePasswordPath(s.LinkPaths.AdminModify) || !wapNativePasswordPath(s.LinkPaths.AdminList) ||
		!wapNativePasswordPath(s.LinkPaths.Return) || !wapNativePasswordPath(p.ImageEditorPath) || len(p.CSRF) != 64 {
		return denied()
	}
	for _, c := range p.CSRF {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return denied()
		}
	}
	site, e1 := legacy.ParseCLRInt64ZhCN(s.SiteID)
	class, e2 := legacy.ParseCLRInt64ZhCN(s.ClassID)
	id, e3 := legacy.ParseCLRInt64ZhCN(s.ID)
	if e1 != nil || site <= 0 || e2 != nil || class <= 0 || e3 != nil || id <= 0 ||
		s.Book.ID != id || s.Book.UserID != site || s.Book.ClassID != class ||
		s.Book.Title == nil || s.Book.Author == nil || s.Book.Pub == nil || s.Book.Content == nil ||
		s.Book.Image == nil || s.Book.File == nil || s.Book.RedirectURL == nil {
		return denied()
	}
	return nil
}
