package auth

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/dlclark/regexp2"
	"kelin-go/internal/legacy"
)

// The owner is link-only. It implements the actual latest Page_Layout branches,
// not the shop specializations of those branches. Callbacks are shared pure
// culture/config/clock owners; no pre-rendered HTML callback substitutes layout.
type WAPLinkPageLayoutSteps struct {
	IsNumeric     func(legacy.Text) (bool, error)
	IndexOf       WAPCultureIndexOf
	GetWMLContent func(ver, id, sid, site legacy.Text) (legacy.Text, error)
	ParseDate     func(legacy.Text) (legacy.CLRDateTimeValue, error)
	Now           func() (legacy.CLRDateTimeValue, error)
	native        bool
	nativePaths   WAPLinkPageLayoutNativePaths
}

// ArticleGoodAction is the actual native equivalent of the latest DLL's
// article/ajax.aspx action. Keep this capability separate from link row URLs.
type WAPLinkPageLayoutNativePaths struct {
	ArticleGoodAction legacy.Text
}

// Native assembly must select this entry point. A missing article capability
// fails at layout1000 instead of emitting an ASPX action into the native page.
func RenderWAPLinkPageLayoutNative(items []*WAPLinkLatestLayoutItem, layout legacy.Text, w *WAPWMLContext, function legacy.Text, paths WAPLinkPageLayoutNativePaths, p WAPLinkPageLayoutSteps) (legacy.Text, error) {
	p.native, p.nativePaths = true, paths
	return RenderWAPLinkPageLayout(items, layout, w, function, p)
}

func (r wapLinkPageLayoutRun) articleGoodAction() legacy.Text {
	if !r.p.native {
		return linkLayoutText("/article/ajax.aspx")
	}
	path := r.p.nativePaths.ArticleGoodAction
	valid := len(path) > 1 && path[0] == '/' && path[1] != '/'
	for _, u := range path {
		if u <= 32 || u == '?' || u == '#' || u == '\\' || u == '\'' || u == '"' || u == '<' || u == '>' || u == '&' || u == '%' {
			valid = false
		}
	}
	for i := 0; i+5 <= len(path); i++ {
		if (path[i] == '.') && (path[i+1] == 'a' || path[i+1] == 'A') && (path[i+2] == 's' || path[i+2] == 'S') && (path[i+3] == 'p' || path[i+3] == 'P') && (path[i+4] == 'x' || path[i+4] == 'X') {
			valid = false
		}
	}
	wapLinkNeed(valid, "Page_Layout native article good action path")
	return path
}

type wapLinkPageLayoutRun struct {
	items []*WAPLinkLatestLayoutItem
	w     *WAPWMLContext
	p     WAPLinkPageLayoutSteps
}

type WAPLinkPageLayoutSubstringError struct{}

func (*WAPLinkPageLayoutSubstringError) Error() string {
	return "original Page_Layout Substring was outside the string"
}
func (*WAPLinkPageLayoutSubstringError) CLRType() string { return "System.ArgumentOutOfRangeException" }

func linkLayoutText(s string) legacy.Text           { return legacy.TextFromString(s) }
func linkLayoutConcat(v ...legacy.Text) legacy.Text { return concatWAPGateText(v...) }
func linkLayoutNum(n int32) legacy.Text             { return linkLayoutText(strconv.FormatInt(int64(n), 10)) }
func linkLayoutMust[T any](v T, err error) T        { return wapBookActionMust(v, err) }

func linkLayoutLeft(v legacy.Text, count int32) legacy.Text {
	if v == nil {
		return legacy.Text{}
	}
	if int64(len(v)) > int64(count) {
		if count < 0 {
			panic(wapBookActionFailure{&WAPLinkPageLayoutSubstringError{}})
		}
		return slices.Clone(v[:count])
	}
	return slices.Clone(v)
}

func (r wapLinkPageLayoutRun) item(i int) *WAPLinkLatestLayoutItem {
	if r.items[i] == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return r.items[i]
}

func (r wapLinkPageLayoutRun) index(v legacy.Text, needle string) int {
	if v == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	wapLinkNeed(r.p.IndexOf != nil, "Page_Layout culture IndexOf")
	return linkLayoutMust(r.p.IndexOf(v, linkLayoutText(needle)))
}

func (r wapLinkPageLayoutRun) numeric(v legacy.Text) bool {
	wapLinkNeed(r.p.IsNumeric != nil, "Page_Layout IsNumeric")
	return linkLayoutMust(r.p.IsNumeric(v))
}

