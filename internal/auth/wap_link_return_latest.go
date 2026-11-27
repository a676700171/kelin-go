package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPLinkReturnLatestRedirected = errors.New("latest friend-link redirect issued")

type WAPLinkReturnLatestRecord struct {
	ID, ClassID        int64
	Title, RedirectURL legacy.Text
}

type WAPLinkReturnLatestClass struct {
	ID         int64
	SmallImage legacy.Text
}

// This is the complete seventeen-argument SaveCount input, not a Visit stub.
type WAPLinkReturnLatestCount struct {
	SiteID, LinkID, MemberID                                 int64
	URL, Referer, UA, IP, UserStartTime                      legacy.Text
	Elapsed                                                  int64
	Root, Host, Platform, Mobile, GUID, City, ClassID, Title legacy.Text
}

type WAPLinkReturnLatestTargets struct{ list, home legacy.Text }

func NewWAPLinkReturnLatestTargets(list, home string) (*WAPLinkReturnLatestTargets, error) {
	if !wapNativePasswordPath(list) || home != "/" && !wapNativePasswordPath(home) {
		return nil, ErrWAPLinkPending
	}
	return &WAPLinkReturnLatestTargets{list: legacy.TextFromString(list), home: legacy.TextFromString(home)}, nil
}

type WAPLinkReturnLatestState struct {
	InstanceName                          legacy.Text
	ID, SiteID, LinkID, GoFlag, GoClassID legacy.Text
	Record                                *WAPLinkReturnLatestRecord
}

func NewWAPLinkReturnLatestState(instance legacy.Text) *WAPLinkReturnLatestState {
	x := legacy.TextFromString
	return &WAPLinkReturnLatestState{InstanceName: instance, ID: x(""), SiteID: x(""), LinkID: x(""), GoFlag: x("0"), GoClassID: x("0"), Record: &WAPLinkReturnLatestRecord{}}
}

type WAPLinkReturnLatestSteps struct {
	Targets           *WAPLinkReturnLatestTargets
	QueryGet          func(legacy.Text) (legacy.Text, error)
	ServerVariable    func(legacy.Text) (legacy.Text, error)
	IsNumeric         func(legacy.Text) (bool, error)
	Int64Text         func(int64) (legacy.Text, error)
	SessionGet        func(legacy.Text) (legacy.Text, bool, error)
	SessionSet        func(legacy.Text, legacy.Text) error
	CounterConnection func(legacy.Text) (any, error)
	Increment         func(any, int64) (int64, error)
	NewLink           func(legacy.Text) (any, error)
	GetModel          func(any, int64) (*WAPLinkReturnLatestRecord, error)
	// These callbacks must bind the real clock/cookie/Count owners. NowText
	// is DateTime.Now.ToString; GUIDStamp is a fresh Now formatted ddHHmmss.
	NowText           func() (legacy.Text, error)
	GUIDCookie        func() (legacy.Text, bool, error)
	Left              func(legacy.Text, int32) (legacy.Text, error)
	NewGUID           func() (legacy.Text, error)
	GUIDStamp         func() (legacy.Text, error)
	ExpireGUIDOneYear func() error
	SetGUIDValue      func(legacy.Text) error
	CityMapPath       func(legacy.Text) (legacy.Text, error)
	LocateCity        func(legacy.Text, legacy.Text) (legacy.Text, error)
	MapRoot           func() (legacy.Text, error)
	RequestURL        func() (legacy.Text, error)
	// RequestURL must preserve the original GetUrl scheme/host/port/query and
	// apostrophe replacement; Left receives CLR UTF-16 units and null values.
	SaveCount             func(WAPLinkReturnLatestCount) error
	ClassConnection       func(legacy.Text) (any, error)
	ReadClass             func(any, int64) (*WAPLinkReturnLatestClass, error)
	SiteDefault           func(legacy.Text, int64) (legacy.Text, error)
	ClearCookie           func(legacy.Text) error
	StartsWith            WAPCultureStartsWith
	Redirect              func(legacy.Text) error
	IsPending, IsTerminal func(error) bool
}

