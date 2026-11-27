package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeAlbumTerminal struct{ Result frontend.MemberAlbumResult }

func (e *nativeAlbumTerminal) Error() string { return "native album original terminal" }
func nativeAlbumTerminalView(f nativeAlbumFrame, outcome frontend.MemberAlbumOutcome, message string) (frontend.MemberAlbumView, error) {
	result, e := nativeAlbumUnavailable(f, outcome, message)
	if e != nil {
		return frontend.MemberAlbumView{}, e
	}
	return frontend.MemberAlbumView{}, &nativeAlbumTerminal{Result: result}
}
func (s NativeMemberAlbumService) dispatch(ctx context.Context, r *http.Request, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	switch f.base.Kind {
	case frontend.MemberAlbumOverview:
		return s.overview(ctx, f)
	case frontend.MemberAlbumList, frontend.MemberAlbumPublicList:
		return s.list(ctx, f)
	case frontend.MemberAlbumSearch:
		return s.search(f)
	case frontend.MemberAlbumDetail:
		return s.detail(ctx, r, f)
	case frontend.MemberAlbumReplies:
		return s.replies(ctx, r, f)
	case frontend.MemberAlbumUpload:
		return s.upload(ctx, r, f)
	case frontend.MemberAlbumEdit, frontend.MemberAlbumMove:
		return s.photoEditor(ctx, r, f)
	case frontend.MemberAlbumDelete, frontend.MemberAlbumCategoryDelete:
		return s.deletion(ctx, r, f)
	case frontend.MemberAlbumCategories, frontend.MemberAlbumCategoryEdit:
		return s.categories(ctx, r, f)
	case frontend.MemberAlbumResize:
		return s.resize(ctx, r, f)
	}
	return frontend.MemberAlbumView{}, auth.ErrNativeMemberAlbum
}
func nativeAlbumDate(value legacy.CLRDateTimeValue) (string, error) {
	text, e := legacy.FormatCLRReplyDateZhCN(legacy.TextFromString("{0:MM-dd HH:mm}"), value)
	return text.String(), e
}
func nativeAlbumNumber(value int64) string { return strconv.FormatInt(value, 10) }
func nativeAlbumFileURL(value legacy.Text) (string, error) {
	if value == nil {
		return "", legacy.ErrCLRNullString
	}
	text := strings.ReplaceAll(value.String(), "\\", "/")
	if strings.HasPrefix(text, "http://") || strings.HasPrefix(text, "https://") {
		return text, nil
	}
	if strings.HasPrefix(text, "/") {
		return text, nil
	}
	if strings.HasPrefix(text, "album/") {
		return "/" + text, nil
	}
	return "/album/" + text, nil
}
func (s NativeMemberAlbumService) renderContent(ctx context.Context, f nativeAlbumFrame, value legacy.Text) (string, error) {
	if s.Content == nil {
		return "", auth.ErrNativeMemberAlbum
	}
	return s.Content(ctx, NativeMemberAlbumContent{Content: value, Context: f.base.PageContext, Site: f.page.envelope.Site, Class: f.page.class, Ver: f.page.display.Ver.String(), Path: f.path, UserID: nativeAlbumNumber(f.scope.ActorID)})
}
func (s NativeMemberAlbumService) fragment(ctx context.Context, f nativeAlbumFrame, value legacy.Text) (*frontend.BookListFragment, error) {
	if len(value) == 0 {
		return nil, nil
	}
	content, e := s.renderContent(ctx, f, value)
	if e != nil {
		return nil, e
	}
	// Renderer definitions are code, whereas original WML content is data.
	// Preserve literal braces without allowing content to evaluate Go slots.
	content = strings.ReplaceAll(content, "{{", "{{\"{{\"}}")
	return &frontend.BookListFragment{Template: content, Values: map[string]string{}}, nil
}
func (s NativeMemberAlbumService) ads(ctx context.Context, f nativeAlbumFrame, detail bool) (*frontend.BookListFragment, *frontend.BookListFragment, error) {
	ad, e := s.Store.ReadAlbumAds(ctx, f.scope)
	if e != nil || ad == nil {
		return nil, nil, e
	}
	top, bottom := ad.SecondShowTop, ad.SecondShowDown
	if detail {
		top, bottom = ad.ThreeShowTop, ad.ThreeShowDown
	}
	a, e := s.fragment(ctx, f, top)
	if e != nil {
		return nil, nil, e
	}
	b, e := s.fragment(ctx, f, bottom)
	return a, b, e
}
func (s NativeMemberAlbumService) photo(f nativeAlbumFrame, book *auth.WAPAlbumBook, index int64, public bool) (frontend.MemberAlbumPhoto, error) {
	if book == nil {
		return frontend.MemberAlbumPhoto{}, auth.ErrNativeMemberAlbum
	}
	date, e := nativeAlbumDate(book.Date)
	if e != nil {
		return frontend.MemberAlbumPhoto{}, e
	}
	title := book.Title
	if public && f.base.Variant == "HTML" && len(title) > 8 {
		title = title[:8]
	}
	image, e := nativeAlbumFileURL(book.Image)
	if e != nil {
		return frontend.MemberAlbumPhoto{}, e
	}
	id := nativeAlbumNumber(book.ID)
	row := frontend.MemberAlbumPhoto{ID: id, IndexText: nativeAlbumNumber(index), Title: title.String(), Clicks: nativeAlbumNumber(book.Clicks), Replies: nativeAlbumNumber(book.Replies), UploadedAt: date, Hidden: book.IsHidden == 1, Thumbnail: frontend.MemberAlbumImage{URL: image, Alt: title.String()}, Detail: f.link(frontend.MemberAlbumDetailPath, "photo-"+id, title.String(), url.Values{"id": {id}, "lpage": {f.base.OriginalPage}})}
	if !public && f.base.Kind == frontend.MemberAlbumList && f.base.Admission.Owner {
		for _, op := range []struct {
			target, key, label string
			dest               **frontend.BookListLink
		}{{frontend.MemberAlbumMovePath, "move", "\u79fb\u52a8", &row.Move}, {frontend.MemberAlbumEditPath, "edit", "\u4fee\u6539", &row.Edit}, {frontend.MemberAlbumDeletePath, "delete", "\u5220\u9664", &row.Delete}} {
			q := url.Values{"action": {"del"}, "classid": {"0"}, "id": {id}, "page": {f.base.OriginalPage}, "smalltypeid": {f.base.SmallTypeID}, "backurl": {f.base.BackURL}}
			if op.key == "move" {
				q.Set("smalltypeid", nativeAlbumNumber(book.SmallType))
				q.Set("toclassid", nativeAlbumNumber(book.ClassID))
			}
			if op.key == "edit" {
				q.Set("backurl", "")
			}
			link := f.link(op.target, op.key+"-"+id, op.label, q)
			*op.dest = &link
		}
	}
	if !public && f.base.Kind == frontend.MemberAlbumList && f.base.Variant == "HTML" {
		if book.File == nil {
			return row, legacy.ErrCLRNullString
		}
		for _, file := range strings.Split(book.File.String(), "|") {
			if strings.TrimSpace(file) == "" {
				continue
			}
			address, e := nativeAlbumFileURL(legacy.TextFromString(file))
			if e != nil {
				return row, e
			}
			row.Images = append(row.Images, frontend.MemberAlbumImage{URL: address, Alt: book.Title.String()})
		}
	}
	return row, nil
}
func nativeAlbumCategory(f nativeAlbumFrame, book *auth.WAPAlbumListSubject, editor bool) (frontend.MemberAlbumCategory, error) {
	if book == nil {
		return frontend.MemberAlbumCategory{}, auth.ErrNativeMemberAlbum
	}
	id := nativeAlbumNumber(book.ID)
	row := frontend.MemberAlbumCategory{ID: id, Order: nativeAlbumNumber(book.OrderNum), Title: book.Name.String(), Link: f.link(frontend.MemberAlbumListPath, "category-"+id, book.Name.String(), url.Values{"smalltypeid": {id}, "touserid": {f.base.Admission.TargetUserID}, "backurl": {f.base.BackURL}})}
	if editor {
		edit := f.link(frontend.MemberAlbumCategoryEditPath, "edit-"+id, "\u4fee\u6539", url.Values{"id": {id}, "backurl": {f.base.BackURL}})
		del := f.link(frontend.MemberAlbumCategoryDeletePath, "delete-"+id, "\u5220\u9664", url.Values{"action": {"del"}, "id": {id}, "page": {f.base.OriginalPage}, "favtypeid": {f.base.SmallTypeID}, "backurl": {f.base.BackURL}})
		row.Edit, row.Delete = &edit, &del
	}
	return row, nil
}
func (s NativeMemberAlbumService) overview(ctx context.Context, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	if view.Admission.TargetUserID == "" {
		return frontend.MemberAlbumView{}, &nativeAlbumTerminal{Result: nativeAlbumLogin(*f)}
	}
	target, e := f.get("touserid")
	if e != nil {
		return view, e
	}
	var out auth.NativeAlbumOverviewResult
	if f.action != "godel" {
		out, e = auth.ReadNativeAlbumOverview(ctx, f.scope, target, s.Store)
		if e != nil {
			return view, e
		}
	}
	body := &frontend.MemberAlbumOverviewView{RecentNull: out.Photos == nil, CategoriesNull: out.Categories == nil}
	for i, book := range out.Photos {
		row, e := s.photo(*f, book, int64(i+1), false)
		if e != nil {
			return view, e
		}
		body.Recent = append(body.Recent, row)
	}
	for _, book := range out.Categories {
		row, e := nativeAlbumCategory(*f, book, false)
		if e != nil {
			return view, e
		}
		body.Categories = append(body.Categories, row)
	}
	body.DefaultCategory = f.link(frontend.MemberAlbumListPath, "default", "\u9ed8\u8ba4\u7c7b\u522b", url.Values{"touserid": {view.Admission.TargetUserID}, "smalltypeid": {"0"}, "backurl": {view.BackURL}})
	body.ViewAll = f.link(frontend.MemberAlbumListPath, "all", "\u67e5\u770b\u5168\u90e8", url.Values{"touserid": {view.Admission.TargetUserID}, "backurl": {view.BackURL}})
	if view.Admission.Owner {
		upload := f.link(frontend.MemberAlbumUploadPath, "upload", "\u4e0a\u4f20\u76f8\u7247", nil)
		add := f.link(frontend.MemberAlbumCategoriesPath, "add-category", "\u6dfb\u52a0\u7c7b\u522b", url.Values{"backurl": {view.BackURL}})
		body.Upload, body.AddCategory = &upload, &add
	}
	view.Overview = body
	return view, nil
}
func (s NativeMemberAlbumService) search(f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	key, e := f.get("key")
	if e != nil {
		return view, e
	}
	kind, e := f.get("type")
	if e != nil {
		return view, e
	}
	selected := kind.String()
	if selected != "author" && selected != "days" {
		selected = "title"
	}
	options := []frontend.MemberAlbumOption{{Value: "title", Label: "\u6807\u9898", Selected: selected == "title"}, {Value: "author", Label: "\u4f5c\u8005", Selected: selected == "author"}, {Value: "days", Label: "\u6700\u8fd1\u5929\u6570", Selected: selected == "days"}}
	view.List = &frontend.MemberAlbumListView{Search: &frontend.MemberAlbumForm{Name: "search", ActionURL: frontend.MemberAlbumPublicListPath, Method: "get", SubmitLabel: "\u67e5\u8be2", HiddenFields: f.hidden([]string{"action", "siteid", "classid", "sid"}, "search", "", nil), Fields: []frontend.MemberAlbumField{{Name: "key", Label: "\u5173\u952e\u5b57", Kind: "text", Value: key.String()}, {Name: "type", Label: "\u7c7b\u578b", Kind: "select", Value: selected, Options: options}}}}
	return view, nil
}
func (s NativeMemberAlbumService) list(ctx context.Context, f *nativeAlbumFrame) (frontend.MemberAlbumView, error) {
	view := f.base
	public := view.Kind == frontend.MemberAlbumPublicList
	input := auth.NativeAlbumListInput{Scope: f.scope, ActorText: legacy.TextFromString("0"), Public: public, DefaultPageSize: f.page.envelope.Site.MaxPerPageDefault}
	if member := f.page.envelope.Identity.Member; member != nil {
		input.ActorText = member.PasswordIdentity().UserIDText
	}
	var e error
	input.TargetText, e = f.get("touserid")
	if e != nil {
		return view, e
	}
	input.SmallTypeText, e = f.get("smalltypeid")
	if e != nil {
		return view, e
	}
	input.Key, e = f.get("key")
	if e != nil {
		return view, e
	}
	input.Page, e = f.get("page")
	if e != nil {
		return view, e
	}
	input.TotalHint, e = f.get("getTotal")
	if e != nil {
		return view, e
	}
	input.SearchType, e = f.get("type")
	if e != nil {
		return view, e
	}
	input.Action = legacy.TextFromString(f.action)
	if f.page.class != nil {
		input.ClassPageSize = f.page.class.IsModel
	}
	if !public && view.Admission.TargetUserID == "" {
		return view, &nativeAlbumTerminal{Result: nativeAlbumLogin(*f)}
	}
	var data auth.NativeAlbumListResult
	if public || f.action != "godel" {
		data, e = auth.ReadNativeAlbumList(ctx, input, s.Store)
		if e != nil {
			return view, e
		}
		view.OriginalPage = nativeAlbumNumber(data.CurrentPage)
		f.base.OriginalPage = view.OriginalPage
	}
	body := &frontend.MemberAlbumListView{RowsNull: data.Rows == nil}
	for i, book := range data.Rows {
		row, e := s.photo(*f, book, data.Index+int64(i+1), public)
		if e != nil {
			return view, e
		}
		body.Rows = append(body.Rows, row)
	}
	if public {
		body.LayoutKind = "6*130*0"
		if f.page.class != nil && view.ClassID != "0" {
			view.Title = f.page.class.Name
			if f.page.class.SiteImg != "" {
				body.LogoURL = "/" + strings.TrimPrefix(f.page.class.SiteImg, "/")
			}
			body.Introduction, e = s.fragment(ctx, *f, legacy.TextFromString(f.page.class.Introduce))
			if e != nil {
				return view, e
			}
		}
		upload := f.link(frontend.MemberAlbumUploadPath, "upload", "\u4e0a\u4f20\u76f8\u7247", nil)
		body.Upload = &upload
		body.Navigation = []frontend.BookListLink{f.link(frontend.MemberAlbumPublicListPath, "all", "\u6240\u6709\u76f8\u7247", url.Values{"classid": {"0"}}), f.link(frontend.MemberAlbumPublicListPath, "new", "\u6700\u65b0", url.Values{"action": {"new"}}), f.link(frontend.MemberAlbumPublicListPath, "hot", "\u6700\u70ed", url.Values{"action": {"hot"}}), f.link(frontend.MemberAlbumSearchPath, "search", "\u67e5\u8be2", nil)}
		if view.Variant == "TEXT" {
			classes, e := s.Store.ReadAlbumClassOptions(ctx, f.scope)
			if e != nil {
				return view, e
			}
			options := []frontend.MemberAlbumOption{{Value: "0", Label: "\u6240\u6709\u76f8\u7247", Selected: view.ClassID == "0"}}
			for _, class := range classes {
				options = append(options, frontend.MemberAlbumOption{Value: nativeAlbumNumber(class.ClassID), Label: class.Name, Selected: view.ClassID == nativeAlbumNumber(class.ClassID)})
			}
			body.Search = &frontend.MemberAlbumForm{Name: "sort", ActionURL: frontend.MemberAlbumPublicListPath, Method: "get", SubmitLabel: "\u5206\u7c7b", HiddenFields: f.hidden([]string{"siteid"}, "", "", nil), Fields: []frontend.MemberAlbumField{{Name: "sort", Label: "\u5206\u7c7b", Kind: "select", Value: view.ClassID, Options: options}}}
		}
		view.TopAd, view.BottomAd, e = s.ads(ctx, *f, false)
		if e != nil {
			return view, e
		}
	} else {
		if data.Category != nil {
			view.Title = data.Category.Name.String()
		}
		if view.Admission.Owner {
			upload := f.link(frontend.MemberAlbumUploadPath, "upload", "\u4e0a\u4f20\u76f8\u7247", url.Values{"smalltypeid": {view.SmallTypeID}})
			body.Upload = &upload
		}
		method := "post"
		if view.Variant == "TEXT" {
			method = "get"
		}
		body.Search = &frontend.MemberAlbumForm{Name: "search", ActionURL: f.path, Method: method, SubmitLabel: "\u67e5\u8be2", HiddenFields: f.hidden([]string{"action", "siteid", "classid", "touserid", "backurl", "smalltypeid", "sid"}, "class", "", map[string]string{"touserid": view.Admission.TargetUserID}), Fields: []frontend.MemberAlbumField{{Name: "key", Label: "\u5173\u952e\u5b57", Kind: "text", Size: 5, Value: input.Key.String()}}}
		body.Navigation = []frontend.BookListLink{f.link(frontend.MemberAlbumOverviewPath, "album", "\u8fd4\u56de\u76f8\u518c", url.Values{"touserid": {view.Admission.TargetUserID}, "backurl": {view.BackURL}})}
	}
	extra := url.Values{"gettotal": {nativeAlbumNumber(data.Total)}, "key": {input.Key.String()}, "action": {f.action}}
	if public {
		extra.Set("type", input.SearchType.String())
	} else {
		extra.Set("touserid", view.Admission.TargetUserID)
		extra.Set("smalltypeid", view.SmallTypeID)
	}
	if data.PageSize > 0 {
		body.TopPager = nativeAlbumPager(*f, f.path, data.Total, data.PageSize, data.CurrentPage, "page", extra)
		body.BottomPager = nativeAlbumPager(*f, f.path, data.Total, data.PageSize, data.CurrentPage, "page", extra)
	}
	view.List = body
	return view, nil
}

