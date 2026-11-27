package auth

import "kelin-go/internal/legacy"

type WAPReferenceReplyUsers struct {
	Page     *WAPBookViewState
	Users    []*WAPUserModel
	Prepared bool
}

type WAPReferenceReplyUserSteps struct {
	SiteDefault func(legacy.Text, int32) (legacy.Text, error)
	LoadUsers   func(any, legacy.Text, []int64) ([]*WAPUserModel, error)
}

// Book_View.cs:913-934 prepares one batch from the first five displayed
// replies, after votes and before VisiteCount. Rendering never queries users.
func (r *WAPReferenceReplyUsers) Prepare(p WAPReferenceReplyUserSteps) error {
	if r == nil || r.Page == nil || r.Page.WAPLoadBodyState == nil || r.Page.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	s := r.Page
	site, ok := s.Site.(*WAPUserModel)
	if !ok || site == nil {
		if wapNullModelReference(s.Site) {
			return legacy.ErrCLRNullString
		}
		return wapBookViewPending("reference nickname site model")
	}
	if p.SiteDefault == nil {
		return wapBookViewPending("reference nickname SiteDefault")
	}
	value, err := p.SiteDefault(site.Version, 33)
	if err != nil {
		return err
	}
	if textEqual(value, "1") || wapNullModelReference(s.ReplyList) {
		r.Prepared = true
		return nil
	}
	list, err := wapBookViewReplyListReference(s.ReplyList)
	if err != nil {
		return err
	}
	ids := []int64{}
	seen := map[int64]bool{}
	for i := 0; i < len(list.Rows) && i < 5; i++ {
		row := list.Rows[i]
		if row == nil {
			return legacy.ErrCLRNullString
		}
		if row.UserID > 0 && !seen[row.UserID] {
			seen[row.UserID] = true
			ids = append(ids, row.UserID)
		}
	}
	users := []*WAPUserModel{}
	if len(ids) != 0 {
		if p.LoadUsers == nil {
			return wapBookViewPending("reference MainBll.GetUserListVo")
		}
		users, err = p.LoadUsers(s.BLL, s.SiteID, ids)
		if err != nil {
			return err
		}
	}
	r.Users, r.Prepared = users, true
	return nil
}
