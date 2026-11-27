package httpapp

import (
	"context"
	"errors"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

var ErrNativeMemberMessageContentCapability = errors.New("latest native ToWML content capability not implemented")

type NativeMemberMessageContentInput struct {
	Content                                                      legacy.Text
	SiteID, ClassID, ParentID, SID, Ver, Lang, DefaultLang, Path string
	UserID, SiteVIP                                              string
	CommonUser                                                   *auth.UserInfo
	CommonClass                                                  *auth.ClassInfo
	CommonSite                                                   *auth.SiteInfo
	CommonNickname, CommonTitle, MyUA, Width                     legacy.Text
	SID1, SID2, CSS, IP                                          string
	HTTPStart                                                    legacy.Text
	Matching                                                     auth.WAPCultureSteps
	URLFilter, ImageFilter, AllFilter                            legacy.Text
	Now                                                          func() (time.Time, error)
	StaticFiles                                                  *os.Root
	Codes                                                        NativeMemberMessageCodeStore
	UAs                                                          NativeMemberMessageUAStore
	Scope                                                        auth.NativeMemberMessageScope
}

type NativeMemberMessageContentCapabilityError struct{ Stage, Token string }

func (e *NativeMemberMessageContentCapabilityError) Error() string {
	return "latest native ToWML missing " + e.Stage + ": " + e.Token
}
func (e *NativeMemberMessageContentCapabilityError) Unwrap() error {
	return ErrNativeMemberMessageContentCapability
}

var nativeMessageCompoundMacro = regexp.MustCompile(`\[[A-Za-z0-9_]{1,15}=[0-9|\-]+_[0-9]+_[0-9]+_[0-9*|]+_`)
var nativeMessageURLPlain = regexp.MustCompile(`\[url\]([\s\S]*?)\[/url\]`)
var nativeMessageURLCaption = regexp.MustCompile(`\[url=(.[^\]]*)\]([\s\S]*?)\[/url\]`)
var nativeMessageImagePlain = regexp.MustCompile(`\[img\](.[^\[|?&]*\.(?:gif|jpg|bmp|jpeg|png|GIF|JPG|JPEG|PNG))\[/img\]`)
var nativeMessageImageCaption = regexp.MustCompile(`\[img=(.[^\[|?&]*\.(?:gif|jpg|bmp|jpeg|png|GIF|JPG|JPEG|PNG))\](.[^\[]*)\[/img\]`)

func nativeMessageContentAbsent(source string, tokens []string, stage string) error {
	for _, token := range tokens {
		if strings.Contains(source, token) {
			return &NativeMemberMessageContentCapabilityError{Stage: stage, Token: token}
		}
	}
	return nil
}

func nativeMessageStartIntercept(source string, in NativeMemberMessageContentInput) (string, error) {
	if len(in.URLFilter) != 0 && strings.Index(source, "[/url]") > 0 {
		if in.Ver == "0" {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "StartIntercept native editor alert", Token: "url"}
		}
		policy := in.URLFilter.String()
		plain, e := regexp.Compile(`(\[url\])((/|` + policy + `).[^\[]*)(\[/url\])`)
		if e != nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "StartIntercept CLR policy regex", Token: "url plain"}
		}
		source = plain.ReplaceAllString(source, `<a href="$2">$2</a>`)
		caption, e := regexp.Compile(`(\[url=((/|` + policy + `).[^\]]*)\])(.[^\[]*)(\[/url\])`)
		if e != nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "StartIntercept CLR policy regex", Token: "url caption"}
		}
		// Latest UBB_Expand really renders capture 3 (the / or policy prefix),
		// not caption capture 4. Keep this original quirk rather than correcting it.
		source = caption.ReplaceAllString(source, `<a href="$2">$3</a>`)
		source = strings.ReplaceAll(source, "[/url]", "[/url\u53ea\u80fd\u94fe\u63a5 "+policy+" \u5f00\u5934\u7684\u5730\u5740]")
	}
	if len(in.ImageFilter) != 0 && strings.Index(source, "[/img]") > 0 {
		policy := in.ImageFilter.String()
		pattern, e := regexp.Compile(`(\[img\])((/|` + policy + `).[^\[]*)(\[/img\])`)
		if e != nil {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "StartIntercept CLR policy regex", Token: "img"}
		}
		source = pattern.ReplaceAllString(source, `<img src="$2" alt="."/>`)
		source = strings.ReplaceAll(source, "[/img]", "[/img\u53ea\u80fd\u662f "+policy+" \u5f00\u5934\u7684\u56fe\u7247\u5730\u5740]")
	}
	return source, nil
}

