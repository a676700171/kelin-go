package auth

import (
	"context"
	"strings"

	"kelin-go/internal/legacy"
)

const WAPDomainModelIDSQL = "select  top 1 " + WAPAdminDomainColumns + " from DomainName  where ID=@HangBiaoShi"
const WAPDomainModelWhereSQL = "select top 1 " + WAPAdminDomainColumns + " from DomainName where "
const WAPDomainCountSQL = "select count(ID) FROM DomainName "

type WAPDomainParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPDomainDatasetSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPDomainParameter) (*WAPCountDataset, error)
	ExecuteScalar  func(any, int32, legacy.Text) (any, error)
	NewModel       func() (*WAPAdminDomainModel, error)
	Cell           func(*WAPCountRow, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
	ParseInt32     func(legacy.Text) (int32, error)
	SetModel       func(*WAPAdminDomainModel, string, any) error
}

func setWAPDomainModel(m *WAPAdminDomainModel, name string, value any) error {
	if m == nil {
		return legacy.ErrCLRNullString
	}
	var n *int64
	var s *legacy.Text
	switch name {
	case "ID":
		n = &m.ID
	case "domain":
		s = &m.Domain
	case "realpath":
		s = &m.RealPath
	case "length":
		n = &m.Length
	case "isJump":
		n = &m.IsJump
	case "filter":
		s = &m.Filter
	case "title":
		s = &m.Title
	case "siteimg":
		s = &m.SiteImg
	case "sitebanner":
		s = &m.SiteBanner
	case "email":
		s = &m.Email
	case "tel":
		s = &m.Tel
	case "copyright":
		s = &m.Copyright
	case "siteid":
		n = &m.SiteID
	case "sitespace":
		n = &m.SiteSpace
	case "isUseDNS":
		n = &m.IsUseDNS
	case "siteDates":
		n = &m.SiteDates
	case "isCheck":
		n = &m.IsCheck
	case "isclose":
		n = &m.IsClose
	case "remark":
		s = &m.Remark
	case "infolock":
		s = &m.InfoLock
	case "infoclose":
		s = &m.InfoClose
	case "infodomainname":
		s = &m.InfoDomainName
	default:
		return wapModifyDomainPending("DomainName_Model property")
	}
	if n != nil {
		v, ok := value.(int64)
		if !ok {
			return wapModifyDomainPending("DomainName Int64 assignment")
		}
		*n = v
	} else {
		if value == nil {
			*s = nil
			return nil
		}
		v, ok := value.(legacy.Text)
		if !ok {
			return wapModifyDomainPending("DomainName String assignment")
		}
		*s = v
	}
	return nil
}

func wapDomainFirstRows(data *WAPCountDataset) (*WAPCountRows, error) {
	if data == nil || data.Tables == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables.Values) == 0 {
		return nil, &WAPCountDataIndexError{Collection: "tables", Index: 0}
	}
	table := data.Tables.Values[0]
	if table == nil || table.Rows == nil {
		return nil, legacy.ErrCLRNullString
	}
	return table.Rows, nil
}

