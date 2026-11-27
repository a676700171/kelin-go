package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPMyFilePending = errors.New("original MyFile dependency is pending")

func wapMyFilePending(name string) error { return fmt.Errorf("%w: %s", ErrWAPMyFilePending, name) }

type WAPMyFileState struct {
	*WAPLoadBodyState
	INFO, ERROR, StrHTML, StrShowHTML, MessageCount, MessageAll, GoodFriend, Type legacy.Text
}

type wapMyFileConstructorHooks struct {
	Store func(*WAPMyFileState, string, legacy.Text) error
	Base  func(*WAPMyFileState) (*WAPLoadBodyState, error)
}

func NewWAPMyFileState() (*WAPMyFileState, error) { return newWAPMyFileState(nil) }

func newWAPMyFileState(h *wapMyFileConstructorHooks) (*WAPMyFileState, error) {
	s := &WAPMyFileState{}
	for _, field := range []struct {
		name, initial string
		out           *legacy.Text
	}{{"INFO", "", &s.INFO}, {"ERROR", "", &s.ERROR}, {"strHtml", "", &s.StrHTML}, {"strShowHtml", "", &s.StrShowHTML}, {"messagecount", "0", &s.MessageCount}, {"messageAll", "0", &s.MessageAll}, {"goodfriend", "0", &s.GoodFriend}, {"type", "", &s.Type}} {
		*field.out = legacy.TextFromString(field.initial)
		if h != nil && h.Store != nil {
			if err := h.Store(s, field.name, *field.out); err != nil {
				return s, err
			}
		}
	}
	if h != nil && h.Base != nil {
		var err error
		s.WAPLoadBodyState, err = h.Base(s)
		return s, err
	}
	s.WAPLoadBodyState = newWAPBaseState()
	return s, nil
}

type WAPMyFilePageSteps struct {
	IsLogin          func(legacy.Text, legacy.Text) error
	SiteText         func(any, string) (legacy.Text, error)
	SiteDefault      func(legacy.Text, int32) (legacy.Text, error)
	Config           func(legacy.Text) (legacy.Text, error)
	Connection       func(legacy.Text) (any, error)
	ExecuteDataset   func(any, int32, legacy.Text) (*WAPCounterDataset, error)
	Dataset          WAPCounterMapperSteps
	CellIndex        func(any, int32) (any, error)
	AddMoneyToMyBank func() error
	ExceptionText    func(error) (legacy.Text, error)
	ErrorToString    func(legacy.Text) (legacy.Text, error)
	Visit            func(legacy.Text) error
	IsPending        func(error) bool
}

// The query adapter stores ordinal result cells under decimal index keys.
func WAPMyFileCellIndex(row any, index int32) (any, error) {
	m, ok := row.(*WAPCounterRow)
	if !ok {
		return nil, wapMyFilePending("typed ordinal DataRow")
	}
	if m == nil {
		return nil, legacy.ErrCLRNullString
	}
	value, found := m.Cells[strconv.FormatInt(int64(index), 10)]
	if index < 0 || !found {
		return nil, &WAPCounterDataIndexError{Collection: "columns", Index: index}
	}
	return value, nil
}

func LoadWAPMyFile(s *WAPMyFileState, base WAPHomepageSteps, page WAPMyFilePageSteps) error {
	if s == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPMyFilePage(s, page)
}

type wapMyFileRun struct{ p WAPMyFilePageSteps }