// LoadWAPLinkReturnLatest is a Page flow, without PageWap, LINKBACK or Transfer.
// Ordinary exceptions in its original try retain earlier writes and fall back
// to site 1000. Missing native owners remain pending, not successful fallbacks.
func LoadWAPLinkReturnLatest(s *WAPLinkReturnLatestState, p WAPLinkReturnLatestSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Targets != nil && len(p.Targets.list) != 0 && len(p.Targets.home) != 0, "latest gourl native targets")
	if err := loadWAPLinkReturnLatestCore(s, p); err != nil {
		return err
	}
	x := legacy.TextFromString
	host := wapLinkReturnLatestServer(p, "HTTP_HOST")
	if host == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.ClearCookie != nil, "latest gourl sid cookie")
	wapBookActionMustError(p.ClearCookie(concatWAPGateText(x("sid"), wapPaginationSplit(host, '.')[0])))
	if s.Record == nil || s.Record.RedirectURL == nil {
		return legacy.ErrCLRNullString
	}
	if !textEqual(s.Record.RedirectURL, "") {
		wapLinkNeed(p.StartsWith != nil, "latest gourl redirectURL.StartsWith")
		if wapBookActionMust(p.StartsWith(s.Record.RedirectURL, x("/"))) || wapBookActionMust(p.StartsWith(s.Record.RedirectURL, x("http"))) {
			return wapLinkReturnLatestRedirect(p, s.Record.RedirectURL.Replace("&amp;", "&"))
		}
	}
	if textEqual(s.GoFlag, "1") {
		return wapLinkReturnLatestRedirect(p, concatWAPGateText(p.Targets.list, x("?siteid="), s.SiteID, x("&classid="), s.GoClassID))
	}
	return wapLinkReturnLatestRedirect(p, concatWAPGateText(p.Targets.home, x("?siteid="), s.SiteID))
}

func loadWAPLinkReturnLatestCore(s *WAPLinkReturnLatestState, p WAPLinkReturnLatestSteps) (err error) {
	defer func() {
		if value := recover(); value != nil {
			if failure, ok := value.(wapBookActionFailure); ok {
				err = failure.err
			} else {
				panic(value)
			}
		}
		if err != nil && !errors.Is(err, ErrWAPLinkPending) && !errors.Is(err, ErrWAPLinkReturnLatestRedirected) && (p.IsPending == nil || !p.IsPending(err)) && (p.IsTerminal == nil || !p.IsTerminal(err)) {
			s.SiteID, err = legacy.TextFromString("1000"), nil
		}
	}()
	x := legacy.TextFromString
	wapLinkNeed(p.QueryGet != nil, "latest gourl QueryString.Get(id)")
	s.ID = concatWAPGateText(wapBookActionMust(p.QueryGet(x("id"))), x("_"))
	parts := wapPaginationSplit(s.ID, '_')
	s.SiteID, s.LinkID = parts[0], parts[1]
	wapLinkNeed(p.IsNumeric != nil, "latest gourl IsNumeric")
	if !wapBookActionMust(p.IsNumeric(s.SiteID)) {
		s.SiteID = x("0")
	}
	if !wapBookActionMust(p.IsNumeric(s.LinkID)) {
		s.LinkID = x("0")
	}
	wapLinkNeed(p.SessionSet != nil, "latest gourl Session KL_FROM_LINKID")
	wapBookActionMustError(p.SessionSet(x("KL_FROM_LINKID"), s.LinkID))
	s.ID = s.LinkID
	ip := wapLinkReturnLatestServer(p, "REMOTE_ADDR")
	if textEqual(ip, "") {
		ip = wapLinkReturnLatestServer(p, "HTTP_X_FORWARDED_FOR")
	}
	wapLinkNeed(p.CounterConnection != nil, "latest gourl counter connection")
	connection := wapBookActionMust(p.CounterConnection(s.InstanceName))
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	wapLinkNeed(p.Increment != nil, "latest gourl unconditional book_re")
	wapBookActionMust(p.Increment(connection, id))
	wapLinkNeed(p.NewLink != nil, "latest gourl new link BLL")
	owner := wapBookActionMust(p.NewLink(s.InstanceName))
	id = wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	wapLinkNeed(p.GetModel != nil, "latest gourl GetModel")
	s.Record = wapBookActionMust(p.GetModel(owner, id))
	if s.Record == nil {
		return wapLinkReturnLatestRedirect(p, concatWAPGateText(p.Targets.home, x("?siteid="), s.SiteID))
	}
	if s.Record.ID != id || s.Record.ClassID < 0 {
		return fmt.Errorf("%w: latest gourl loaded record identity", ErrWAPLinkPending)
	}
	capturedID, capturedClassID := s.Record.ID, s.Record.ClassID
	count := wapLinkReturnLatestPrepareCount(s, p, ip)
	wapLinkNeed(p.SaveCount != nil, "latest gourl Count.SaveCount")
	wapBookActionMustError(p.SaveCount(count))
	if s.Record.ID != capturedID || s.Record.ClassID != capturedClassID {
		return fmt.Errorf("%w: latest gourl captured record changed", ErrWAPLinkPending)
	}
	wapLinkNeed(p.ClassConnection != nil, "latest gourl class connection")
	connection = wapBookActionMust(p.ClassConnection(s.InstanceName))
	wapLinkNeed(p.ReadClass != nil, "latest gourl class dataset")
	row := wapBookActionMust(p.ReadClass(connection, capturedClassID))
	if row != nil {
		if row.ID != capturedClassID {
			return fmt.Errorf("%w: latest gourl captured class identity", ErrWAPLinkPending)
		}
		wapLinkNeed(p.Int64Text != nil, "latest gourl classid.ToString")
		s.GoClassID = wapBookActionMust(p.Int64Text(row.ID))
		s.GoFlag = row.SmallImage
		wapLinkNeed(p.SiteDefault != nil, "latest gourl GetSiteDefault")
		s.GoFlag = wapBookActionMust(p.SiteDefault(s.GoFlag, 5))
	}
	return nil
}

