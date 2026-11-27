package auth

import "kelin-go/internal/legacy"

// Display-only state from the reference Book_List; it does not replace any
// retained dispatcher, query, permission check, or member model.
type WAPReferenceBookListPresentation struct {
	Page                                *WAPBookListState
	ReplyRanking                        *WAPBookListReState
	Hots, TitleColor                    legacy.Text
	Users                               []*WAPUserModel
	Begun, StylePrepared, UsersPrepared bool
}

type WAPReferenceBookListPresentationSteps struct {
	SiteText    func(any, string) (legacy.Text, error)
	ClassText   func(*WAPClassModel, string) (legacy.Text, error)
	BBSText     func(*WAPBBSModel, string) (legacy.Text, error)
	SiteDefault func(legacy.Text, int32) (legacy.Text, error)
	Numeric     func(legacy.Text) (bool, error)
	ArrayPart   func(legacy.Text, uint16, int) (legacy.Text, error)
	LoadUsers   func(any, legacy.Text) ([]*WAPUserModel, error)
}

func NewWAPReferenceBookListPresentation(page *WAPBookListState) *WAPReferenceBookListPresentation {
	return &WAPReferenceBookListPresentation{Page: page, Hots: legacy.TextFromString("500"), TitleColor: legacy.Text{}}
}

func (r *WAPReferenceBookListPresentation) valid() error {
	if r == nil || r.Page == nil || r.Page.WAPLoadBodyState == nil || r.Page.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	return nil
}

func (r *WAPReferenceBookListPresentation) siteDefault(p WAPReferenceBookListPresentationSteps, index int32) (legacy.Text, error) {
	if err := r.valid(); err != nil {
		return nil, err
	}
	if wapNullModelReference(r.Page.Site) {
		return nil, legacy.ErrCLRNullString
	}
	get := p.SiteText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	version, err := get(r.Page.Site, "Version")
	if err != nil {
		return nil, err
	}
	if p.SiteDefault == nil {
		return nil, wapBookListPending("reference list SiteDefault")
	}
	return p.SiteDefault(version, index)
}

// Begin is source105-109; invalid numeric text is retained only until the
// source fallback assignment. The renderer separately performs Int64.Parse.
func (r *WAPReferenceBookListPresentation) Begin(p WAPReferenceBookListPresentationSteps) error {
	value, err := r.siteDefault(p, 41)
	if err != nil {
		return err
	}
	r.Hots = value
	if p.Numeric == nil {
		return wapBookListPending("reference list IsNumeric")
	}
	numeric, err := p.Numeric(r.Hots)
	if err != nil {
		return err
	}
	if !numeric {
		r.Hots = legacy.TextFromString("5000")
	}
	r.Begun = true
	return nil
}

// PrepareStyle belongs after the retained closed-board gate and before the
// selected action. It does not trim the configured source title color.
func (r *WAPReferenceBookListPresentation) PrepareStyle(p WAPReferenceBookListPresentationSteps) error {
	if err := r.valid(); err != nil {
		return err
	}
	if !r.Begun {
		return wapBookListPending("reference list Begin")
	}
	if r.Page.Class == nil {
		return legacy.ErrCLRNullString
	}
	setting := r.Page.Class.SmallImg
	if p.ClassText != nil {
		var err error
		setting, err = p.ClassText(r.Page.Class, "smallimg")
		if err != nil {
			return err
		}
	}
	part := p.ArrayPart
	if part == nil {
		part = func(value legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
			return BasePageArrayPart(value, delimiter, index), nil
		}
	}
	value, err := part(setting, '|', 42)
	if err != nil {
		return err
	}
	r.TitleColor, r.StylePrepared = value, true
	return nil
}

// PrepareUsers is source160-188, after downLink. Keep raw publisher text,
// duplicates, ordinary-before-top order, and the final zero sentinel. Even
// a non-nil empty list issues IN(0); the storage adapter must not fabricate
// a successful empty result or silently rewrite unqualified source syntax.
func (r *WAPReferenceBookListPresentation) PrepareUsers(p WAPReferenceBookListPresentationSteps) error {
	if err := r.valid(); err != nil {
		return err
	}
	if !r.StylePrepared {
		return wapBookListPending("reference list style preparation")
	}
	policy, err := r.siteDefault(p, 33)
	if err != nil {
		return err
	}
	s := r.Page
	if textEqual(policy, "1") || s.List == nil && s.ListTop == nil {
		r.UsersPrepared = true
		return nil
	}
	where := concatWAPGateText(legacy.TextFromString("siteid="), s.SiteID, legacy.TextFromString(" and userid in("))
	for _, getList := range []func() *WAPBBSList{func() *WAPBBSList { return s.List }, func() *WAPBBSList { return s.ListTop }} {
		for i := 0; ; i++ {
			list := getList()
			if list == nil || i >= len(list.Rows) {
				break
			}
			read := func() (legacy.Text, error) {
				list := getList()
				if list == nil {
					return nil, legacy.ErrCLRNullString
				}
				if i >= len(list.Rows) {
					return nil, ErrWAPBookListRenderRange
				}
				row := list.Rows[i]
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
