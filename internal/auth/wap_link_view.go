package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPLinkViewState struct {
	*WAPLoadBodyState
	InstanceName, ID, Action, LPage, Vote, Content, ERROR              legacy.Text
	ShowPage, AutoCheck, ShowLink, DownLink, HTTPStartURL, LatestBuju2 legacy.Text
	LatestBuju2Raw                                                     legacy.Text
	Book                                                               *WAPLinkModel
	Ad                                                                 *WAPAdShowModel
	HTML                                                               *legacy.Text
	TotalPage, PageSize, CurrentPage, K                                int32
}

func NewWAPLinkViewState(instance legacy.Text) *WAPLinkViewState {
	x := legacy.TextFromString
	html := legacy.Text{}
	return &WAPLinkViewState{WAPLoadBodyState: newWAPBaseState(), InstanceName: instance,
		ID: x("0"), Action: x(""), LPage: x(""), Vote: x(""), Content: x(""), ERROR: x(""),
		ShowPage: x(""), AutoCheck: x(""), ShowLink: x(""), DownLink: x(""), HTTPStartURL: x(""),
		Book: &WAPLinkModel{}, Ad: &WAPAdShowModel{}, HTML: &html, PageSize: 1000, CurrentPage: 1}
}

type WAPLinkViewSteps struct {
	RequestValue, FormGet func(legacy.Text) (legacy.Text, error)
	IsNumeric             func(legacy.Text) (bool, error)
	Query                 func() (legacy.Text, error)
	Charge                func(legacy.Text, legacy.Text, legacy.Text) error
	ArrayPart             func(legacy.Text, int64) (legacy.Text, error)
	Trim, Lower           func(legacy.Text) (legacy.Text, error)
	NewLink, NewAd        func(legacy.Text) (any, error)
	Flag                  func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	IndexOf               WAPCultureIndexOf
	UpdateSQL             func(legacy.Text) error
	GetModel              func(any, int64) (*WAPLinkModel, error)
	AdModel               func(any, legacy.Text) (*WAPAdShowModel, error)
	Int64Text             func(int64) (legacy.Text, error)
	ShowTip               func(legacy.Text, legacy.Text) error
	Redirect, Visit       func(legacy.Text) error
	ExceptionString       func(error) (legacy.Text, error)
	IsPending, IsTerminal func(error) bool
	Latest                bool
	GetLatestModel        func(any, int64) (*WAPLinkModel, error)
	CharReplace           func(legacy.Text, legacy.Text) (legacy.Text, error)
}

func LoadWAPLinkView(s *WAPLinkViewState, base WAPHomepageSteps, p WAPLinkViewSteps) error {
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	continued, err := loadWAPLifecycle(s.WAPLoadBodyState, base.Bootstrap, base.Input, base.Defaults, base.Body, base.Class, base.Completion)
	if err != nil || !continued {
		return err
	}
	return LoadWAPLinkViewPage(s, p)
}

// LoadWAPLinkViewLatest is a separately selected entry point. It keeps the
// latest page-load order while selecting the full model and HTML layout input.
func LoadWAPLinkViewLatest(s *WAPLinkViewState, base WAPHomepageSteps, p WAPLinkViewSteps) error {
	p.Latest = true
	return LoadWAPLinkView(s, base, p)
}

func LoadWAPLinkViewLatestPage(s *WAPLinkViewState, p WAPLinkViewSteps) error {
	p.Latest = true
	return LoadWAPLinkViewPage(s, p)
}