func (r wapLinkPageLayoutRun) dimensions(parts []legacy.Text, width, height int32) (int32, int32) {
	if len(parts) >= 3 {
		if r.numeric(parts[1]) {
			width = linkLayoutMust(ParseWAPLinkListInt32(parts[1]))
		}
		if r.numeric(parts[2]) {
			height = linkLayoutMust(ParseWAPLinkListInt32(parts[2]))
		}
	}
	return width, height
}

func (r wapLinkPageLayoutRun) date(v legacy.Text, format string) legacy.Text {
	wapLinkNeed(r.p.ParseDate != nil, "Page_Layout DateTime.Parse")
	date := linkLayoutMust(r.p.ParseDate(v))
	return linkLayoutFormatDate(date, format)
}

func linkLayoutFormatDate(date legacy.CLRDateTimeValue, format string) legacy.Text {
	linkLayoutMust(struct{}{}, date.Validate())
	d := time.Unix(date.Ticks/10000000-62135596800, date.Ticks%10000000*100).UTC()
	formats := map[string]string{"MM-dd": "01-02", "yyyy-MM-dd": "2006-01-02", "MM-dd HH:mm": "01-02 15:04", "yyyy-MM-dd HH:mm:ss": "2006-01-02 15:04:05"}
	f, ok := formats[format]
	wapLinkNeed(ok, "Page_Layout date format")
	return linkLayoutText(d.Format(f))
}

func (r wapLinkPageLayoutRun) image(i int, macros, fallback bool) legacy.Text {
	item := r.item(i)
	if macros && r.index(item.ImageURL, "getwml=") > 0 {
		start, end := r.index(item.ImageURL, "getwml="), r.index(item.ImageURL, "]")
		if end < start+7 {
			panic(wapBookActionFailure{&WAPLinkPageLayoutSubstringError{}})
		}
		id := slices.Clone(item.ImageURL[start+7 : end])
		wapLinkNeed(r.w != nil && r.p.GetWMLContent != nil, "Page_Layout image GetWMLContent")
		content := linkLayoutMust(r.p.GetWMLContent(r.w.Ver, id, r.w.SID, r.w.SiteID))
		item.ImageURL = replaceWAPMidText(item.ImageURL, linkLayoutConcat(linkLayoutText("[getwml="), id, linkLayoutText("]")), content)
	}
	if fallback {
		if item.ImageURL == nil {
			panic(wapBookActionFailure{legacy.ErrCLRNullString})
		}
		if len(item.ImageURL.Trim()) == 0 || r.index(item.ImageURL, ".") < 0 {
			item.ImageURL = linkLayoutText("/NetImages/null.gif")
		}
	}
	return item.ImageURL
}

func linkLayoutRegex(value legacy.Text, pattern string, replacement func(*regexp2.Match) legacy.Text, count int) legacy.Text {
	return linkLayoutRegexOptions(value, pattern, replacement, count, regexp2.IgnoreCase)
}

func linkLayoutRegexOptions(value legacy.Text, pattern string, replacement func(*regexp2.Match) legacy.Text, count int, options regexp2.RegexOptions) legacy.Text {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	re := linkLayoutMust(regexp2.Compile(pattern, options))
	units := make([]rune, len(value))
	for i, unit := range value {
		units[i] = rune(unit)
	}
	match := linkLayoutMust(re.FindRunesMatch(units))
	out, copied := legacy.Text{}, 0
	for match != nil && count != 0 {
		out = append(out, value[copied:match.Index]...)
		out = append(out, replacement(match)...)
		copied = match.Index + match.Length
		if count > 0 {
			count--
		}
		match = linkLayoutMust(re.FindNextMatch(match))
	}
	return append(out, value[copied:]...)
}

func linkLayoutReplaceRegex(value legacy.Text, pattern, replacement string) legacy.Text {
	return linkLayoutRegex(value, pattern, func(*regexp2.Match) legacy.Text { return linkLayoutText(replacement) }, -1)
}

// Exact ordered NoHTML replacements from the pinned latest WapTool type.
func linkLayoutNoHTML(value legacy.Text) legacy.Text {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	value = value.Replace("<br/>", "┐").Replace("<br>", "┐").Replace("<p", "┐<p")
	for _, rule := range [][2]string{
		{`<script[^>]*?>.*?</script>`, ""}, {`<(.[^>]*)>`, ""}, {`([\r\n])[\s]+`, ""}, {`-->`, ""}, {`<!--.*`, ""},
		{`&(quot|#34);`, "\""}, {`&(amp|#38);`, "&"}, {`&(lt|#60);`, "<"}, {`&(gt|#62);`, ">"}, {`&(nbsp|#160);`, "   "},
		{`&(iexcl|#161);`, "¡"}, {`&(cent|#162);`, "¢"}, {`&(pound|#163);`, "£"}, {`&(copy|#169);`, "©"}, {`&#(\d+);`, ""},
	} {
		value = linkLayoutReplaceRegex(value, rule[0], rule[1])
	}
	return value.Replace("<", "").Replace(">", "").Replace("┐", "<br/>")
}

