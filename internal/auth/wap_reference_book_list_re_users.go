package auth

import "kelin-go/internal/legacy"

// The new action's ordinary collection has its own mapper. Read its original
// model pointers without replacing the old page's List or its pinned list.
func (r *WAPReferenceBookListPresentation) PrepareReUsers(p WAPReferenceBookListPresentationSteps) error {
	if err := r.valid(); err != nil {
		return err
	}
	if !r.StylePrepared || r.ReplyRanking == nil || r.ReplyRanking.WAPBookListState != r.Page {
		return wapBookListPending("reply-ranking user preparation frame")
	}
	policy, err := r.siteDefault(p, 33)
	if err != nil {
		return err
	}
	s, re := r.Page, r.ReplyRanking
	if textEqual(policy, "1") || re.ReList == nil && s.ListTop == nil {
		r.UsersPrepared = true
		return nil
	}
	where := concatWAPGateText(legacy.TextFromString("siteid="), s.SiteID, legacy.TextFromString(" and userid in("))
	for _, top := range []bool{false, true} {
		length := func() int {
			if top {
				if s.ListTop == nil {
					return 0
				}
				return len(s.ListTop.Rows)
			}
			return len(re.ReList)
		}
		for i := 0; i < length(); i++ {
			read := func() (legacy.Text, error) {
				if top && s.ListTop == nil || !top && re.ReList == nil {
					return nil, legacy.ErrCLRNullString
				}
				if i >= length() {
					return nil, ErrWAPBookListRenderRange
				}
				var row *WAPBBSModel
				if top {
					row = s.ListTop.Rows[i]
				} else if re.ReList[i] != nil {
					row = re.ReList[i].WAPBBSModel
				}
				if row == nil {
					return nil, legacy.ErrCLRNullString
				}
				if p.BBSText != nil {
					return p.BBSText(row, "book_pub")
				}
				return row.BookPub, nil
			}
			value, err := read()
			if err != nil {
				return err
			}
			if !textEqual(value, "") {
				value, err = read()
				if err != nil {
					return err
				}
				where = concatWAPGateText(where, value, legacy.TextFromString(","))
			}
		}
	}
	where = concatWAPGateText(where, legacy.TextFromString("0)"))
	if wapNullModelReference(s.BLL) {
		return legacy.ErrCLRNullString
	}
	if p.LoadUsers == nil {
		return wapBookListPending("reference list MainBll.GetUserListVo")
	}
	users, err := p.LoadUsers(s.BLL, where)
	if err != nil {
		return err
	}
	r.Users, r.UsersPrepared = users, true
	return nil
}
