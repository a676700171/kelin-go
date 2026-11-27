package auth

import (
	"errors"
	"slices"
	"strconv"

	"github.com/dlclark/regexp2"
	"kelin-go/internal/legacy"
)

func linkLayoutFirst(value legacy.Text, pattern string) *regexp2.Match {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	re := linkLayoutMust(regexp2.Compile(pattern, regexp2.None))
	units := make([]rune, len(value))
	for i, u := range value {
		units[i] = rune(u)
	}
	return linkLayoutMust(re.FindRunesMatch(units))
}

func linkLayoutGroup(source legacy.Text, match *regexp2.Match, n int) legacy.Text {
	g := match.GroupByNumber(n)
	if g == nil {
		return legacy.Text{}
	}
	return slices.Clone(source[g.Index : g.Index+g.Length])
}

// Regex.Replace(string replacement) expands .NET replacement tokens, even
// when replacement text came from user content or from a rendered forlist.
func linkLayoutExpand(source, replacement legacy.Text, m *regexp2.Match) legacy.Text {
	out := legacy.Text{}
	for i := 0; i < len(replacement); i++ {
		if replacement[i] != '$' || i+1 == len(replacement) {
			out = append(out, replacement[i])
			continue
		}
		start := i
		i++
		var value legacy.Text
		valid := true
		switch replacement[i] {
		case '$':
			value = linkLayoutText("$")
		case '&':
			value = slices.Clone(source[m.Index : m.Index+m.Length])
		case '`':
			value = slices.Clone(source[:m.Index])
		case '\'':
			value = slices.Clone(source[m.Index+m.Length:])
		case '_':
			value = slices.Clone(source)
		case '+':
			for n := 1; ; n++ {
				g := m.GroupByNumber(n)
				if g == nil {
					break
				}
				value = slices.Clone(source[g.Index : g.Index+g.Length])
			}
		case '{':
			end := i + 1
			for end < len(replacement) && replacement[end] != '}' {
				end++
			}
			if end == len(replacement) {
				valid = false
				break
			}
			name := replacement[i+1 : end].String()
			g := m.GroupByName(name)
			if g == nil {
				valid = false
				break
			}
			value = slices.Clone(source[g.Index : g.Index+g.Length])
			i = end
		default:
			if replacement[i] < '0' || replacement[i] > '9' {
				valid = false
				break
			}
			end := i + 1
			for end < len(replacement) && replacement[end] >= '0' && replacement[end] <= '9' {
				end++
			}
			n, err := strconv.Atoi(replacement[i:end].String())
			if err != nil {
				valid = false
				break
			}
			g := m.GroupByNumber(n)
			if g == nil {
				valid = false
				break
			}
			value = slices.Clone(source[g.Index : g.Index+g.Length])
			i = end - 1
		}
		if !valid {
			i = start
			out = append(out, '$')
		} else {
			out = append(out, value...)
		}
	}
	return out
}

func linkLayoutReplaceFirst(source legacy.Text, pattern string, replacement legacy.Text) legacy.Text {
	m := linkLayoutFirst(source, pattern)
	if m == nil {
		return source
	}
	return linkLayoutConcat(source[:m.Index], linkLayoutExpand(source, replacement, m), source[m.Index+m.Length:])
}

func linkLayoutStripHTML(value legacy.Text) legacy.Text {
	for _, rule := range [][2]string{
		{`<script[^>]*?>.*?</script>`, ""},
		{`<(\/\s*)?!?((\w+:)?\w+)(\w+(\s*=?\s*((["'])(\\["'tbnr]|[^\7])*?\7|\w+)|.{0})|\s)*?(\/\s*)?>`, ""},
		{`([\r\n])[\s]+`, ""}, {`&(quot|#34);`, "\""}, {`&(amp|#38);`, "&"}, {`&(lt|#60);`, "<"}, {`&(gt|#62);`, ">"}, {`&(nbsp|#160);`, "   "},
		{`&(iexcl|#161);`, "¡"}, {`&(cent|#162);`, "¢"}, {`&(pound|#163);`, "£"}, {`&(copy|#169);`, "©"}, {`&#(\d+);`, ""}, {`-->`, "\r\n"}, {`<!--.*\n`, ""},
	} {
		value = linkLayoutReplaceRegex(value, rule[0], rule[1])
	}
	// The original three final String.Replace results are discarded.
	return linkLayoutReplaceRegex(value, `\[([^\]]+)\]|<([^>]+)>`, "")
}

func linkLayoutClean(value legacy.Text) legacy.Text {
	if value == nil {
		panic(wapBookActionFailure{legacy.ErrCLRNullString})
	}
	return value.Trim().Replace("\u3000", "").Replace("[br]", "").Replace("\r\n", "").Replace("<br/>", "").Replace("///", "")
}

func linkLayoutMacroCatch(value *legacy.Text, pattern, errorText string, run func() legacy.Text) (out legacy.Text) {
	defer func() {
		if v := recover(); v != nil {
			f, ok := v.(wapBookActionFailure)
			if !ok || errors.Is(f.err, ErrWAPLinkPending) {
				panic(v)
			}
			out = linkLayoutRegexOptions(*value, pattern, func(*regexp2.Match) legacy.Text { return linkLayoutText(errorText) }, -1, regexp2.None)
		}
	}()
	return run()
}