// This is the bounded native LATEST pipeline, including the actual admitted
// file/code/UA producers. It is not full ToWML: an executed missing module is
// a typed capability failure, never literal text or fake module rows. Original
// nil-model skip branches remain literal exactly as source, not fake modules.
func nativeMessageContentTransform(ctx context.Context, in NativeMemberMessageContentInput) (string, error) {
	if ctx == nil {
		return "", auth.ErrNativeMemberMessage
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	if len(in.Content) == 0 {
		return "", nil
	}
	if len(in.Content) > nativeForumDetailContentLimit || !slices.Equal(legacy.TextFromString(in.Content.String()), in.Content) || in.Now == nil {
		return "", auth.ErrNativeMemberMessage
	}
	source, e := nativeMessageStartIntercept(in.Content.String(), in)
	if e != nil {
		return "", e
	}
	source, e = nativeMessageReadHTML(ctx, source, in.StaticFiles)
	if e != nil {
		return "", e
	}
	source, e = nativeMessageCode(ctx, source, in.Codes, in.Scope)
	if e != nil {
		return "", e
	}
	if e := nativeMessageContentAbsent(source, []string{"[getwml=", "[getART="}, "pre-modules"); e != nil {
		return "", e
	}
	source = strings.ReplaceAll(source, "[classid]", in.ClassID)
	source = strings.ReplaceAll(source, "[parentid]", in.ParentID)
	if nativeMessageCompoundMacro.MatchString(source) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "GetTitle2", Token: "compound macro"}
	}
	source = strings.NewReplacer("[#", "[", "/#", "/", "{#", "{").Replace(source)
	modules := []string{"wml", "article", "bbs", "bbsre", "bbstopic", "download", "dl", "album", "rizhi", "weibo", "games", "users", "airplane", "hotel", "paimai", "chat", "clanchat", "guangbo", "novel", "section", "wabao", "wapindex", "class", "tag", "tagpic", "tagbbs", "getwml", "getART", "guessbook", "picture", "shop", "video", "ring", "link", "linkactive", "yuehui", "online", "adlink", "gongqiu"}
	for _, module := range modules {
		if strings.Contains(source, "["+module+"=") {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "GetAllMid", Token: module}
		}
	}
	// getExtendFun occurs before UBBCode and fullwidth unescaping, so fullwidth
	// [br] must remain a literal [br] after the final pass, not a new line.
	source = strings.NewReplacer("txwldh.com", "txwldh.co\uff4d", "///", "<br/>", "[br]", "<br/>", "[tab]", "&nbsp;", "&amp;gt;", "&gt;", "&amp;lt;", "&lt;").Replace(source)
	hr := "<hr/>"
	if in.Ver == "1" {
		hr = "<br/>----------<br/>"
	}
	source = strings.ReplaceAll(source, "[hr]", hr)
	if in.Ver == "1" {
		source = strings.NewReplacer("[/div][div=", "[/div]<br/>[div=", "[/li][li]", "<br/>", "[/li]", "", "[li]", "").Replace(source)
	} else {
		source = strings.NewReplacer("[li]", "<li class=\"ulli\">", "[/li]", "</li>").Replace(source)
	}
	source = strings.NewReplacer("[left]", "</p><p align=\"left\">", "[center]", "</p><p align=\"center\">", "[right]", "</p><p align=\"right\">").Replace(source)
	path := strings.TrimPrefix(in.Path, "/")
	function := strings.ToLower(strings.Split(strings.Split(path, "/")[0], ".")[0])
	if strings.Contains("admin,wapindex,myfile,search,version,wapgetpw,waplogin,waplogout,wapreg,wapregsite", function) {
		function = "wapindex"
	}
	filename := strings.Split(path, "?")[0]
	parts := strings.Split(filename, "/")
	filename = strings.ToLower(strings.Split(parts[len(parts)-1], ".")[0])
	source = strings.NewReplacer("[func]", function, "[filen]", filename).Replace(source)
	for _, item := range []struct {
		token   string
		produce func(time.Time) (string, error)
	}{
		{"[now]", func(now time.Time) (string, error) {
			date, e := legacy.CLRBusinessDateTime(now, 0)
			if e != nil {
				return "", e
			}
			text, e := legacy.FormatCLRVisitGeneralDateZhCN(date)
			return text.String(), e
		}},
		{"[year]", func(now time.Time) (string, error) { return strconv.Itoa(now.Year()), nil }},
		{"[month]", func(now time.Time) (string, error) { return strconv.Itoa(int(now.Month())), nil }},
		{"(month)", func(now time.Time) (string, error) { return strconv.Itoa(int(now.Month())), nil }},
		{"[day]", func(now time.Time) (string, error) { return strconv.Itoa(now.Day()), nil }},
		{"(day)", func(now time.Time) (string, error) { return strconv.Itoa(now.Day()), nil }},
		{"[hour]", func(now time.Time) (string, error) { return strconv.Itoa(now.Hour()), nil }},
		{"(hour)", func(now time.Time) (string, error) { return strconv.Itoa(now.Hour()), nil }},
		{"[minute]", func(now time.Time) (string, error) { return strconv.Itoa(now.Minute()), nil }},
		{"(minute)", func(now time.Time) (string, error) { return strconv.Itoa(now.Minute()), nil }},
		{"[second]", func(now time.Time) (string, error) { return strconv.Itoa(now.Second()), nil }},
		{"(second)", func(now time.Time) (string, error) { return strconv.Itoa(now.Second()), nil }},
		{"[date]", func(now time.Time) (string, error) { return now.Format("2006/1/2"), nil }},
		{"[time]", func(now time.Time) (string, error) { return now.Format("15:04:05"), nil }},
	} {
		if !strings.Contains(source, item.token) {
			continue
		}
		now, e := in.Now()
		if e != nil {
			return "", e
		}
		text, e := item.produce(now.In(legacy.Shanghai()))
		if e != nil {
			return "", e
		}
		source = strings.ReplaceAll(source, item.token, text)
	}
	source, e = nativeMessageContentIdentity(ctx, source, in)
	if e != nil {
		return "", e
	}
	if in.CommonSite != nil {
		for _, token := range []string{"[keywords]", "[descriptions]", "[description]", "[imageurl]", "[/times]"} {
			if strings.Index(source, token) > 0 {
				return "", &NativeMemberMessageContentCapabilityError{Stage: "actual initial site metadata fields", Token: token}
			}
		}
	}
	if e := nativeMessageContentAbsent(source, []string{"[weekday]", "[ttcc]", "[myaction]", "[vs]", "[vs2]", "[vs3]", "[nv]", "[json=nv]", "[shopcard]", "[shopcar]", "[vtoday]", "[vyestaday]", "[vtotal]", "[vweek]", "[vmonth]", "[online]", "[valltotal]", "[message]", "[automsg]", "[automsg2]", "[showhtml]"}, "getExtendFun data/identity"); e != nil {
		return "", e
	}
	source, e = nativeMessageContentUI(source, in)
	if e != nil {
		return "", e
	}
	// Original ordinary-message matching is case-sensitive, unlike the forum
	// basic-UBB helper. Unknown [quote]/[code]-formatting are not invented here.
	if in.Ver == "0" && (strings.Contains(source, "[/url]") || strings.Contains(source, "[/img]") || strings.Contains(source, "[/text]")) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "UBB editor interactions", Token: in.Ver}
	}
	if strings.Index(source, "[/img]") > 0 {
		source = nativeMessageImagePlain.ReplaceAllString(source, `<img src="$1" alt="."/>`)
		source = nativeMessageImageCaption.ReplaceAllString(source, `<img src="$1" alt="$2"/>`)
	}
	if strings.Index(source, "[/url]") > 0 {
		source = nativeMessageURLPlain.ReplaceAllString(source, `<a href="$1">$1</a>`)
		source = nativeMessageURLCaption.ReplaceAllString(source, `<a href="$1">$2</a>`)
	}
	if strings.Index(source, "[/text]") > 0 {
		source = regexp.MustCompile(`\[text\]([\s\S]*?)\[/text\]`).ReplaceAllString(source, "$1")
	}
	source, e = nativeMessageContentSourceControls(source, in)
	if e != nil {
		return "", e
	}
	for _, tag := range []string{"i", "u", "b"} {
		if strings.Index(source, "[/"+tag+"]") > 0 {
			source = regexp.MustCompile(`\[`+tag+`\]([\s\S]*?)\[/`+tag+`\]`).ReplaceAllString(source, "<"+tag+">$1</"+tag+">")
		}
	}
	for _, item := range []struct{ tag, html string }{{"font", `<font face='$1'>$2</font>`}, {"size", `<font size='$1'>$2</font>`}, {"backcolor", `<span style='background-color: $1'>$2</span>`}, {"forecolor", `<font color='$1'>$2</font>`}} {
		if strings.Index(source, "[/"+item.tag+"]") > 0 {
			replacement := item.html
			if in.Ver == "1" {
				replacement = "$2"
			}
			source = regexp.MustCompile(`\[`+item.tag+`=(.[^\]]*)\]([\s\S]*?)\[/`+item.tag+`\]`).ReplaceAllString(source, replacement)
		}
	}
	if strings.Index(source, "[img=") > 0 {
		replacement := `<img border="0" src="$3" alt="${1}X${2}" width="$1" height="$2"/>`
		if in.Ver == "1" {
			replacement = `<img src="$3" alt="${1}X${2}"/>`
		}
		source = regexp.MustCompile(`\[img=*([0-9]*),*([0-9]*)\]([\s\S]*?)\[/img]`).ReplaceAllString(source, replacement)
	}
	if strings.Index(source, "[/strike]") > 0 {
		replacement := "<strike>$1</strike>"
		if in.Ver == "1" {
			replacement = "$1"
		}
		source = regexp.MustCompile(`\[strike\]([\s\S]*?)\[/strike\]`).ReplaceAllString(source, replacement)
	}
	if strings.Contains(source, "[form2]") || strings.Contains(source, "[/form2]") {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "UBB native search form", Token: "form2"}
	}
	for _, token := range []string{"bgsound", "call", "map", "shopstate", "back", "return", "index", "css", "rndurl", "rndtxt", "imgurl", "iframe", "float", "getform", "picurl8", "picurl9", "picurl10", "movie", "audio", "msg", "friend", "anchor", "input", "option", "sel", "ancho", "input2", "option2", "sel2", "button2", "urlancho", "search", "key", "new", "hot", "re", "good", "days", "login", "mobi", "coin", "grade", "vip", "tq", "codo", "tab", "fly", "mtu"} {
		if strings.Index(source, "[/"+token+"]") > 0 {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "UBBCode", Token: token}
		}
	}
	source, e = nativeMessageContentTail(source, in)
	if e != nil {
		return "", e
	}
	source = strings.NewReplacer("\uff3b", "[", "\uff3d", "]").Replace(source)
	source = strings.ReplaceAll(source, "[sid]", in.SID)
	if in.DefaultLang == "1" && in.Lang == "0" {
		text, e := nativeMessageNLSConvert(legacy.TextFromString(source), false)
		if e != nil {
			return "", e
		}
		source = text.String()
	}
	if in.DefaultLang == "0" && in.Lang == "1" {
		text, e := nativeMessageNLSConvert(legacy.TextFromString(source), true)
		if e != nil {
			return "", e
		}
		source = text.String()
	}
	for _, word := range strings.Split(in.AllFilter.String()+"|ogaonxioanroen", "|") {
		word = legacy.TextFromString(word).Trim().String()
		if word != "" {
			source = strings.ReplaceAll(source, word, "***")
		}
	}
	source = strings.NewReplacer("eval", "***", "atob", "***").Replace(source)
	if nativeForumContentDynamicHTML.MatchString(source) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "active HTML native port", Token: "interactive HTML"}
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	return source, nil
}