func LoadWAPLinkViewPage(s *WAPLinkViewState, p WAPLinkViewSteps) (err error) {
	defer wapBookActionRecover(&err)
	if s == nil || s.WAPLoadBodyState == nil {
		return legacy.ErrCLRNullString
	}
	x, cat := legacy.TextFromString, concatWAPGateText
	read := func(fn func(legacy.Text) (legacy.Text, error), key string) legacy.Text {
		wapLinkNeed(fn != nil, key)
		return wapBookActionMust(fn(x(key)))
	}
	s.Action = read(p.RequestValue, "action")
	s.ID = read(p.RequestValue, "id")
	wapLinkNeed(p.IsNumeric != nil, "IsNumeric(id)")
	if !wapBookActionMust(p.IsNumeric(s.ID)) {
		s.ID = x("0")
	}
	s.LPage = read(p.RequestValue, "lpage")
	if p.Latest && textEqual(s.LPage, "") {
		s.LPage = x("1")
	}
	s.Vote = read(p.FormGet, "vote")
	// Charging and slot7 Trim are outside Book_View's catch.
	wapLinkNeed(p.Query != nil && p.Charge != nil, "CheckUserViewSubMoney")
	key := cat(x("LIN"), s.ID)
	url := wapBookActionMust(p.Query())
	wapBookActionMustError(p.Charge(key, url,
		cat(s.LinkPaths.ListPagePath(), x("?action="), s.Action, x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID)))
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.ArrayPart != nil && p.Trim != nil, "downLink slot7.Trim")
	s.DownLink = wapBookActionMust(p.Trim(wapBookActionMust(p.ArrayPart(s.Class.SmallImg, 7))))
	if p.Latest {
		wapLinkNeed(p.ArrayPart != nil, "View buju2 slot11")
		s.LatestBuju2Raw = wapBookActionMust(p.ArrayPart(s.Class.SmallImg, 11))
		s.LatestBuju2 = s.LatestBuju2Raw
		if textEqual(s.LatestBuju2, "") {
			s.LatestBuju2 = x("0")
		}
	}
	inner := loadWAPLinkViewCaught(s, p)
	if inner == nil || wapBookListUnfinished(inner, p.IsPending) || (p.IsTerminal != nil && p.IsTerminal(inner)) {
		return inner
	}
	if p.ExceptionString == nil {
		return fmt.Errorf("%w: Book_View Exception.ToString", ErrWAPLinkPending)
	}
	s.ERROR, err = p.ExceptionString(inner)
	return err
}