func (r wapLinkPageLayoutRun) summary(i int, kind string) legacy.Text {
	item := r.item(i)
	item.Content = linkLayoutRegexOptions(linkLayoutNoHTML(item.Content), `(\[img\])(.[^\[]*)(\[\/img\])`, func(*regexp2.Match) legacy.Text { return legacy.Text{} }, -1, regexp2.None).Replace("\r\n", "")
	if kind == "7" {
		item.Content = item.Content.Replace("<br/>", "")
	}
	if !r.numeric(item.ContentLen) {
		item.ContentLen = linkLayoutText("0")
	}
	if textEqual(item.ContentLen, "0") {
		item.ContentLen = linkLayoutText("45")
	}
	count := linkLayoutMust(ParseWAPLinkListInt32(item.ContentLen))
	if len(item.Content) < int(count) {
		item.Content = linkLayoutLeft(item.Content, count)
	} else {
		item.Content = linkLayoutConcat(linkLayoutLeft(item.Content, count), linkLayoutText("..."))
	}
	return item.Content
}

func (r wapLinkPageLayoutRun) wmlImages() legacy.Text {
	out := legacy.Text{}
	for i := range r.items {
		item := r.item(i)
		if i == 0 {
			out = linkLayoutConcat(out, linkLayoutText("<br/>"))
		}
		out = linkLayoutConcat(out, linkLayoutText("<a href=\""), item.LinkURL, linkLayoutText("\"><img src=\""), item.ImageURL, linkLayoutText("\" alt=\""), item.Title, linkLayoutText("\"/></a><br/>"), item.Title, linkLayoutText("<br/>--------<br/>"))
	}
	return out
}

func RenderWAPLinkPageLayout(items []*WAPLinkLatestLayoutItem, layout legacy.Text, w *WAPWMLContext, function legacy.Text, p WAPLinkPageLayoutSteps) (out legacy.Text, err error) {
	defer wapBookActionRecover(&err)
	if layout == nil {
		return nil, legacy.ErrCLRNullString
	}
	if !textEqual(function, "link") {
		return nil, fmt.Errorf("%w: Page_Layout link owner", ErrWAPLinkPending)
	}
	r := wapLinkPageLayoutRun{items, w, p}
	x, c := linkLayoutText, linkLayoutConcat
	parts := wapPaginationSplit(layout, '*')
	kind := parts[0].String()
	out = legacy.Text{}
	switch kind {
	case "0", "1", "2", "3", "4":
		for i := range items {
			item := r.item(i)
			out = c(out, x("<div class=\"line"+strconv.Itoa(i%2+1)+"\">"))
			if kind == "1" {
				if item.ClassName == nil {
					return nil, legacy.ErrCLRNullString
				}
				if len(item.ClassName.Trim()) != 0 {
					out = c(out, x("[<a href=\""), item.ClassNameURL, x("\">"), item.ClassName, x("</a>]"))
				}
			}
			if kind == "3" {
				out = c(out, x("<span class=\"left_time\">"), r.date(item.Time, "MM-dd"), x("</span> "))
			}
			if kind == "4" {
				out = c(out, x("<span class=\"left_num\">"), item.Num, x("</span>"))
			}
			title := item.Title
			if kind == "2" || kind == "3" || kind == "4" {
				title = linkLayoutLeft(title, 16)
			}
			out = c(out, x("<a href=\""), item.LinkURL, x("\">"), title, x("</a> "))
			if kind == "2" {
				out = c(out, x("<span class=\"right\">"), r.date(item.Time, "MM-dd"), x("</span>"))
			}
			out = c(out, x("</div>"))
		}
	case "6":
		width, height := r.dimensions(parts, 111, 140)
		if width == 0 {
			width = 130
		}
		if w == nil {
			return nil, legacy.ErrCLRNullString
		}
		if textEqual(w.Ver, "1") {
			for i := range items {
				item := r.item(i)
				out = c(out, x("<a href=\""), item.LinkURL, x("\"><img src=\""), item.ImageURL, x("\" alt=\""), item.Title, x("\"/></a><br/><a href=\""), item.LinkURL, x("\">"), item.Title, x("</a><br/>--------<br/>"))
			}
			return out, nil
		}
		out = x("<div class=\"list6\"><ul>")
		for i := range items {
			item := r.item(i)
			image := r.image(i, true, true)
			h := x("")
			if height != 0 {
				h = c(x("height=\""), linkLayoutNum(height), x("\""))
			}
			out = c(out, x("<li><a href=\""), item.LinkURL, x("\"><img src=\""), image, x("\" width=\""), linkLayoutNum(width), x("\" "), h, x(" alt=\""), item.Title, x("\"/><p style=\"width:"), linkLayoutNum(width), x("px\">"), item.Title, x("</p></a></li>"))
		}
		out = c(out, x("</ul></div><div style=\"clear:both; margin:0; padding:0; border:none; \"></div>"))
	case "7", "12", "13":
		return r.renderSummary(kind, parts)
	case "8", "9", "10", "11":
		return r.renderSlider(kind, parts)
	case "100":
		if textEqual(layout, "100*json") {
			return r.jsonItems()
		}
		if len(layout) < 4 {
			return nil, &WAPLinkPageLayoutSubstringError{}
		}
		return r.customLayout(slices.Clone(layout[4:]))
	case "14", "15", "16", "1000":
		return r.renderOther(kind)
	default:
		out = c(x("<div class=\"tip\">此模块不存在布局 "), layout, x(" 的效果，请重新设置此参数！</div>"))
	}
	return out, nil
}

