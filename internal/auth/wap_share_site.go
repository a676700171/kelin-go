package auth

import (
	"errors"
	"fmt"
	"slices"

	"kelin-go/internal/legacy"
)

var ErrWAPShareSitePending = errors.New("original bbs/shareSite dependency is pending")

type WAPShareSiteState struct {
	*WAPLoadBodyState
	InstanceName, INFO, ERROR, BackURL, WhoTelMe legacy.Text
	Domain                                       any
}

type wapShareSiteConstructorHooks struct {
	Config         func(legacy.Text) (legacy.Text, error)
	Store          func(*WAPShareSiteState, string, any) error
	NewDomainModel func() (any, error)
	Base           func(*WAPShareSiteState) (*WAPLoadBodyState, error)
}

func wapShareSitePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPShareSitePending, stage)
}

func NewWAPShareSiteState(config func(legacy.Text) (legacy.Text, error)) (*WAPShareSiteState, error) {
	return newWAPShareSiteState(&wapShareSiteConstructorHooks{Config: config})
}

func newWAPShareSiteState(h *wapShareSiteConstructorHooks) (*WAPShareSiteState, error) {
	s := &WAPShareSiteState{}
	if h == nil || h.Config == nil {
		return s, wapShareSitePending("constructor GetAppString(InstanceName)")
	}
	store := func(name string, value any) error {
		if h.Store != nil {
			return h.Store(s, name, value)
		}
		return nil
	}
	instance, err := h.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return s, err
	}
	s.InstanceName = instance
	if err = store("a", s.InstanceName); err != nil {
		return s, err
	}
	for _, field := range []struct {
		name  string
		value *legacy.Text
	}{
		{"INFO", &s.INFO}, {"ERROR", &s.ERROR}, {"backurl", &s.BackURL}, {"whoTelMe", &s.WhoTelMe},
	} {
		*field.value = legacy.Text{}
		if err = store(field.name, *field.value); err != nil {
			return s, err
		}
	}
	if h.NewDomainModel != nil {
		model, err := h.NewDomainModel()
		if err != nil {
			return s, err
		}
		s.Domain = model
	} else {
		s.Domain = &WAPAdminDomainModel{}
	}
	if err = store("dvo", s.Domain); err != nil {
		return s, err
	}
	if h.Base != nil {
		s.WAPLoadBodyState, err = h.Base(s)
	} else {
		s.WAPLoadBodyState = newWAPBaseState()
	}
	return s, err
}

type WAPShareSitePageSteps struct {
	Request        func() (*WAPLoadInputRequest, error)
	NewBLL         func(legacy.Text) (any, error)
	GetModelID     func(any, int64) (any, error)
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Dataset        WAPCountSteps
	QueryURL       func() (legacy.Text, error)
	URLEncode      func(legacy.Text) (legacy.Text, error)
}

func LoadWAPShareSite(s *WAPShareSiteState, base WAPHomepageSteps, p WAPShareSitePageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPShareSitePage(s, p)
}

func LoadWAPShareSitePage(s *WAPShareSiteState, p WAPShareSitePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	need := func(ok bool, stage string) {
		if !ok {
			panic(wapBookActionFailure{wapShareSitePending(stage)})
		}
	}
	x := legacy.TextFromString
	need(p.Request != nil, "Page.Request")
	request := wapBookActionMust(p.Request())
	if request == nil {
		return legacy.ErrCLRNullString
	}
	need(request.ServerVariables != nil, "Request.ServerVariables")
	variables := wapBookActionMust(request.ServerVariables())
	if variables == nil {
		return legacy.ErrCLRNullString
	}
	need(variables.Get != nil, "ServerVariables[HTTP_HOST]")
	host := wapBookActionMust(variables.Get(x("HTTP_HOST")))
	s.HTTPStart = concatWAPGateText(x("http://"), host, x("/"))
	need(p.NewBLL != nil, "new DomainName_BLL")
	owner := wapBookActionMust(p.NewBLL(s.InstanceName))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	need(p.GetModelID != nil, "DomainName_BLL.GetModel(long)")
	s.Domain = wapBookActionMust(p.GetModelID(owner, 1))
	need(p.Connection != nil, "WapTool._ConnStr")
	connection := wapBookActionMust(p.Connection())
	query := concatWAPGateText(x("select userid  from wap_friends where siteid="), s.SiteID,
		x(" and  friendtype=5  and  frienduserid ="), s.UserID)
	need(p.ExecuteDataset != nil, "DbHelperSQL.ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(connection, 1, query))
	if wapNullModelReference(data) {
		s.WhoTelMe = x("\u65e0")
		return nil
	}
	rows := func() any {
		need(p.Dataset.Tables != nil, "DataSet.Tables")
		tables := wapBookActionMust(p.Dataset.Tables(data))
		need(p.Dataset.Table != nil, "Tables[0]")
		table := wapBookActionMust(p.Dataset.Table(tables, 0))
		need(p.Dataset.Rows != nil, "DataTable.Rows")
		return wapBookActionMust(p.Dataset.Rows(table))
	}
	list := rows()
	need(p.Dataset.Count != nil, "Rows.Count")
	if wapBookActionMust(p.Dataset.Count(list)) <= 0 {
		s.WhoTelMe = x("\u65e0")
		return nil
	}
	userid := func() legacy.Text {
		list := rows()
		need(p.Dataset.Row != nil, "Rows[0]")
		row := wapBookActionMust(p.Dataset.Row(list, 0))
		need(p.Dataset.Cell != nil, "DataRow[userid]")
		cell := wapBookActionMust(p.Dataset.Cell(row, x("userid")))
		need(p.Dataset.ToString != nil, "Object.ToString")
		return wapBookActionMust(p.Dataset.ToString(cell))
	}
	// These snapshots follow String[] operand evaluation. Later getters may
	// change page fields or the first row; neither userid read is cached.
	link := concatWAPGateText(x("<a href=\""), s.HTTPStart, x("bbs/userinfo.aspx?siteid="), s.SiteID, x("&amp;touserid="))
	link = concatWAPGateText(link, userid(), x("&amp;backurl="))
	need(p.QueryURL != nil, "GetUrlQueryString")
	back := wapBookActionMust(p.QueryURL())
	need(p.URLEncode != nil, "HttpUtility.UrlEncode")
	back = wapBookActionMust(p.URLEncode(back))
	link = concatWAPGateText(link, back, x("&amp;sid="), s.SID, x("\">"))
	s.WhoTelMe = concatWAPGateText(link, userid(), x("</a>"))
	return nil
}

func WAPShareSiteDatasetSteps(format WAPCountInt64Formatter) WAPCountSteps {
	p := WAPCountDatasetSteps(format)
	p.Cell = func(value any, name legacy.Text) (any, error) {
		row, ok := value.(*WAPCountRow)
		if !ok {
			return nil, wapShareSitePending("typed referrer row")
		}
		if row == nil {
			return nil, legacy.ErrCLRNullString
		}
		if !slices.Equal(name, legacy.TextFromString("userid")) {
			return nil, wapShareSitePending("non-referrer column lookup")
		}
		cell, found := row.Cells["userid"]
		if !found {
			return nil, &WAPCountDataColumnError{Name: name}
		}
		return cell, nil
	}
	return p
}