// The pager carries actual count/page inputs and canonical HTML navigation.
// Original provider page-size/int conversion remains in the read kernel.
func nativeAlbumPager(f nativeAlbumFrame, target string, total, size, page int64, field string, extra url.Values) *frontend.MemberAlbumPager {
	pages := int64(0)
	if size > 0 {
		pages = total / size
		if total%size != 0 {
			pages++
		}
	}
	pager := &frontend.MemberAlbumPager{Summary: "\u7b2c" + nativeAlbumNumber(page) + "/" + nativeAlbumNumber(pages) + "\u9875 \u5171" + nativeAlbumNumber(total) + "\u6761"}
	for _, item := range []struct {
		n          int64
		key, label string
	}{{1, "first", "\u9996\u9875"}, {page - 1, "previous", "\u4e0a\u9875"}, {page + 1, "next", "\u4e0b\u9875"}, {pages, "last", "\u5c3e\u9875"}} {
		if item.n < 1 || item.n > pages || item.n == page {
			continue
		}
		q := url.Values{}
		for k, v := range extra {
			q[k] = v
		}
		q.Set(field, nativeAlbumNumber(item.n))
		pager.Links = append(pager.Links, f.link(target, item.key, item.label, q))
	}
	hidden := []frontend.NativeHiddenField{{Name: "siteid", Value: f.base.SiteID}, {Name: "classid", Value: f.base.ClassID}}
	if f.base.SID != "" {
		hidden = append(hidden, frontend.NativeHiddenField{Name: "sid", Value: f.base.SID})
	}
	for _, name := range []string{"action", "id", "touserid", "smalltypeid", "lpage", "gettotal", "key", "type"} {
		if name != field && extra.Has(name) {
			hidden = append(hidden, frontend.NativeHiddenField{Name: name, Value: extra.Get(name)})
		}
	}
	pager.Jump = &frontend.MemberAlbumForm{Name: "pager", ActionURL: target, Method: "get", SubmitLabel: "\u8df3\u8f6c", HiddenFields: hidden, Fields: []frontend.MemberAlbumField{{Name: field, Kind: "text", Value: nativeAlbumNumber(page)}}}
	return pager
}
