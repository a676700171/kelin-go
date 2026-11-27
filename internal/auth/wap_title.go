package auth

import (
	"errors"
	"slices"
	"strconv"
	"time"

	"kelin-go/internal/legacy"
)

var (
	ErrWAPTitleIndex  = errors.New("original GetTitle dataset/array index out of range")
	ErrWAPTitleColumn = errors.New("original GetTitle dataset column was not found")
)

// Cells are the original DataRow value.ToString() results, not HTML-escaped
// strings. A nil dataset, no tables, no rows, and DBNull (empty Text) differ.
type WAPTitleDataset struct{ Tables [][]map[string]legacy.Text }

type WAPTitleSteps struct {
	IndexOf     WAPCultureIndexOf
	IndexOfFrom WAPIndexOfFrom
	Query       func(legacy.Text) (*WAPTitleDataset, error)
	Special     func(string, []legacy.Text) (legacy.Text, error)
	ShowImage   func(legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	OnlineCount func(legacy.Text, legacy.Text) (legacy.Text, error)
	MobileOS    func(legacy.Text) (legacy.Text, error)
	ParseDate   func(legacy.Text) (time.Time, error)
	FormatDate  func(string, time.Time) (legacy.Text, error)
	LayoutDate  bool
	// Opt-in front-end BBS layout links; nil retains the original renderer.
	ReferenceBBSLinks func() (legacy.Text, error)
	// GetTitle2 samples sort 5 BBS titles from 100 rows; old GetTitle uses 50.
	ReferenceBBSRandomPool bool
	Lower                  func(legacy.Text) (legacy.Text, error)
	StartsWith             func(legacy.Text, legacy.Text) (bool, error)
	Site                   func(*WAPWMLContext) (any, error)
	UploadPath             func(any) (legacy.Text, error)
	Stars                  func(int64, int64, legacy.Text, legacy.Text, legacy.Text) (legacy.Text, error)
	ObserveCell            func(int, string, legacy.Text) error
	ObserveNumber          func(legacy.Text, bool) error
}

type wapTitleRun struct {
	in                      WAPTitleInput
	p                       WAPTitleSteps
	module, selector        legacy.Text
	count, sort, size, mode legacy.Text
	where, sql, output      legacy.Text
}

func wapTitleLiteral(s string) legacy.Text      { return legacy.TextFromString(s) }
func wapTitleJoin(v ...legacy.Text) legacy.Text { return concatWAPGateText(v...) }
func wapTitleDecimal(n int32) legacy.Text       { return wapTitleLiteral(strconv.FormatInt(int64(n), 10)) }

func wapTitleInt32(v legacy.Text) int32 {
	if v == nil {
		return 0
	} // Convert.ToInt32((string)null)
	n := wapUBBMust(legacy.ParseInt64(v.String()))
	if n < -2147483648 || n > 2147483647 {
		panic(wapUBBFailure{legacy.ErrCLROverflow})
	}
	return int32(n)
}

func (r *wapTitleRun) numeric(v legacy.Text) bool {
	_, err := legacy.ParseInt64(v.String())
	valid := v != nil && err == nil
	if r.p.ObserveNumber != nil {
		wapUBBCheck(r.p.ObserveNumber(v, valid))
	}
	return valid
}

func (r *wapTitleRun) index(v legacy.Text, s string) int {
	if v == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	if r.p.IndexOf == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	return wapUBBMust(r.p.IndexOf(v, wapTitleLiteral(s)))
}

func (r *wapTitleRun) special(name string, values ...legacy.Text) legacy.Text {
	if r.p.Special == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	return wapUBBMust(r.p.Special(name, values))
}

func (r *wapTitleRun) long(v legacy.Text) int64 { return wapUBBMust(legacy.ParseInt64(v.String())) }
func (r *wapTitleRun) change(old, value string) { r.sql = r.sql.Replace(old, value) }
func (r *wapTitleRun) add(s string)             { r.sql = wapTitleJoin(r.sql, wapTitleLiteral(s)) }

// GetWAPTitle restores the original complete dispatcher, SQL assembly and
// common row renderer. Content/DAL/culture dependencies must be explicitly
// bound; the original local content catch cannot disguise missing adapters.
func GetWAPTitle(in WAPTitleInput, p WAPTitleSteps) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			f, ok := caught.(wapUBBFailure)
			if !ok {
				panic(caught)
			}
			result, err = nil, f.err
		}
	}()
	r := wapTitleRun{in: in, p: p, where: wapTitleLiteral(""), output: wapTitleLiteral("")}
	prefix := wapUBBMust(ParseWAPTitlePrefix(in.Definition, WAPTitlePrefixSteps{IndexOfFrom: p.IndexOfFrom}))
	r.module, r.selector = prefix.Module, prefix.Arguments
	if textEqual(r.module, "") || textEqual(r.module, "rss") || textEqual(r.selector, "") {
		return r.output, nil
	}
	args := splitWAPTitleUnits(wapTitleJoin(r.selector, wapTitleLiteral("_____")), '_')
	r.selector, r.count, r.sort, r.size, r.mode = args[0], args[1], args[2], args[3], args[4]
	if !r.numeric(r.mode) {
		r.mode = wapTitleLiteral("0")
	}
	common := func() []legacy.Text {
		return []legacy.Text{in.Ver, in.Lang, r.selector, r.count, r.sort, r.size, in.SiteID, in.HTTPStart, in.SID}
	}
	if textEqual(r.module, "games") {
		return r.special("e9", common()...), nil
	}
	if textEqual(r.count, "") || !r.numeric(r.count) {
		r.count = wapTitleLiteral("1")
	}
	n := wapTitleInt32(r.count)
	if n > 99 {
		return r.special("a6", r.module, r.selector, wapTitleDecimal(n), r.sort, r.size, in.SiteID), nil
	}
	if n > 20 {
		n = 20
	}
	if textEqual(r.sort, "") || !r.numeric(r.sort) {
		r.sort = wapTitleLiteral("0")
	}
	if textEqual(r.size, "") || !r.numeric(r.size) {
		r.size = wapTitleLiteral("0")
	}
	compound := false
	if r.index(r.selector, "-") > 0 {
		compound = true
		values := splitWAPTitleUnits(r.selector, '-')
		lo, hi := values[0], values[1]
		if r.numeric(lo) {
			lo = wapTitleDecimal(wapTitleInt32(lo) - 1)
		} else {
			lo = wapTitleLiteral("0")
		}
		if r.numeric(hi) {
			hi = wapTitleDecimal(wapTitleInt32(hi) + 1)
		} else {
			hi = wapTitleLiteral("0")
		}
		r.where = wapTitleJoin(wapTitleLiteral("   (book_classid > "), lo, wapTitleLiteral(" and  book_classid < "), hi, wapTitleLiteral(") "))
	}
	if r.index(r.selector, "|") > 0 {
		compound = true
		for _, v := range splitWAPTitleUnits(r.selector, '|') {
			if r.numeric(v) && !textEqual(v, "") {
				r.where = wapTitleJoin(r.where, v, wapTitleLiteral(","))
			}
		}
		r.where = wapTitleJoin(wapTitleLiteral(" book_classid in ("), r.where, wapTitleLiteral(") ")).Replace(",)", ")")
	}
	if !compound {
		if !textEqual(r.selector, "") && r.numeric(r.selector) {
			r.where = wapTitleJoin(wapTitleLiteral(" book_classid="), r.selector)
		} else {
			r.selector, r.where = wapTitleLiteral("0"), wapTitleLiteral("")
		}
	}
	switch r.module.String() {
	case "users":
		return r.special("c9", common()...), nil
	case "novel":
		return r.special("b9", common()...), nil
	case "section":
		return r.special("a9", common()...), nil
	case "getwml":
		return r.special("a3", in.Ver, r.selector, in.SID), nil
	case "online":
		if p.OnlineCount == nil {
			return nil, ErrWAPTitlePending
		}
		href := wapTitleJoin(in.HTTPStart, wapTitleLiteral("bbs/onlist.aspx?siteid="), in.SiteID, wapTitleLiteral("&amp;classid="), r.selector)
		var head legacy.Text
		if textEqual(in.Ver, "0") {
			head = wapTitleJoin(wapTitleLiteral("<a href=\"javascript:alert('UBB\u65b9\u5f0f\u94fe\u63a5\u81f3:"), href, wapTitleLiteral("&amp;sid="), in.SID, wapTitleLiteral("\u8bf7\u7528\u624b\u673a\u6216IE\u8bbf\u95ee\uff01');\">"))
		} else {
			head = wapTitleJoin(wapTitleLiteral("<a href=\""), href, wapTitleLiteral("&amp;sid=[sid]\">"))
		}
		return wapTitleJoin(head, wapUBBMust(p.OnlineCount(r.selector, in.SiteID)), wapTitleLiteral("</a>")), nil
	}
	// n limits the delegated large-count path only. The ordinary TOP text is
	// deliberately the ORIGINAL count, even when n was locally capped to 20.
	r.prepareSQL()
	r.render()
	return r.output, nil
}