func wapLinkReturnLatestPrepareCount(s *WAPLinkReturnLatestState, p WAPLinkReturnLatestSteps, ip legacy.Text) WAPLinkReturnLatestCount {
	x := legacy.TextFromString
	start := x("")
	wapLinkNeed(p.SessionGet != nil, "latest gourl userStartTime_link")
	_, exists, err := p.SessionGet(x("userStartTime_link"))
	wapBookActionMustError(err)
	if exists {
		var found bool
		start, found, err = p.SessionGet(x("userStartTime_link"))
		wapBookActionMustError(err)
		if !found || start == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
	} else {
		wapLinkNeed(p.NowText != nil && p.SessionSet != nil, "latest gourl session start clock")
		value := wapBookActionMust(p.NowText())
		wapBookActionMustError(p.SessionSet(x("userStartTime_link"), value))
	}
	mobile := x("")
	if wapLinkReturnLatestServer(p, "x-up-calling-line-id") != nil {
		mobile = wapLinkReturnLatestServer(p, "x-up-calling-line-id")
	}
	guid := x("")
	wapLinkNeed(p.GUIDCookie != nil, "latest gourl Request.Cookies GUID")
	_, exists, err = p.GUIDCookie()
	wapBookActionMustError(err)
	if exists {
		var found bool
		guid, found, err = p.GUIDCookie()
		wapBookActionMustError(err)
		if !found {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
	}
	wapLinkNeed(p.Left != nil, "latest gourl WapTool.left")
	guid = wapBookActionMust(p.Left(guid, 16))
	if textEqual(guid, "") {
		wapLinkNeed(p.NewGUID != nil && p.GUIDStamp != nil, "latest gourl GUID clock")
		newGUID := wapBookActionMust(p.NewGUID())
		prefix := wapBookActionMust(p.Left(newGUID, 8))
		guid = concatWAPGateText(prefix, wapBookActionMust(p.GUIDStamp()))
		wapLinkNeed(p.ExpireGUIDOneYear != nil, "latest gourl GUID expires")
		wapBookActionMustError(p.ExpireGUIDOneYear())
		wapLinkNeed(p.SetGUIDValue != nil, "latest gourl GUID value")
		wapBookActionMustError(p.SetGUIDValue(guid))
	}
	wapLinkNeed(p.MapRoot != nil && p.CityMapPath != nil && p.LocateCity != nil, "latest gourl IPLocation root/city")
	mapRoot := wapBookActionMust(p.MapRoot())
	cityPath := wapBookActionMust(p.CityMapPath(mapRoot))
	city := wapBookActionMust(p.LocateCity(cityPath, ip))
	count := WAPLinkReturnLatestCount{SiteID: wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.SiteID)), LinkID: s.Record.ID}
	wapLinkNeed(p.RequestURL != nil, "latest gourl GetUrl")
	count.URL = wapBookActionMust(p.Left(wapBookActionMust(p.RequestURL()), 300))
	count.Referer = wapBookActionMust(p.Left(wapLinkReturnLatestServer(p, "HTTP_REFERER"), 300))
	count.UA = wapBookActionMust(p.Left(wapLinkReturnLatestServer(p, "HTTP_USER_AGENT"), 100))
	count.IP, count.UserStartTime = ip, start
	count.Root = wapBookActionMust(p.MapRoot())
	count.Host = wapLinkReturnLatestServer(p, "HTTP_HOST")
	count.Platform, count.Mobile, count.GUID, count.City = x("wap"), mobile, guid, city
	wapLinkNeed(p.Int64Text != nil, "latest gourl model classid.ToString")
	count.ClassID = wapBookActionMust(p.Int64Text(s.Record.ClassID))
	count.Title = s.Record.Title
	return count
}

func wapLinkReturnLatestServer(p WAPLinkReturnLatestSteps, key string) legacy.Text {
	wapLinkNeed(p.ServerVariable != nil, "latest gourl ServerVariables "+key)
	return wapBookActionMust(p.ServerVariable(legacy.TextFromString(key)))
}

func wapLinkReturnLatestRedirect(p WAPLinkReturnLatestSteps, target legacy.Text) error {
	wapLinkNeed(p.Redirect != nil, "latest gourl Response.Redirect")
	if err := p.Redirect(target); err != nil {
		// A native transport terminal marks an already-issued redirect. Keep
		// it out of the original ordinary-exception catch in the inner core.
		if p.IsTerminal != nil && p.IsTerminal(err) {
			return err
		}
		return fmt.Errorf("%w: redirect: %w", ErrWAPLinkPending, err)
	}
	return ErrWAPLinkReturnLatestRedirected
}
