package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPSmallTypeListPending = errors.New("original bbs/smalltypelist dependency is pending")

func smallTypeListPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPSmallTypeListPending, stage)
}

type WAPSmallTypeModel struct {
	ID, SiteID, Maker, Rank int64
	SubclassName, SysType   legacy.Text
}

type WAPSmallTypeList struct{ Rows []*WAPSmallTypeModel }

type WAPSmallTypeListState struct {
	*WAPLoadBodyState
	InstanceName, Action, LinkURL, Condition, ERROR, INFO, Key     legacy.Text
	FriendType, BackURL, LinkTOP, FavTypeID, SubjectName, OrderNum legacy.Text
	List                                                           *WAPSmallTypeList
}

type wapSmallTypeListConstructorHooks struct {
	Config func(legacy.Text) (legacy.Text, error)
	Store  func(*WAPSmallTypeListState, string, any) error
	Base   func(*WAPSmallTypeListState) (*WAPLoadBodyState, error)
}

func NewWAPSmallTypeListState(config func(legacy.Text) (legacy.Text, error)) (*WAPSmallTypeListState, error) {
	return newWAPSmallTypeListState(&wapSmallTypeListConstructorHooks{Config: config})
}

func newWAPSmallTypeListState(h *wapSmallTypeListConstructorHooks) (*WAPSmallTypeListState, error) {
	s := &WAPSmallTypeListState{}
	if h == nil || h.Config == nil {
		return s, smallTypeListPending("constructor InstanceName")
	}
	var err error
	s.InstanceName, err = h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	if err = store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, f := range []struct {
		name string
		out  *legacy.Text
	}{
		{"action", &s.Action}, {"linkURL", &s.LinkURL}, {"condition", &s.Condition},
		{"ERROR", &s.ERROR}, {"INFO", &s.INFO}, {"key", &s.Key}, {"friendtype", &s.FriendType},
		{"backurl", &s.BackURL}, {"linkTOP", &s.LinkTOP}, {"favtypeid", &s.FavTypeID},
		{"subjectname", &s.SubjectName}, {"ordernum", &s.OrderNum},
	} {
		*f.out = legacy.Text{}
		if err = store(f.name, *f.out); err != nil {
			return s, err
		}
	}
	if err = store("sublistVo", s.List); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPSmallTypeListPageSteps struct {
	RequestValue, QueryGet, FormGet, URLDecode, URLtoWAP, Trim func(legacy.Text) (legacy.Text, error)
	UserText                                                   func(any, string) (legacy.Text, error)
	IsCheckUserManager                                         func(legacy.Text, legacy.Text, legacy.Text, legacy.Text) error
	IsNumeric                                                  func(legacy.Text) (bool, error)
	ParseInt64                                                 func(legacy.Text) (int64, error)
	NewModel                                                   func() (*WAPSmallTypeModel, error)
	SetText                                                    func(*WAPSmallTypeModel, string, legacy.Text) error
	SetNumber                                                  func(*WAPSmallTypeModel, string, int64) error
	NewBLL                                                     func(legacy.Text) (any, error)
	GetList                                                    func(any, int64, int64, legacy.Text, legacy.Text, legacy.Text, int64, int32) (*WAPSmallTypeList, error)
	Add                                                        func(any, *WAPSmallTypeModel) (int32, error)
	ExceptionText                                              func(error) (legacy.Text, error)
	ErrorToString                                              func(legacy.Text) (legacy.Text, error)
	IsPending                                                  func(error) bool
}

func LoadWAPSmallTypeList(s *WAPSmallTypeListState, base WAPHomepageSteps, p WAPSmallTypeListPageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPSmallTypeListPage(s, p)
}

func LoadWAPSmallTypeListPage(s *WAPSmallTypeListState, p WAPSmallTypeListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, stage string) {
		if !ok {
			wapBookActionMust(false, smallTypeListPending(stage))
		}
	}
	need(p.RequestValue != nil, "GetRequestValue(action)")
	s.Action = wapBookActionMust(p.RequestValue(legacy.TextFromString("action")))
	need(p.QueryGet != nil, "QueryString.Get(backurl)")
	s.BackURL = wapBookActionMust(p.QueryGet(legacy.TextFromString("backurl")))
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		need(p.FormGet != nil, "Form.Get(backurl)")
		s.BackURL = wapBookActionMust(p.FormGet(legacy.TextFromString("backurl")))
	}
	if s.BackURL == nil || textEqual(s.BackURL, "") {
		s.BackURL = concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	}
	need(p.URLDecode != nil, "UrlDecode(backurl)")
	s.BackURL = wapBookActionMust(p.URLDecode(s.BackURL))
	need(p.URLtoWAP != nil, "URLtoWAP(backurl)")
	s.BackURL = wapBookActionMust(p.URLtoWAP(s.BackURL))
	userText := p.UserText
	if userText == nil {
		userText = WAPUserModelAccessors().UserText
	}
	id := s.UserID
	level := wapBookActionMust(userText(s.User, "managerlvl"))
	need(p.IsCheckUserManager != nil, "IsCheckUserManager")
	back := concatWAPGateText(legacy.TextFromString("admin/basesitemodifywml.aspx?siteid="), s.SiteID)
	wapBookActionMust(true, p.IsCheckUserManager(id, level, legacy.Text{}, back))
	if textEqual(s.Action, "goadd") {
		return AddWAPSmallTypeList(s, p)
	}
	return ShowWAPSmallTypeList(s, p)
}