func (r wapLinkPageLayoutRun) mod(html legacy.Text, index int) legacy.Text {
	const pattern = `\{mod=([\d]+)\}`
	current := html
	return linkLayoutMacroCatch(&current, pattern, "{mod格式错误}", func() legacy.Text {
		re := regexp2.MustCompile(pattern, regexp2.None)
		for m := linkLayoutFirst(html, pattern); m != nil; m = linkLayoutMust(re.FindNextMatch(m)) {
			n := linkLayoutMust(ParseWAPLinkListInt32(linkLayoutGroup(html, m, 1)))
			if n == 0 {
				panic(wapBookActionFailure{&WAPLinkPageLayoutSubstringError{}})
			}
			current = linkLayoutReplaceFirst(current, pattern, linkLayoutNum(int32(index)%n))
		}
		return current
	})
}

func (r wapLinkPageLayoutRun) contentMacro(html, content legacy.Text, raw bool) legacy.Text {
	name := "content"
	if raw {
		name = "content2"
	} else {
		content = linkLayoutStripHTML(content)
	}
	pattern := `\{` + name + `\=([^\}]+)\}`
	current := html
	return linkLayoutMacroCatch(&current, pattern, "{"+name+"=格式错误}", func() legacy.Text {
		re := regexp2.MustCompile(pattern, regexp2.None)
		for m := linkLayoutFirst(html, pattern); m != nil; m = linkLayoutMust(re.FindNextMatch(m)) {
			length := linkLayoutGroup(html, m, 1)
			if !r.numeric(length) {
				length = linkLayoutText("0")
			}
			n := linkLayoutMust(ParseWAPLinkListInt32(length))
			if n > 0 {
				content = linkLayoutConcat(linkLayoutLeft(content, n), linkLayoutText("..."))
			}
			current = linkLayoutReplaceFirst(current, pattern, content)
		}
		return current
	})
}

func (r wapLinkPageLayoutRun) spanMacro(html, content legacy.Text) legacy.Text {
	const pattern = `\{span\=([^\}]+)\}`
	current := html
	return linkLayoutMacroCatch(&current, pattern, "{span=格式错误}", func() legacy.Text {
		re := regexp2.MustCompile(pattern, regexp2.None)
		for m := linkLayoutFirst(html, pattern); m != nil; m = linkLayoutMust(re.FindNextMatch(m)) {
			value := linkLayoutGroup(html, m, 1)
			replacement := legacy.Text{}
			found := linkLayoutFirst(content, `\[span=`+value.String()+`\]([\s\S]*?)\[\/span\]`)
			if found != nil {
				replacement = linkLayoutGroup(content, found, 1)
			}
			current = linkLayoutReplaceFirst(current, pattern, replacement)
		}
		return current
	})
}

func (r wapLinkPageLayoutRun) forList(html legacy.Text) legacy.Text {
	out := legacy.Text{}
	for i := range r.items {
		item := r.item(i)
		h := r.mod(html, i)
		for _, token := range []string{"classtop", "classdown", "classinsert", "classadmin"} {
			h = h.Replace("{"+token+"}", "")
		}
		h = replaceWAPMidText(h, linkLayoutText("{i}"), linkLayoutNum(int32(i)+1)).Replace("{id}", "0")
		h = replaceWAPMidText(h, linkLayoutText("{title}"), item.Title)
		if r.index(h, "{title2}") >= 0 {
			h = replaceWAPMidText(h, linkLayoutText("{title2}"), linkLayoutStripHTML(linkLayoutClean(item.Title)))
		}
		if r.index(h, "{content2}") >= 0 {
			h = replaceWAPMidText(h, linkLayoutText("{content2}"), item.Content)
		}
		if r.index(h, "{content2=") >= 0 {
			h = r.contentMacro(h, item.Content, true)
		}
		if r.index(h, "{content}") >= 0 {
			h = replaceWAPMidText(h, linkLayoutText("{content}"), linkLayoutStripHTML(linkLayoutClean(item.Content)))
		}
		if r.index(h, "{content=") >= 0 {
			h = r.contentMacro(h, linkLayoutClean(item.Content), false)
		}
		h = replaceWAPMidText(h, linkLayoutText("{linkurl}"), item.LinkURL)
		image := r.image(i, false, true)
		if len(image) > 0 && image[len(image)-1] == '|' {
			item.ImageURL = linkLayoutLeft(image, int32(len(image)-1))
		}
		h = replaceWAPMidText(h, linkLayoutText("{imageurl}"), item.ImageURL)
		for _, pair := range [][2]string{{"time", "yyyy-MM-dd HH:mm:ss"}, {"time1", "MM-dd"}, {"time2", "yyyy-MM-dd"}, {"time3", "MM-dd HH:mm"}} {
			h = replaceWAPMidText(h, linkLayoutText("{"+pair[0]+"}"), r.date(item.Time, pair[1]))
		}
		wapLinkNeed(r.p.ParseDate != nil && r.p.Now != nil, "Page_Layout ShowTime clock")
		date := linkLayoutMust(r.p.ParseDate(item.Time))
		now := linkLayoutMust(r.p.Now())
		h = replaceWAPMidText(h, linkLayoutText("{time4}"), linkLayoutMust(RenderWAPLayoutShowTime(date, now)))
		for _, token := range []string{"function", "bookgood", "booktop"} {
			h = h.Replace("{"+token+"}", "")
		}
		for _, field := range []struct {
			key   string
			value legacy.Text
		}{{"bookre", item.BookRe}, {"bookclick", item.BookClick}, {"classname", item.ClassName}} {
			h = replaceWAPMidText(h, linkLayoutText("{"+field.key+"}"), field.value)
		}
		for _, token := range []string{"classid", "siteid", "author", "makerid", "booktop", "salcount", "stock", "price", "pricemk", "cost", "downrecommend", "downscore", "downurl", "downscore", "downext", "downsize", "downtag", "attachementid", "state", "bookpub"} {
			h = h.Replace("{"+token+"}", "")
		}
		if item.Keywords == nil {
			item.Keywords = legacy.Text{}
		}
		if item.Descriptions == nil {
			item.Descriptions = legacy.Text{}
		}
		h = replaceWAPMidText(h, linkLayoutText("{keywords}"), item.Keywords)
		h = replaceWAPMidText(h, linkLayoutText("{descriptions}"), item.Descriptions)
		if r.index(h, "span=") > 0 {
			h = r.spanMacro(h, item.Content)
		}
		out = linkLayoutConcat(out, h)
	}
	return out
}

