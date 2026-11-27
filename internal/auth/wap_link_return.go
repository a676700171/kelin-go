package auth

import (
	"errors"

	"kelin-go/internal/legacy"
)

// gourl derives from Page, not PageWap. Its homepage Transfer starts the normal
// lifecycle afterwards and must retain this request's form and cookies.
type WAPLinkReturnState struct {
	InstanceName                          legacy.Text
	ID, SiteID, LinkID, GoFlag, GoClassID legacy.Text
	LinkPaths                             WAPLinkPagePaths
}

func NewWAPLinkReturnState(instance legacy.Text) *WAPLinkReturnState {
	x := legacy.TextFromString
	return &WAPLinkReturnState{InstanceName: instance, ID: x(""), SiteID: x(""), LinkID: x(""), GoFlag: x("0"), GoClassID: x("0")}
}

type WAPLinkReturnDatasetSteps struct {
	Tables   func(any) (any, error)
	Table    func(any, int32) (any, error)
	Rows     func(any) (any, error)
	Count    func(any) (int32, error)
	Row      func(any, int32) (any, error)
	Cell     func(any, legacy.Text) (any, error)
	ToString func(any) (legacy.Text, error)
}

type WAPLinkReturnSteps struct {
	QueryGet       func(legacy.Text) (legacy.Text, error)
	ServerVariable func(legacy.Text) (legacy.Text, error)
	IsNumeric      func(legacy.Text) (bool, error)
	GetFlag        func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	IndexOf        WAPCultureIndexOf
	Connection     func(legacy.Text) (any, error)
	ExecuteQuery   func(any, legacy.Text) (int64, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Dataset        WAPLinkReturnDatasetSteps
	SiteDefault    func(legacy.Text, int64) (legacy.Text, error)
	ClearCookie    func(legacy.Text) error
	Transfer       func(legacy.Text) error
	IsPending      func(error) bool
}

func LoadWAPLinkReturn(s *WAPLinkReturnState, p WAPLinkReturnSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	if err := loadWAPLinkReturnCore(s, p); err != nil {
		return err
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	wapLinkNeed(p.ServerVariable != nil, "HTTP_HOST")
	host := wapBookActionMust(p.ServerVariable(x("HTTP_HOST")))
	if host == nil {
		return legacy.ErrCLRNullString
	}
	name := cat(x("sid"), wapPaginationSplit(host, '.')[0])
	wapLinkNeed(p.ClearCookie != nil, "Response.Cookies.Value")
	wapBookActionMustError(p.ClearCookie(name))
	target := cat(s.LinkPaths.URL(x("/"), s.LinkPaths.HomePagePath()), x("?siteid="), s.SiteID)
	if textEqual(s.GoFlag, "1") {
		target = cat(target, x("&classid="), s.GoClassID)
	}
	wapLinkNeed(p.Transfer != nil, "Server.Transfer")
	return p.Transfer(target)
}

func loadWAPLinkReturnCore(s *WAPLinkReturnState, p WAPLinkReturnSteps) (err error) {
	defer func() {
		if v := recover(); v != nil {
			if f, ok := v.(wapBookActionFailure); ok {
				err = f.err
			} else {
				panic(v)
			}
		}
		if err != nil && !errors.Is(err, ErrWAPLinkPending) && (p.IsPending == nil || !p.IsPending(err)) {
			// Do not reset fields already assigned or undo either independent write.
			s.SiteID, err = legacy.TextFromString("1000"), nil
		}
	}()
	x, cat := legacy.TextFromString, concatWAPGateText
	wapLinkNeed(p.QueryGet != nil, "QueryString.Get(id)")
	s.ID = wapBookActionMust(p.QueryGet(x("id")))
	s.ID = cat(s.ID, x("_"))
	parts := wapPaginationSplit(s.ID, '_')
	s.SiteID, s.LinkID = parts[0], parts[1]
	wapLinkNeed(p.IsNumeric != nil, "IsNumeric")
	if !wapBookActionMust(p.IsNumeric(s.SiteID)) {
		s.SiteID = x("0")
	}
	if !wapBookActionMust(p.IsNumeric(s.LinkID)) {
		s.LinkID = x("0")
	}
	s.ID = s.LinkID
	wapLinkNeed(p.ServerVariable != nil, "REMOTE_ADDR")
	ip := wapBookActionMust(p.ServerVariable(x("REMOTE_ADDR")))
	if textEqual(ip, "") {
		ip = wapBookActionMust(p.ServerVariable(x("HTTP_X_FORWARDED_FOR")))
	}
	wapLinkNeed(p.GetFlag != nil, "getFcountSubMoneyFlag")
	flag := wapBookActionMust(p.GetFlag(s.SiteID, x("0"), ip))
	wapLinkNeed(p.IndexOf != nil, "String.IndexOf")
	if wapBookActionMust(p.IndexOf(flag, cat(x("LINKBACK"), s.ID))) < 0 {
		wapLinkNeed(p.Connection != nil, "GetConnectionString")
		owner := wapBookActionMust(p.Connection(s.InstanceName))
		command := cat(x("update wap_link set book_re=book_re+1,last_time=getdate() where id="), s.ID)
		wapLinkNeed(p.ExecuteQuery != nil, "ExecuteQuery link")
		wapBookActionMust(p.ExecuteQuery(owner, command))
		owner = wapBookActionMust(p.Connection(s.InstanceName))
		command = cat(x("update [fcount] set SubMoneyFlag='"), flag, x("LINKBACK"), s.ID, x(",' where fip='"), ip,
			x("' and fuserid="), s.SiteID, x(" and userid=0"))
		wapBookActionMust(p.ExecuteQuery(owner, command))
	}
	command := cat(x("select classid,smallimg from [class] where classid =(select top 1 book_classid from wap_link where id="), s.ID, x(")"))
	wapLinkNeed(p.Connection != nil && p.ExecuteDataset != nil, "ExecuteDataset class")
	owner := wapBookActionMust(p.Connection(s.InstanceName))
	data := wapBookActionMust(p.ExecuteDataset(owner, 1, command))
	if wapNullModelReference(data) {
		return nil
	}
	d := p.Dataset
	rows := func() any {
		wapLinkNeed(d.Tables != nil, "DataSet.Tables")
		tables := wapBookActionMust(d.Tables(data))
		if wapNullModelReference(tables) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(d.Table != nil, "Tables[0]")
		table := wapBookActionMust(d.Table(tables, 0))
		if wapNullModelReference(table) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(d.Rows != nil, "DataTable.Rows")
		r := wapBookActionMust(d.Rows(table))
		if wapNullModelReference(r) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		return r
	}
	r := rows()
	wapLinkNeed(d.Count != nil, "Rows.Count")
	if wapBookActionMust(d.Count(r)) <= 0 {
		return nil
	}
	cellText := func(key string) legacy.Text {
		r := rows()
		wapLinkNeed(d.Row != nil, "Rows[0]")
		row := wapBookActionMust(d.Row(r, 0))
		if wapNullModelReference(row) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(d.Cell != nil, "Row["+key+"]")
		cell := wapBookActionMust(d.Cell(row, x(key)))
		if wapNullModelReference(cell) {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		wapLinkNeed(d.ToString != nil, "Cell.ToString")
		return wapBookActionMust(d.ToString(cell))
	}
	s.GoClassID = cellText("classid")
	s.GoFlag = cellText("smallimg")
	wapLinkNeed(p.SiteDefault != nil, "GetSiteDefault")
	s.GoFlag = wapBookActionMust(p.SiteDefault(s.GoFlag, 5))
	return nil
}