func NativeMemberMessageOrdinaryContent(ctx context.Context, in NativeMemberMessageContentInput) (string, error) {
	source, e := nativeMessageContentTransform(ctx, in)
	if e != nil {
		return "", e
	}
	// Validate the original produced fragment directly. Never strip a failed
	// link, image, style or control and present the narrowed result as original.
	body := frontend.BookViewContent{HTML: source}
	rendered, e := frontend.RenderBookViewContent(&body)
	if e != nil {
		return "", e
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	return string(rendered), nil
}

func (s NativeMemberMessageService) messageContentInput(p nativeMessagePage, content legacy.Text) (NativeMemberMessageContentInput, error) {
	settings := make([]legacy.Text, 3)
	for i, key := range []string{"KL_URL_FILTER", "KL_IMG_FILTER", "KL_Filter_All"} {
		value, e := s.Pages.setting(key)
		if e != nil {
			return NativeMemberMessageContentInput{}, e
		}
		settings[i] = value
	}
	parent := "0"
	if p.page.class != nil {
		parent = strconv.FormatInt(p.page.class.ParentID, 10)
	}
	token := ""
	if p.page.envelope.Identity.Member != nil {
		token = p.page.envelope.Identity.Member.SID1().String()
	}
	suffix := "-" + p.page.display.Ver.String() + "-" + p.page.envelope.SIDFields.CS.String() + "-" + p.page.display.Lang.String() + "-" + p.page.myUA.String() + "-" + p.page.display.Width.String()
	if p.page.context.SID != token+suffix {
		return NativeMemberMessageContentInput{}, auth.ErrNativeMemberMessage
	}
	return NativeMemberMessageContentInput{Content: content, SiteID: p.page.context.SiteID, ClassID: p.page.context.ClassID, ParentID: parent, SID: p.page.context.SID, Ver: p.page.display.Ver.String(), Lang: p.page.context.Lang, DefaultLang: auth.NativeMemberMessagePart(p.page.envelope.Site.Version, 1), Path: frontend.MemberMessageDetailPath + "?" + url.Values{"id": {p.idText}}.Encode(), UserID: strconv.FormatInt(p.scope.UserID, 10), SiteVIP: p.page.envelope.Site.SiteVIP, CommonUser: p.page.user, CommonClass: p.page.class, CommonSite: p.page.envelope.Site, CommonNickname: slices.Clone(p.page.nickname), SID1: token, SID2: suffix, CSS: p.page.envelope.SIDFields.CS.String(), MyUA: slices.Clone(p.page.myUA), Width: slices.Clone(p.page.display.Width), IP: p.page.ip, HTTPStart: slices.Clone(s.HTTPStart), Matching: s.Pages.Matching, URLFilter: settings[0], ImageFilter: settings[1], AllFilter: settings[2], Now: s.clock, StaticFiles: s.StaticFiles, Codes: s.Codes, UAs: s.UAs, Scope: p.scope}, nil
}

func (s NativeMemberMessageService) messageContent(ctx context.Context, p nativeMessagePage, content legacy.Text) (string, error) {
	in, e := s.messageContentInput(p, content)
	if e != nil {
		return "", e
	}
	return NativeMemberMessageOrdinaryContent(ctx, in)
}
