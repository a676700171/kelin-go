package httpapp

import (
	"database/sql"
	_ "embed"
	"errors"
	"html/template"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"kelin-go/internal/repository"
)

var ErrNativeAdminForumWebPreviewDisplay = errors.New("invalid native WEB forum preview display input")

type nativeAdminForumWebPreviewDisplayPost struct {
	Raw                                                                             repository.NativeAdminForumWebPreviewPost
	Title, Author, Publisher, Date, ReplyCount, SignInPoints, RewardPoints, Content template.HTML
}

type nativeAdminForumWebPreviewDisplayReply struct {
	Raw                     repository.NativeAdminForumWebPreviewReply
	ID, Floor               int64
	Nickname, Date, Content template.HTML
	StatusImage             string
}

type nativeAdminForumWebPreviewDisplayPager struct {
	Page               int
	Label              template.HTML
	Before             template.HTML
	After              template.HTML
	Selected, Disabled bool
}

type nativeAdminForumWebPreviewDisplayView struct {
	NativeAdminForumWebPreviewPresentation
	Action       string
	Post         *nativeAdminForumWebPreviewDisplayPost
	Replies      []nativeAdminForumWebPreviewDisplayReply
	Pager        []nativeAdminForumWebPreviewDisplayPager
	Summary      template.HTML
	ShowInputBox bool
	Script       template.JS
}

//go:embed assets/native_admin_forum_web_preview.html
var nativeAdminForumWebPreviewDisplayHTML string

//go:embed assets/native-admin-forum-web-preview.js
var nativeAdminForumWebPreviewDisplayJS string

var nativeAdminForumWebPreviewDisplayTemplate = template.Must(template.New("native-admin-forum-web-preview").Parse(nativeAdminForumWebPreviewDisplayHTML))

// The original Repeater emits DataBinder.Eval directly. Invalid NullString is
// DBNull and displays empty; valid values are neither decoded nor WAP/UBBized.
func nativeAdminForumWebPreviewDisplayRaw(cell sql.NullString) (template.HTML, error) {
	if !cell.Valid {
		return "", nil
	}
	if !utf8.ValidString(cell.String) {
		return "", ErrNativeAdminForumWebPreviewDisplay
	}
	return template.HTML(cell.String), nil
}

func nativeAdminForumWebPreviewDisplayViewOf(input NativeAdminForumWebPreviewPresentation) (nativeAdminForumWebPreviewDisplayView, error) {
	fail := func() (nativeAdminForumWebPreviewDisplayView, error) {
		return nativeAdminForumWebPreviewDisplayView{}, ErrNativeAdminForumWebPreviewDisplay
	}
	p := input.Page
	if input.SiteID <= 0 || input.ActorID <= 0 || p.BookID <= 0 || input.PagerToken == "" ||
		!utf8.ValidString(input.PagerToken) || strings.ContainsRune(input.PagerToken, 0) || !utf8.ValidString(input.LoadTime) || !utf8.ValidString(input.PagerInput) ||
		p.PageSize != repository.NativeAdminForumWebPreviewPageSize || p.Page < 1 || p.Total < 0 || p.Total > math.MaxInt32 || len(p.Replies) > 30 {
		return fail()
	}
	pages := int64(1)
	if p.Total > 0 {
		pages = (p.Total-1)/30 + 1
	}
	if int64(p.Pages) != pages || p.Page > p.Pages {
		return fail()
	}
	if p.Post != nil && (p.Post.ID != p.BookID || p.Post.SiteID <= 0) {
		return fail()
	}
	input.Page = repository.CloneNativeAdminForumWebPreviewPage(input.Page)
	out := nativeAdminForumWebPreviewDisplayView{
		NativeAdminForumWebPreviewPresentation: input,
		Action:                                 "/bbs/viewUser.html?bookid=" + strconv.FormatInt(p.BookID, 10),
		Script:                                 template.JS(nativeAdminForumWebPreviewDisplayJS),
	}
	if post := input.Page.Post; post != nil {
		projected := &nativeAdminForumWebPreviewDisplayPost{Raw: *post}
		for _, field := range []struct {
			raw     sql.NullString
			display *template.HTML
		}{
			{post.Title, &projected.Title}, {post.Author, &projected.Author}, {post.Publisher, &projected.Publisher},
			{post.Date, &projected.Date}, {post.ReplyCount, &projected.ReplyCount}, {post.SignInPoints, &projected.SignInPoints},
			{post.RewardPoints, &projected.RewardPoints}, {post.Content, &projected.Content},
		} {
			value, err := nativeAdminForumWebPreviewDisplayRaw(field.raw)
			if err != nil {
				return fail()
			}
			*field.display = value
		}
		out.Post = projected
	}
	offset, previous := int64(p.Page-1)*30, int64(math.MaxInt64)
	for i, reply := range input.Page.Replies {
		if reply.ID <= 0 || reply.BookID != p.BookID || reply.Floor != offset+int64(i)+1 || i > 0 && reply.ID >= previous {
			return fail()
		}
		previous = reply.ID
		projected := nativeAdminForumWebPreviewDisplayReply{Raw: reply, ID: reply.ID, Floor: reply.Floor}
		for _, field := range []struct {
			raw     sql.NullString
			display *template.HTML
		}{
			{reply.Nickname, &projected.Nickname}, {reply.Date, &projected.Date}, {reply.Content, &projected.Content},
		} {
			value, err := nativeAdminForumWebPreviewDisplayRaw(field.raw)
			if err != nil {
				return fail()
			}
			*field.display = value
		}
		status, err := nativeAdminForumWebPreviewDisplayRaw(reply.IsCheck)
		if err != nil {
			return fail()
		}
		projected.StatusImage = "/NetImages/" + string(status) + ".gif"
		out.Replies = append(out.Replies, projected)
	}
	if p.Total > 0 {
		out.Pager = nativeAdminForumWebPreviewDisplayPagerChoices(p.Page, p.Pages)
		out.ShowInputBox = p.Pages >= 30
		out.Summary = template.HTML("\u5171" + strconv.FormatInt(p.Total, 10) + "\u6761\u8bb0\u5f55\uff01\u5171" + strconv.Itoa(p.Pages) + "\u9875\uff0c\u7b2c" + strconv.Itoa(p.Page) + "\u9875\uff0c\u6bcf\u9875" + strconv.Itoa(p.PageSize) + "\u6761\u3002&nbsp;&nbsp;&nbsp;&nbsp;")
	}
	return out, nil
}