func wapDomainModel(source legacy.Text, parameters []*WAPDomainParameter, p WAPDomainDatasetSteps) (model *WAPAdminDomainModel, err error) {
	defer wapBookActionRecover(&err)
	r := wapDomainRun{}
	m := &WAPAdminDomainModel{}
	if p.NewModel != nil {
		m = wapBookActionMust(p.NewModel())
	}
	r.need(p.Connection != nil, "saved DomainName_DAL connection")
	owner := wapBookActionMust(p.Connection())
	r.need(p.ExecuteDataset != nil, "DomainName ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, source, parameters))
	rows := wapBookActionMust(wapDomainFirstRows(data))
	if len(rows.Values) == 0 {
		return nil, nil
	}
	cell := func(name string) legacy.Text {
		// Each original cell expression re-evaluates Tables[0].Rows[0].
		current := wapBookActionMust(wapDomainFirstRows(data))
		if len(current.Values) == 0 {
			return wapBookActionMust(legacy.Text(nil), &WAPCountDataIndexError{Collection: "rows", Index: 0})
		}
		return wapBookActionMust(wapSiteTypeCell(current.Values[0], name, WAPSiteTypeDatasetSteps{Cell: p.Cell, ToString: p.ToString}))
	}
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	set := p.SetModel
	if set == nil {
		set = setWAPDomainModel
	}
	for _, name := range strings.Split(WAPAdminDomainColumns, ",") {
		value := cell(name)
		switch name {
		case "ID", "length", "isJump", "siteid", "sitespace", "isUseDNS", "siteDates", "isCheck", "isclose":
			if value == nil || len(value) != 0 {
				wapBookActionMust(true, set(m, name, wapBookActionMust(parse(cell(name)))))
			}
		default:
			wapBookActionMust(true, set(m, name, value))
		}
	}
	return m, nil
}

func WAPDomainGetModelID(id int64, p WAPDomainDatasetSteps) (*WAPAdminDomainModel, error) {
	return wapDomainModel(legacy.TextFromString(WAPDomainModelIDSQL), []*WAPDomainParameter{{Name: legacy.TextFromString("@HangBiaoShi"), Type: 0, Value: id}}, p)
}

func WAPDomainGetModelWhere(where legacy.Text, p WAPDomainDatasetSteps) (*WAPAdminDomainModel, error) {
	// StringBuilder.Append(null) adds nothing; WHERE remains unconditional.
	return wapDomainModel(concatWAPGateText(legacy.TextFromString(WAPDomainModelWhereSQL), where), nil, p)
}

func WAPDomainGetListCount(where legacy.Text, p WAPDomainDatasetSteps) (count int32, err error) {
	defer wapBookActionRecover(&err)
	if where == nil {
		return 0, legacy.ErrCLRNullString
	}
	source := legacy.TextFromString(WAPDomainCountSQL)
	if len(where.Trim()) != 0 {
		source = concatWAPGateText(source, legacy.TextFromString(" where "), where)
	}
	r := wapDomainRun{}
	r.need(p.Connection != nil, "saved DomainName count connection")
	owner := wapBookActionMust(p.Connection())
	r.need(p.ExecuteScalar != nil, "DomainName ExecuteScalar")
	value := wapBookActionMust(p.ExecuteScalar(owner, 1, source))
	text := p.ToString
	if text == nil {
		text = func(v any) (legacy.Text, error) {
			return wapSiteTypeCell(&WAPCountRow{Cells: map[string]any{"scalar": v}}, "scalar", WAPSiteTypeDatasetSteps{})
		}
	}
	parse := p.ParseInt32
	if parse == nil {
		parse = wapBookViewParseInt32
	}
	return parse(wapBookActionMust(text(value)))
}

type WAPDomainConflictSteps struct {
	Connection     func() (any, error)
	ParseInt64     func(legacy.Text) (int64, error)
	Int64Text      func(int64) (legacy.Text, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCountDataset, error)
}

func WAPDomainIsExistBinDomain(site, domain legacy.Text, p WAPDomainConflictSteps) (exists bool, err error) {
	defer wapBookActionRecover(&err)
	r := wapDomainRun{}
	r.need(p.Connection != nil, "static WapTool._ConnStr")
	owner := wapBookActionMust(p.Connection())
	parse := p.ParseInt64
	if parse == nil {
		parse = legacy.ParseCLRInt64ZhCN
	}
	format := p.Int64Text
	if format == nil {
		format = legacy.FormatCLRMembershipInt64ZhCN
	}
	source := concatWAPGateText(legacy.TextFromString("select top 1 id from domainname where domain='"), domain, legacy.TextFromString("' and siteid<>"), wapBookActionMust(format(wapBookActionMust(parse(site)))))
	r.need(p.ExecuteDataset != nil, "static DomainName conflict ExecuteDataset")
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, source))
	if data == nil {
		return false, nil
	}
	rows := wapBookActionMust(wapDomainFirstRows(data))
	return len(rows.Values) > 0, nil
}

type WAPDomainConflictConnection interface {
	QueryWAPDomainConflict(context.Context, int32, legacy.Text) (*WAPCountDataset, error)
}

func (r *WAPCacheRuntime) DomainConflictSteps(ctx context.Context) WAPDomainConflictSteps {
	return WAPDomainConflictSteps{
		Connection: func() (any, error) { return r.ConnectionHandle() },
		ExecuteDataset: func(owner any, command int32, source legacy.Text) (*WAPCountDataset, error) {
			c, ok := owner.(WAPDomainConflictConnection)
			if !ok {
				return nil, wapModifyDomainPending("static domain conflict provider")
			}
			return c.QueryWAPDomainConflict(ctx, command, source)
		},
	}
}