func (r *wapTitleRun) prepareSQL() {
	t := wapTitleLiteral
	base := func(columns string, table legacy.Text, predicate string) {
		r.sql = wapTitleJoin(t("select top "), r.count, t(" "+columns+" from "), table, t(" where "+predicate))
	}
	site := func() { r.sql = wapTitleJoin(r.sql, r.in.SiteID) }
	condition := func(space string, field string) {
		if !textEqual(r.selector, "0") {
			r.sql = wapTitleJoin(r.sql, t(space), r.where.Replace("book_classid", field))
		}
	}
	active := textEqual(r.module, "linkactive")
	module := r.module.String()
	switch module {
	case "linkactive":
		base("userid,book_classid,id,book_title", t("wap_link"), "userid=")
		site()
		if !textEqual(r.selector, "0") {
			r.sql = wapTitleJoin(r.sql, t(" and "), r.where)
		}
		r.add(" and ishidden=0 order by last_time  desc")
		r.module = t("link")
	case "bbstopic":
		r.module = t("bbs")
		base("userid,book_classid,id,book_title", t("wap_bbs"), "ischeck=0 and userid=")
		site()
		if textEqual(r.selector, "0") {
			r.add(" and topic>0 ")
		} else {
			condition(" and  ", "topic")
		}
	case "article":
		base("userid,book_classid,id,book_title,book_date,classname", t("wap_book_view"), "ischeck=0 and userid=")
		site()
		condition(" and ", "book_classid")
	case "download":
		base("*", t("wap_download_view"), "ischeck=0 and userid=")
		site()
		condition(" and ", "book_classid")
	case "adlink":
		base("userid,book_classid,id,book_title,book_date,classname", t("wap_adlink_view"), "ischeck=0 ")
		condition(" and ", "book_classid")
	case "picture", "album":
		base("userid,book_classid,id,book_title,book_img,book_date,classname", t("wap_"+module+"_view"), "book_img is not null and ischeck=0 and userid=")
		site()
		condition("  and ", "book_classid")
	case "chat":
		base("nickname,classid as book_classid,content", t("wap_room"), " siteid=")
		site()
		condition("  and ", "classid")
	default:
		columns, table := "userid,book_classid,id,book_title", wapTitleJoin(t("wap_"), r.module)
		if r.long(r.mode) > 0 {
			columns += ",book_date,classname"
			table = wapTitleJoin(table, t("_view"))
		}
		base(columns, table, "ischeck=0 and userid=")
		site()
		condition(" and ", "book_classid")
	}
	if !active {
		switch r.sort.String() {
		case "1":
			r.add("  order by id desc ")
			if module == "download" {
				r.change("by id desc", "by book_date desc,id desc")
			}
		case "2":
			r.add("  order by book_click desc ")
		case "3":
			r.add("  and book_good=1 order by id desc ")
		case "4":
			r.add("  and book_top=1 order by id desc ")
			if textEqual(r.module, "bbs") {
				r.change("book_top=1", "book_top in(1,2)")
			}
		case "5":
			limit := 50
			if r.p.ReferenceBBSRandomPool && textEqual(r.module, "bbs") {
				limit = 100
			}
			r.randomSQL(limit, true)
		case "6":
			r.add("  order by book_re desc ")
		case "7":
			r.add("  order by redate desc ")
		case "8":
			r.add("  and book_recommend=1 order by id desc ")
		default:
			r.randomSQL(20, true)
		}
	}
	if textEqual(r.module, "link") {
		r.change("ischeck=0", "ishidden=0")
	}
	if textEqual(r.module, "wabao") {
		r.change("userid", "siteid")
		r.change("siteid,", "siteid as userid,")
	}
	if textEqual(r.module, "rizhi") {
		r.change("ischeck=0", "ischeck=0 and ishidden=0 and book_type=1")
	}
	if textEqual(r.module, "weibo") {
		r.change("ischeck=0", "ischeck=0 and ishidden=0 and book_type=0")
		r.change("weibo", "rizhi")
		r.module = t("rizhi")
	}
	if textEqual(r.module, "hotel") || textEqual(r.module, "airplane") {
		r.change("userid", "siteid")
		r.change("siteid,", "siteid as userid,")
		r.change(",book_classid", ",classid as book_classid")
		if textEqual(r.module, "hotel") {
			r.change("book_title", "name as book_title")
		} else {
			r.change("book_title", "(planeNum+'.'+planeltd) as book_title")
		}
		r.change("book_click", "hits")
		r.change("book_good", "isgood")
		r.change("book_classid=", "classid=")
	}
	if textEqual(r.module, "guangbo") {
		r.change("userid", "siteid")
		r.change("siteid,", "siteid as userid,nickname,")
		r.change("ischeck=0", "ischeck=0 and DATEDIFF(dd, GETDATE(),endtime) > 0")
	}
	if textEqual(r.module, "yuehui") {
		base("siteid as userid,classid as book_classid,id,yh_title as book_title", t("wap_yuehui"), "ischeck=0 and siteid=")
		site()
		condition(" and ", "classid")
		switch r.sort.String() {
		case "1":
			r.add(" order by id desc ")
		case "2":
			r.add(" order by yh_click desc ")
		case "3":
			r.add(" and yh_good=1 order by id desc ")
		case "5":
			r.randomSQL(50, false)
		default:
			r.randomSQL(20, false)
		}
	}
	if textEqual(r.module, "dl") {
		if r.in.SID == nil {
			panic(wapUBBFailure{legacy.ErrCLRNullString})
		}
		values := splitWAPTitleUnits(r.in.SID, '-')
		os := t("0")
		if len(values) > 4 {
			os = values[4]
		}
		r.change("wap_dl", "wap_download")
		if !textEqual(os, "0") {
			if r.p.MobileOS == nil {
				panic(wapUBBFailure{ErrWAPTitlePending})
			}
			os = wapUBBMust(r.p.MobileOS(os))
			if !textEqual(os, "") {
				r.sql = replaceWAPMessageText(r.sql, "ischeck=0", wapTitleJoin(t("ischeck=0 and book_img like '%"), os, t("%' ")))
			}
		}
		r.module = t("download")
	}
}