// Exact older AspNetPager.dll defaults use PageButtonCount, not the newer
// NumericButtonCount/UrlPaging/Always-dropdown API found on other ASPX pages.
func nativeAdminForumWebPreviewDisplayPagerChoices(page, pages int) []nativeAdminForumWebPreviewDisplayPager {
	button := func(target int, label template.HTML, disabled bool) nativeAdminForumWebPreviewDisplayPager {
		if target < 1 {
			target = 1
		}
		if target > pages {
			target = pages
		}
		return nativeAdminForumWebPreviewDisplayPager{Page: target, Label: label, After: "&nbsp;&nbsp;", Disabled: disabled}
	}
	out := []nativeAdminForumWebPreviewDisplayPager{
		button(1, `<font face="webdings">9</font>`, page == 1),
		button(page-1, `<font face="webdings">3</font>`, page == 1),
	}
	base := (page - 1) / 10 * 10
	end := base + 10
	if end > pages {
		end = pages
	}
	if page > 10 {
		left := button(base, "...", false)
		left.After = "&nbsp;"
		out = append(out, left)
	}
	for index := base + 1; index <= end; index++ {
		out = append(out, nativeAdminForumWebPreviewDisplayPager{Page: index, Label: template.HTML(strconv.Itoa(index)), After: "&nbsp;", Selected: index == page})
	}
	if end < pages {
		right := button(end+1, "...", false)
		right.After = ""
		out = append(out, right)
	}
	next := button(page+1, `<font face="webdings">4</font>`, page == pages)
	next.Before = "&nbsp;&nbsp;"
	out = append(out, next, button(pages, `<font face="webdings">:</font>`, page == pages))
	return out
}

// This is the precise companion entry used by the dedicated WEB service. It
// performs no admission, password gate, click update, public conversion or I/O.
func NewNativeAdminForumWebPreviewDisplayPresenter() NativeAdminForumWebPreviewPresenter {
	return func(input NativeAdminForumWebPreviewPresentation) (string, error) {
		view, err := nativeAdminForumWebPreviewDisplayViewOf(input)
		if err != nil {
			return "", err
		}
		var out strings.Builder
		if err := nativeAdminForumWebPreviewDisplayTemplate.Execute(&out, view); err != nil {
			return "", err
		}
		return out.String(), nil
	}
}
