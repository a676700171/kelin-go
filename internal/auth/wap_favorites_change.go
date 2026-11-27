package auth

import "kelin-go/internal/legacy"

type WAPFavoritesChangeState struct {
	*WAPMyFavoritesState
	Book                             *WAPFavoriteSubject
	ClassList                        []*WAPFavoriteSubject
	ID, Page, ToFavoriteTypeID, INFO legacy.Text
}

type WAPFavoritesChangePageSteps struct {
	WAPMyFavoritesPageSteps
	NewDetail func() (*WAPFavoriteDetail, error)
	Detail    func(any, int64) (*WAPFavoriteDetail, error)
	Update    func(any, *WAPFavoriteDetail) error
}

func NewWAPFavoritesChangeState(instance legacy.Text) *WAPFavoritesChangeState {
	t := legacy.TextFromString
	return &WAPFavoritesChangeState{WAPMyFavoritesState: NewWAPMyFavoritesState(instance),
		Book: &WAPFavoriteSubject{}, ClassList: []*WAPFavoriteSubject{},
		ID: t(""), Page: t(""), ToFavoriteTypeID: t(""), INFO: t("")}
}

func LoadWAPFavoritesChange(s *WAPFavoritesChangeState, base WAPHomepageSteps, page WAPFavoritesChangePageSteps) error {
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPFavoritesChangePage(s, page)
}

// The original leaf has no extra IsLogin/backurl path beyond the base lifecycle.
func LoadWAPFavoritesChangePage(s *WAPFavoritesChangeState, p WAPFavoritesChangePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPMyFavoritesState == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := wapFavoritesRun{}, legacy.TextFromString
	s.Action = r.text(p.RequestValue, "GetRequestValue(action)", t("action"))
	s.ID = r.text(p.RequestValue, "GetRequestValue(id)", t("id"))
	s.Page = r.text(p.RequestValue, "GetRequestValue(page)", t("page"))
	s.FavoriteTypeID = r.text(p.RequestValue, "GetRequestValue(favtypeid)", t("favtypeid"))
	s.ToFavoriteTypeID = r.text(p.RequestValue, "GetRequestValue(tofavtypeid)", t("tofavtypeid"))
	s.ClassList = wapFavoritesClassList(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps)
	if !textEqual(s.Action, "gomod") {
		return nil
	}
	return wapFavoritesFormattedCatch(s.WAPMyFavoritesState, p.WAPMyFavoritesPageSteps, func() error {
		r.need(p.NewDetails != nil, "favdetail_BLL constructor")
		owner := wapBookActionMust(p.NewDetails(s.InstanceName))
		model := wapFavoritesNewDetail(p.NewDetail)
		id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
		r.reference(owner)
		r.need(p.Detail != nil, "favdetail_BLL.GetModel")
		model = wapBookActionMust(p.Detail(owner, id))
		destination := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ToFavoriteTypeID))
		r.reference(model)
		model.FavoriteTypeID = destination
		// Deliberately tests the OLD request category after mutating the model.
		if textEqual(s.FavoriteTypeID, "") {
			s.INFO = t("NULL")
			return nil
		}
		r.need(p.Update != nil, "favdetail_BLL.Update")
		if err := p.Update(owner, model); err != nil {
			return err
		}
		s.INFO = t("OK")
		return nil
	})
}