func (r *wapTitleRun) randomSQL(limit int, leading bool) {
	prefix := "select top "
	if leading {
		prefix = " select top "
	}
	inner := r.sql.Replace("top "+r.count.String(), "top "+strconv.Itoa(limit))
	r.sql = wapTitleJoin(wapTitleLiteral(prefix), r.count, wapTitleLiteral(" * from ("), inner, wapTitleLiteral(" order by id desc) t order by newid() "))
}

func (r *wapTitleRun) image(value legacy.Text) legacy.Text {
	if r.p.ShowImage == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	return wapUBBMust(r.p.ShowImage(value, r.size, r.module))
}

func (r *wapTitleRun) date(value legacy.Text, format string) legacy.Text {
	if r.p.ParseDate == nil || r.p.FormatDate == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	return wapUBBMust(r.p.FormatDate(format, wapUBBMust(r.p.ParseDate(value))))
}

// These are the three literal zh-CN formats in GetTitle, not a general CLR
// DateTime formatter. DateTime.Parse must still be bound independently.
func FormatWAPTitleDate(format string, date time.Time) (legacy.Text, error) {
	d := date.In(legacy.Shanghai())
	var value string
	switch format {
	case "{0:MM-dd}":
		value = d.Format("01-02")
	case "{0:yyyy-MM-dd}":
		value = d.Format("2006-01-02")
	case "{0:yyy-MM-dd}":
		value = strconv.Itoa(d.Year())
		for len(value) < 3 {
			value = "0" + value
		}
		value += d.Format("-01-02")
	default:
		return nil, ErrWAPTitlePending
	}
	return wapTitleLiteral(value), nil
}