func loadWAPLinkViewCaught(s *WAPLinkViewState, p WAPLinkViewSteps) (err error) {
	defer wapBookActionRecover(&err)
	x, cat := legacy.TextFromString, concatWAPGateText
	if s.Class == nil {
		return legacy.ErrCLRNullString
	}
	parts := wapPaginationSplit(cat(s.Class.SmallImg, x("||||||")), '|')
	s.ShowPage, s.AutoCheck, s.ShowLink = parts[0], parts[1], parts[2]
	if textEqual(s.ShowPage, "") {
		s.ShowPage = x("1")
	}
	wapLinkNeed(p.NewLink != nil, "new link BLL")
	owner := wapBookActionMust(p.NewLink(s.InstanceName))
	wapLinkNeed(p.Flag != nil && p.IndexOf != nil, "original fcount flag")
	oldFlag := wapBookActionMust(p.Flag(s.SiteID, s.UserID, s.IP))
	update := func(command legacy.Text) {
		wapLinkNeed(p.UpdateSQL != nil, "MainBll.UpdateSQL")
		wapBookActionMustError(p.UpdateSQL(command))
	}
	setFlag := func(marker string) {
		// Both independent SETs use the same initially read flag. The vote SET
		// intentionally overwrites this request's newly written LINK marker.
		update(cat(x("update [fcount] set SubMoneyFlag='"), oldFlag, x(marker), s.ID,
			x(",' where fip='"), s.IP, x("' and fuserid="), s.SiteID, x(" and userid="), s.UserID))
	}
	if wapBookActionMust(p.IndexOf(oldFlag, cat(x("LINK"), s.ID))) < 0 {
		update(cat(x("update wap_link set book_click=book_click+1 where id="), s.ID))
		setFlag("LINK")
	}
	if textEqual(s.Vote, "yes") && wapBookActionMust(p.IndexOf(oldFlag, cat(x("LKVT"), s.ID))) < 0 {
		update(cat(x("update wap_link set smalltype=smalltype+1 where id="), s.ID))
		setFlag("LKVT")
	}
	back := cat(s.LinkPaths.ListPagePath(), x("?action="), s.Action, x("&amp;siteid="), s.SiteID,
		x("&amp;classid="), s.ClassID, x("&amp;page="), s.LPage)
	id := wapBookActionMust(legacy.ParseCLRInt64ZhCN(s.ID))
	if wapNullModelReference(owner) {
		return legacy.ErrCLRNullString
	}
	if p.Latest {
		wapLinkNeed(p.GetLatestModel != nil, "link.GetLatestModel")
		s.Book = wapBookActionMust(p.GetLatestModel(owner, id))
	} else {
		wapLinkNeed(p.GetModel != nil, "link.GetModel")
		s.Book = wapBookActionMust(p.GetModel(owner, id))
	}
	tip, target := "", back
	if s.Book == nil {
		tip = "\u5df2\u5220\u9664\uff01\u6216\u4e0d\u5b58\u5728\uff01"
	} else if s.Book.Hidden == 1 {
		tip = "\u6b63\u5728\u5ba1\u6838\u4e2d\uff01"
	} else {
		wapLinkNeed(p.Int64Text != nil, "book_classid.ToString")
		if !textEqual(wapBookActionMust(p.Int64Text(s.Book.ClassID)), s.ClassID.String()) {
			tip, target = "\u680f\u76eeID\u5bf9\u4e0d\u4e0a\uff01\u53ef\u80fd\u6ca1\u6709\u4f20classid\u503c\uff01", x("")
		}
	}
	if tip != "" {
		wapLinkNeed(p.ShowTip != nil, "ShowTipInfo")
		wapBookActionMustError(p.ShowTip(x(tip), target))
	}
	if s.Book == nil {
		return legacy.ErrCLRNullString
	}
	wapLinkNeed(p.Lower != nil, "book_pub.ToLower")
	needle := "http://"
	if p.Latest {
		needle = "http"
	}
	if wapBookActionMust(p.IndexOf(wapBookActionMust(p.Lower(s.Book.Pub)), x(needle))) < 0 {
		s.Book.Pub = cat(x("http://"), s.Book.Pub)
	}
	if s.WML == nil {
		return legacy.ErrCLRNullString
	}
	s.WML.Title, s.WML.ID = s.Book.Title, s.Book.ID
	s.HTTPStartURL = cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID,
		x("&amp;classid="), s.ClassID, x("&amp;lpage="), s.LPage, x("&amp;sid="), s.SID)
	if p.Latest {
		s.HTTPStartURL = cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action, x("&amp;siteid="), s.SiteID,
			x("&amp;classid="), s.ClassID, x("&amp;lpage="), s.LPage)
	}
	wapLinkNeed(p.NewAd != nil && p.AdModel != nil, "link advertisement")
	adOwner := wapBookActionMust(p.NewAd(s.InstanceName))
	if wapNullModelReference(adOwner) {
		return legacy.ErrCLRNullString
	}
	s.Ad = wapBookActionMust(p.AdModel(adOwner, cat(x(" and systype='link' and siteid="), s.SiteID)))
	s.Content = s.Book.Content
	if p.Latest {
		wapLinkNeed(p.CharReplace != nil, "CharReplaceToChar")
		s.Content = wapBookActionMust(p.CharReplace(s.SiteID, s.Content))
	}
	if textEqual(s.ShowPage, "0") {
		wapLinkNeed(p.Redirect != nil, "Response.Redirect(g)")
		wapBookActionMustError(p.Redirect(cat(s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.GoPagePath()), x("?siteid="), s.SiteID,
			x("&url="), s.Book.Pub.Replace("&amp;", "&"))))
	} else if p.Latest && textEqual(s.ShowPage, "2") {
		wapLinkNeed(p.Redirect != nil, "Response.Redirect(book_pub)")
		wapBookActionMustError(p.Redirect(s.Book.Pub.Replace("&amp;", "&")))
	}
	wapLinkNeed(p.Visit != nil, "VisiteCount")
	if p.Latest {
		return p.Visit(cat(x("\u6d4f\u89c8:<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action,
			x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;id="), s.ID, x("\">"), s.Book.Title, x("</a>")))
	}
	return p.Visit(cat(x("\u6b63\u5728\u6d4f\u89c8:<a href=\""), s.LinkPaths.URL(s.HTTPStart, s.LinkPaths.ViewPagePath()), x("?action="), s.Action,
		x("&amp;siteid="), s.SiteID, x("&amp;classid="), s.ClassID, x("&amp;id="), s.ID, x("&amp;sid=[sid]\">"), s.Book.Title, x("</a>")))
}