func (r wapLinkPageLayoutRun) customLayout(template legacy.Text) (legacy.Text, error) {
	const pattern = `\[(forlist\])([\s\S]*?)\[\/\1`
	m := linkLayoutFirst(template, pattern)
	if m == nil {
		return r.forList(template), nil
	}
	re := regexp2.MustCompile(pattern, regexp2.None)
	current := template
	for ; m != nil; m = linkLayoutMust(re.FindNextMatch(m)) {
		current = linkLayoutReplaceFirst(current, pattern, r.forList(linkLayoutGroup(template, m, 2)))
	}
	return current, nil
}

func linkLayoutJSONText(value legacy.Text) legacy.Text {
	if value == nil {
		return linkLayoutText("null")
	}
	out := linkLayoutText("\"")
	for _, u := range value {
		switch u {
		case '"':
			out = append(out, '\\', '"')
		case '\\':
			out = append(out, '\\', '\\')
		case '\b':
			out = append(out, '\\', 'b')
		case '\f':
			out = append(out, '\\', 'f')
		case '\n':
			out = append(out, '\\', 'n')
		case '\r':
			out = append(out, '\\', 'r')
		case '\t':
			out = append(out, '\\', 't')
		default:
			if u < 32 || u == 0x85 || u == 0x2028 || u == 0x2029 {
				hex := strconv.FormatInt(int64(u), 16)
				for len(hex) < 4 {
					hex = "0" + hex
				}
				out = append(out, linkLayoutText("\\u"+hex)...)
			} else {
				out = append(out, u)
			}
		}
	}
	return append(out, '"')
}

func (r wapLinkPageLayoutRun) jsonItems() (legacy.Text, error) {
	if r.items == nil {
		return linkLayoutText("null"), nil
	}
	out := linkLayoutText("[")
	for i, item := range r.items {
		if i > 0 {
			out = append(out, ',')
		}
		if item == nil {
			out = append(out, linkLayoutText("null")...)
			continue
		}
		values := map[string]legacy.Text{"keywords": item.Keywords, "descriptions": item.Descriptions, "num": item.Num, "contentLen": item.ContentLen, "classname_url": item.ClassNameURL, "classname": item.ClassName, "book_re": item.BookRe, "book_click": item.BookClick, "time": item.Time, "imageURL": item.ImageURL, "linkURL": item.LinkURL, "content": item.Content, "title": item.Title}
		out = append(out, '{')
		// Newtonsoft emits public properties in the pinned model declaration order.
		for n, key := range []string{"keywords", "descriptions", "bookpub", "classadmin", "state", "class_top", "class_down", "class_insert", "author", "makerid", "booksize", "booklable", "bookext", "attachementID", "downlink", "bookscore", "bookrecommend", "siteid", "num", "contentLen", "classname_url", "classname", "classid", "book_re", "book_click", "shop_saleCount", "book_good", "book_top", "shop_book_hottel", "shop_book_charge", "shop_price", "shop_price2", "function", "time", "imageURL", "linkURL", "content", "title", "id"} {
			if n > 0 {
				out = append(out, ',')
			}
			out = linkLayoutConcat(out, linkLayoutJSONText(linkLayoutText(key)), linkLayoutText(":"))
			if key == "id" {
				out = append(out, '0')
			} else {
				out = append(out, linkLayoutJSONText(values[key])...)
			}
		}
		out = append(out, '}')
	}
	return append(out, ']'), nil
}