func (r *wapTitleRun) render() {
	defer func() {
		if caught := recover(); caught != nil {
			f, ok := caught.(wapUBBFailure)
			if !ok || errors.Is(f.err, ErrWAPTitlePending) {
				panic(caught)
			}
			if r.output == nil {
				r.output = wapTitleLiteral("")
			}
		}
	}()
	if r.p.Query == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	data := wapUBBMust(r.p.Query(r.sql))
	if data == nil {
		return
	}
	if len(data.Tables) == 0 {
		panic(wapUBBFailure{ErrWAPTitleIndex})
	}
	for i, row := range data.Tables[0] {
		cell := func(name string) legacy.Text {
			value, exists := row[name]
			if !exists {
				panic(wapUBBFailure{ErrWAPTitleColumn})
			}
			if value == nil {
				panic(wapUBBFailure{legacy.ErrCLRNullString})
			}
			if r.p.ObserveCell != nil {
				wapUBBCheck(r.p.ObserveCell(i, name, value))
			}
			return value
		}
		r.renderRow(i+1, cell)
	}
}

func (r *wapTitleRun) renderRow(number int, cell func(string) legacy.Text) {
	if r.renderReferenceBBSTitleRow(number, cell) {
		return
	}
	t := wapTitleLiteral
	appendText := func(values ...legacy.Text) { r.output = wapTitleJoin(append([]legacy.Text{r.output}, values...)...) }
	link := func() legacy.Text {
		href := wapTitleJoin(r.in.HTTPStart, r.module, t("/book_view.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t("&amp;id="), cell("id"))
		if textEqual(r.in.Ver, "0") && !(textEqual(r.module, "guangbo") && r.long(r.mode) <= 0) {
			return wapTitleJoin(t("<a href=\"javascript:alert('UBB\u94fe\u63a5\uff1a"), href, t("&amp;sid="), r.in.SID, t("')\">"))
		}
		return wapTitleJoin(t("<a href=\""), href, t("&amp;sid=[sid]\">"))
	}
	mode := r.long(r.mode)
	if mode > 0 {
		switch r.mode.String() {
		case "4":
			if number > 1 {
				appendText(t("<br/>"))
			}
			appendText(t(strconv.Itoa(number)+"."), link(), r.image(cell("book_title")), t("</a>"))
		case "2":
			if number > 1 {
				appendText(t("<br/>"))
			}
			if r.p.LayoutDate {
				appendText(link(), r.image(cell("book_title")), t(` <span class="right">`), r.date(cell("book_date"), "{0:MM-dd}"), t("</span></a>"))
			} else {
				appendText(link(), r.image(cell("book_title")), t("</a>("), r.date(cell("book_date"), "{0:yyyy-MM-dd}"), t(")"))
			}
		case "3":
			if number > 1 {
				appendText(t("<br/>"))
			}
			appendText(t("\uff3b"), r.date(cell("book_date"), "{0:MM-dd}"), t("\uff3d"), link(), r.image(cell("book_title")), t("</a>"))
		case "1":
			if number > 1 {
				appendText(t("<br/>"))
			}
			var columnLink legacy.Text
			if textEqual(r.in.Ver, "0") {
				columnLink = t("\uff3b<a href=\"#\">")
			} else {
				columnLink = wapTitleJoin(t("\uff3b<a href=\""), r.in.HTTPStart, t("wapindex.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t("&amp;sid=[sid]\">"))
			}
			appendText(columnLink, cell("classname"), t("</a>\uff3d"), link(), r.image(cell("book_title")), t("</a>"))
		case "5":
			r.downloadRow(number, cell)
		}
		return
	}
	separator := number > 1 && (wapTitleInt32(r.size) > 5 || r.index(t(" |0|-2|-3|"), "|"+r.size.String()) > 0)
	if separator {
		appendText(t("<br/>"))
	} else {
		appendText(t(" "))
	}
	if textEqual(r.size, "-1") || textEqual(r.size, "-2") {
		href := wapTitleJoin(r.in.HTTPStart, r.module, t("/book_view.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t("&amp;id="), cell("id"))
		var head legacy.Text
		if textEqual(r.in.Ver, "0") {
			head = wapTitleJoin(t("<a href=\"javascript:alert('UBB\u94fe\u63a5\uff1a"), href, t("&amp;sid="), r.in.SID, t("');\"><img src=\""))
		} else {
			head = wapTitleJoin(t("<a href=\""), href, t("&amp;sid=[sid]\"><img src=\""))
		}
		appendText(head, r.in.HTTPStart, r.module, t("/"), cell("book_img"), t("\" alt=\""), cell("book_title"), t("\"/></a>"))
		return
	}
	if textEqual(r.module, "chat") {
		appendText(t("<a href=\""), r.in.HTTPStart, t("chat/book_list.aspx?siteid="), r.in.SiteID, t("&amp;classid="), cell("book_classid"), t("&amp;sid=[sid]\">"), cell("nickname"), t("</a>\u8bf4:"), r.image(cell("content")))
		return
	}
	if textEqual(r.module, "guangbo") {
		if textEqual(r.size, "-3") {
			appendText(cell("nickname"), t(":"))
		}
		appendText(link(), r.image(cell("book_title")), t("</a>"))
	} else {
		appendText(link(), r.image(cell("book_title")), t("</a>"))
	}
}

func (r *wapTitleRun) downloadRow(number int, cell func(string) legacy.Text) {
	t := wapTitleLiteral
	appendText := func(values ...legacy.Text) { r.output = wapTitleJoin(append([]legacy.Text{r.output}, values...)...) }
	if (number-1)%2 == 0 {
		appendText(t("<div class=\"line1\">"))
	} else {
		appendText(t("<div class=\"line2\">"))
	}
	link := wapTitleJoin(t("<a href=\""), r.in.HTTPStart, t("download/book_view.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t("&amp;id="), cell("id"), t("&amp;sid=[sid]\">"))
	appendText(t("<table border=\"0\" cellpadding=\"5\" cellspacing=\"0\"><tr><td width=\"60\" rowspan=\"3\" align =\"center\">"))
	if !textEqual(cell("book_imgTrue"), "") {
		appendText(link)
		if r.p.StartsWith == nil || r.p.Lower == nil {
			panic(wapUBBFailure{ErrWAPTitlePending})
		}
		absolute := wapUBBMust(r.p.StartsWith(cell("book_imgTrue"), t("/")))
		if !absolute {
			absolute = wapUBBMust(r.p.StartsWith(wapUBBMust(r.p.Lower(cell("book_imgTrue"))), t("http://")))
		}
		prefix := t("")
		if !absolute {
			prefix = wapTitleJoin(r.in.HTTPStart, t("download/"))
		}
		appendText(t("<img border=\"0\" src=\""), prefix, cell("book_imgTrue"), t("\" alt=\"ICO\" width=\"60\" height=\"60\"/>"))
		appendText(t("</a>"))
	}
	appendText(t("</td><td width=\"70%\" align =\"left\">"), link, cell("book_title"), t("</a></td><td width=\"30%\" rowspan=\"3\" align =\"center\">"))
	// Each statement is a separate original assignment. A failure must retain
	// prior output but not the partially evaluated current Concat expression.
	user, column, id, attachment := cell("userid"), cell("book_classid"), cell("id"), cell("attachementID")
	if r.in.WML == nil {
		panic(wapUBBFailure{legacy.ErrCLRNullString})
	}
	if r.p.Site == nil || r.p.UploadPath == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	path := wapUBBMust(r.p.UploadPath(wapUBBMust(r.p.Site(r.in.WML))))
	name := cell("book_title")
	encoded := wapTitleLiteral(legacy.URLEncode(name))
	ext := cell("book_ext").Replace(".", "")
	if r.p.Stars == nil {
		panic(wapUBBFailure{ErrWAPTitlePending})
	}
	stars := wapUBBMust(r.p.Stars(r.long(cell("book_re")), r.long(cell("book_score")), t("\u2605"), t("\u2606"), t("1")))
	appendText(t("<a href=\""), r.in.HTTPStart, t("download/download.aspx?siteid="), user, t("&amp;classid="), column, t("&amp;book_id="), id, t("&amp;sid=[sid]&amp;id="), attachment, t("&amp;RndPath="), path, t("&amp;n="), encoded, t("."), ext, t("\" class=\"Btn\">\u4e00\u952e\u4e0b\u8f7d</a><br/>"), stars)
	appendText(t("</td></tr><tr><td width=\"70%\" align =\"left\"><a href=\""), r.in.HTTPStart, t("download/book_list.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t("&amp;sid=[sid]\">"), cell("classname"), t("</a></td></tr><tr><td width=\"70%\" align =\"left\">"), r.date(cell("book_date"), "{0:yyy-MM-dd}"), t(" | "), cell("book_size"), t("</td>"))
	appendText(t("</tr></table></div>"))
}

// ShowWAPTitleImage is GetShowImg, distinct from the simpler showImg helper.
// The original length is intentionally retained across BOTH substring cuts.
func ShowWAPTitleImage(value, size, module legacy.Text, index WAPCultureIndexOf, lower func(legacy.Text) (legacy.Text, error)) (result legacy.Text, err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapUBBFailure); ok {
				result, err = nil, f.err
			} else {
				panic(caught)
			}
		}
	}()
	if value == nil {
		return nil, legacy.ErrCLRNullString
	}
	if textEqual(module, "adlink") {
		if len(value) > 7 {
			if lower == nil {
				return nil, ErrWAPTitlePending
			}
			if textEqual(wapUBBMust(lower(value[:7])), "http://") {
				return wapTitleJoin(wapTitleLiteral("<img src=\""), value, wapTitleLiteral("\" alt=\"load..\"/>")), nil
			}
		}
		return slices.Clone(value), nil
	}
	length := len(value)
	if index == nil {
		return nil, ErrWAPTitlePending
	}
	cut := wapUBBMust(index(value, wapTitleLiteral(">")))
	if cut > 0 {
		value = slices.Clone(value[cut+1:])
	}
	cut = wapUBBMust(index(value, wapTitleLiteral("[/img]")))
	if cut > 0 {
		start, count := cut+6, length-(cut+6)
		if start < 0 || count < 0 || start+count > len(value) {
			return nil, legacy.ErrLegacySubstring
		}
		value = slices.Clone(value[start : start+count])
	}
	n := wapTitleInt32(size)
	if n > 0 && len(value) > int(n) {
		value = slices.Clone(value[:n])
	}
	return value.Replace("[", "\uff3b").Replace("]", "\uff3d"), nil
}