func smallTypeListCatch(s *WAPSmallTypeListState, p WAPSmallTypeListPageSteps, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrWAPSmallTypeListPending) || p.IsPending != nil && p.IsPending(err) {
		return err
	}
	if p.ExceptionText == nil {
		return smallTypeListPending("catch Exception.ToString")
	}
	v, err := p.ExceptionText(err)
	if err != nil {
		return err
	}
	if p.ErrorToString == nil {
		return smallTypeListPending("catch ErrorToString")
	}
	v, err = p.ErrorToString(v)
	if err == nil {
		s.ERROR = v
	}
	return err
}

func ShowWAPSmallTypeList(s *WAPSmallTypeListState, p WAPSmallTypeListPageSteps) error {
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	s.Condition = concatWAPGateText(legacy.TextFromString(" siteid = "), s.SiteID, legacy.TextFromString(" and systype='card'"))
	err := func() error {
		if p.NewBLL == nil {
			return smallTypeListPending("new smallType BLL")
		}
		bll, err := p.NewBLL(s.InstanceName)
		if err != nil {
			return err
		}
		if p.GetList == nil {
			return smallTypeListPending("saved GetListVo")
		}
		list, err := p.GetList(bll, 100, 1, s.Condition, legacy.TextFromString("*"), legacy.TextFromString("id"), 100, 0)
		if err == nil {
			s.List = list
		}
		return err
	}()
	return smallTypeListCatch(s, p, err)
}

func AddWAPSmallTypeList(s *WAPSmallTypeListState, p WAPSmallTypeListPageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, stage string) {
		if !ok {
			wapBookActionMust(false, smallTypeListPending(stage))
		}
	}
	need(p.RequestValue != nil, "GetRequestValue(Add fields)")
	s.SubjectName = wapBookActionMust(p.RequestValue(legacy.TextFromString("subjectname")))
	s.OrderNum = wapBookActionMust(p.RequestValue(legacy.TextFromString("ordernum")))
	numeric := p.IsNumeric
	if numeric == nil {
		numeric = legacy.CLRIsNumericZhCN
	}
	if !wapBookActionMust(numeric(s.OrderNum)) {
		s.OrderNum = legacy.TextFromString("0")
	}
	model := &WAPSmallTypeModel{}
	if p.NewModel != nil {
		model = wapBookActionMust(p.NewModel())
	}
	setText := func(name string, value legacy.Text) {
		if p.SetText != nil {
			wapBookActionMust(true, p.SetText(model, name, value))
			return
		}
		if model == nil {
			wapBookActionMust(false, legacy.ErrCLRNullString)
		}
		switch name {
		case "subclassName":
			model.SubclassName = value
		case "systype":
			model.SysType = value
		}
	}
	setNumber := func(name string, value int64) {
		if p.SetNumber != nil {
			wapBookActionMust(true, p.SetNumber(model, name, value))
			return
		}
		if model == nil {
			wapBookActionMust(false, legacy.ErrCLRNullString)
		}
		switch name {
		case "siteid":
			model.SiteID = value
		case "maker":
			model.Maker = value
		case "rank":
			model.Rank = value
		}
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	// Original construction/parse/setters precede the validation/Add catch.
	setNumber("siteid", wapBookActionMust(parse(s.SiteID)))
	setText("subclassName", s.SubjectName)
	setNumber("maker", wapBookActionMust(parse(s.UserID)))
	setNumber("rank", wapBookActionMust(parse(s.OrderNum)))
	setText("systype", legacy.TextFromString("card"))
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		trim := p.Trim
		if trim == nil {
			trim = func(v legacy.Text) (legacy.Text, error) {
				if v == nil {
					return nil, legacy.ErrCLRNullString
				}
				return v.Trim(), nil
			}
		}
		if textEqual(wapBookActionMust(trim(s.SubjectName)), "") {
			s.INFO = legacy.TextFromString("NULL")
			return nil
		}
		need(p.NewBLL != nil, "new Add smallType BLL")
		bll := wapBookActionMust(p.NewBLL(s.InstanceName))
		need(p.Add != nil, "saved smallType Add")
		wapBookActionMust(p.Add(bll, model))
		s.INFO = legacy.TextFromString("ADDOK")
		return nil
	}()
	if err := smallTypeListCatch(s, p, inner); err != nil {
		return err
	}
	return ShowWAPSmallTypeList(s, p)
}