func (r wapMyFileRun) need(ok bool, name string) {
	if !ok {
		panic(wapBookActionFailure{wapMyFilePending(name)})
	}
}
func (r wapMyFileRun) reference(v any) {
	if wapNullModelReference(v) {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
}
func (r wapMyFileRun) site(s *WAPLoadBodyState, name string) legacy.Text {
	m := s.Site
	r.reference(m)
	get := r.p.SiteText
	if get == nil {
		get = WAPUserModelAccessors().UserText
	}
	return wapBookActionMust(get(m, name))
}
func (r wapMyFileRun) rows(data *WAPCounterDataset) any {
	r.reference(data)
	r.need(r.p.Dataset.Tables != nil, "DataSet.Tables")
	tables := wapBookActionMust(r.p.Dataset.Tables(data))
	r.reference(tables)
	r.need(r.p.Dataset.Table != nil, "Tables[0]")
	table := wapBookActionMust(r.p.Dataset.Table(tables, 0))
	r.reference(table)
	r.need(r.p.Dataset.Rows != nil, "DataTable.Rows")
	return wapBookActionMust(r.p.Dataset.Rows(table))
}
func (r wapMyFileRun) count(data *WAPCounterDataset) int32 {
	rows := r.rows(data)
	r.reference(rows)
	r.need(r.p.Dataset.Count != nil, "Rows.Count")
	return wapBookActionMust(r.p.Dataset.Count(rows))
}
func (r wapMyFileRun) cell(data *WAPCounterDataset, index int32) any {
	rows := r.rows(data)
	r.reference(rows)
	r.need(r.p.Dataset.Row != nil, "Rows[0]")
	row := wapBookActionMust(r.p.Dataset.Row(rows, 0))
	r.reference(row)
	get := r.p.CellIndex
	if get == nil {
		get = WAPMyFileCellIndex
	}
	return wapBookActionMust(get(row, index))
}
func (r wapMyFileRun) assignCell(data *WAPCounterDataset, index int32, out *legacy.Text) {
	if !wapNullModelReference(r.cell(data, index)) {
		// The null check and ToString each reevaluate Tables/Rows/indexers.
		cell := r.cell(data, index)
		r.reference(cell)
		r.need(r.p.Dataset.ToString != nil, "cell.ToString")
		*out = wapBookActionMust(r.p.Dataset.ToString(cell))
	}
}

func LoadWAPMyFilePage(s *WAPMyFileState, p WAPMyFilePageSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r := wapMyFileRun{p}
	r.need(p.IsLogin != nil, "IsLogin")
	wapBookActionMust(true, p.IsLogin(s.UserID, concatWAPGateText(legacy.TextFromString("myfile.aspx?siteid="), s.SiteID)))
	version := r.site(s.WAPLoadBodyState, "Version")
	r.need(p.SiteDefault != nil, "GetSiteDefault(27)")
	s.Type = wapBookActionMust(p.SiteDefault(version, 27))
	inner := func() (err error) {
		defer wapBookActionRecover(&err)
		s.StrHTML = r.site(s.WAPLoadBodyState, "siterowremark")
		r.need(p.Config != nil, "dynamic GetAppString(InstanceName)")
		instance := wapBookActionMust(p.Config(legacy.TextFromString("InstanceName")))
		r.need(p.Connection != nil, "dynamic GetConnectionString")
		connection := wapBookActionMust(p.Connection(instance))
		r.need(p.ExecuteDataset != nil, "ExecuteDataset messages")
		t := legacy.TextFromString
		sql := concatWAPGateText(t("select count(id),(select count(id) from wap_message where siteid="), s.SiteID, t(" and  touserid="), s.UserID, t(") from wap_message where siteid="), s.SiteID, t(" and isnew=1 and  touserid="), s.UserID)
		data := wapBookActionMust(p.ExecuteDataset(connection, 1, sql))
		if data != nil && r.count(data) > 0 {
			r.assignCell(data, 0, &s.MessageCount)
			r.assignCell(data, 1, &s.MessageAll)
		}
		sql = concatWAPGateText(t("select count(id) from wap_friends where friendtype=0 and userid="), s.UserID)
		data = wapBookActionMust(p.ExecuteDataset(connection, 1, sql))
		if data != nil && r.count(data) > 0 {
			r.assignCell(data, 0, &s.GoodFriend)
		}
		r.need(p.AddMoneyToMyBank != nil, "addMoneyToMyBank")
		wapBookActionMust(true, p.AddMoneyToMyBank())
		return nil
	}()
	if inner != nil {
		if errors.Is(inner, ErrWAPMyFilePending) || errors.Is(inner, ErrWAPMyBankPending) || errors.Is(inner, ErrWAPCounterMapperPending) || errors.Is(inner, legacy.ErrCLRVisitFormatPending) || wapBookListUnfinished(inner, p.IsPending) {
			return inner
		}
		r.need(p.ExceptionText != nil, "Exception.ToString")
		text := wapBookActionMust(p.ExceptionText(inner))
		r.need(p.ErrorToString != nil, "WapTool.ErrorToString")
		s.ERROR = wapBookActionMust(p.ErrorToString(text))
	}
	r.need(p.Visit != nil, "VisiteCount")
	return p.Visit(legacy.TextFromString("\u8fdb\u5165\u6211\u7684\u5730\u76d8\u3002"))
}