func (r wapLinkPageLayoutRun) renderSummary(kind string, parts []legacy.Text) (legacy.Text, error) {
	if r.w == nil {
		return nil, legacy.ErrCLRNullString
	}
	x, c := linkLayoutText, linkLayoutConcat
	width, height := r.dimensions(parts, 320, 200)
	flag := int32(0)
	// array[3] lookup and Parse are inside an empty catch in the source.
	if len(parts) > 3 {
		func() {
			defer func() {
				if v := recover(); v != nil {
					f, ok := v.(wapBookActionFailure)
					if !ok || errors.Is(f.err, ErrWAPLinkPending) {
						panic(v)
					}
				}
			}()
			if r.numeric(parts[3]) {
				flag = linkLayoutMust(ParseWAPLinkListInt32(parts[3]))
			}
		}()
	}
	if width == 0 {
		width = 100
	}
	if height == 0 {
		height = 100
	}
	wml := textEqual(r.w.Ver, "1")
	out := legacy.Text{}
	if !wml {
		out = x("<div class=\"list" + kind + "\"> <ul>")
	}
	for i := range r.items {
		item := r.item(i)
		r.summary(i, kind)
		if wml {
			out = c(out, x("<a href=\""), item.LinkURL, x("\">"), item.Title, x("<br/><img src=\""), item.ImageURL, x("\" alt=\""), item.Title, x("\"/><br/>"))
			if !textEqual(item.Time, "") {
				if item.Time == nil {
					return nil, legacy.ErrCLRNullString
				}
				item.Time = wapPaginationSplit(item.Time, ' ')[0]
				out = c(out, x("发布时间:"), item.Time, x("<br/>"))
			}
			content := item.Content
			if kind != "13" {
				content = content.Replace("\u3000", "")
			}
			out = c(out, content, item.Title, x("</a><br/>--------<br/>"))
			continue
		}
		image := r.image(i, true, kind == "7")
		out = c(out, x("<li><a href=\""), item.LinkURL, x("\"><p class=\"con"+kind+"_tit\">"))
		if flag == 0 {
			out = c(out, x("<span class=\"KL_list"+kind+"_dot\">&nbsp;</span>"))
		}
		out = c(out, item.Title, x("</p><div class=\"cont\" style=\"height:"), linkLayoutNum(height), x("px\">"))
		if !textEqual(image, "") {
			image = r.image(i, false, true)
			out = c(out, x("<img src=\""), image, x("\" width=\""), linkLayoutNum(width), x("\" height=\""), linkLayoutNum(height), x("\" alt=\""), item.Title, x("\"/>"))
		}
		out = c(out, x("<span>"))
		if !textEqual(item.Time, "") {
			if item.Time == nil {
				return nil, legacy.ErrCLRNullString
			}
			item.Time = wapPaginationSplit(item.Time, ' ')[0]
			if flag == 0 {
				class := "thistime"
				if kind != "7" {
					class = "KL_list" + kind + "_thistime"
				}
				out = c(out, x("<label class=\""+class+"\">发布时间:"), item.Time, x("</label>"))
			}
		}
		out = c(out, item.Content, x("</span></div></a></li>"))
	}
	if !wml {
		out = c(out, x("</ul></div><div style=\"clear:both; margin:0; padding:0; border:none; \"></div>"))
	}
	return out, nil
}
