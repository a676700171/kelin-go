package frontend

import (
	"context"
	_ "embed"
	"errors"
	"html/template"
	"io"
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"
)

const BookViewUBBPath = "/bbs/book_view_ubb.html"

//go:embed templates/book_view_ubb.html
var bookViewUBBSource string
var bookViewUBBTemplate = template.Must(template.Must(template.ParseFS(files, "templates/layout.html")).New("book_view_ubb.html").Parse(bookViewUBBSource))

type BookViewUBBView struct {
	PageContext
	CustomLayout            *NativePageLayout
	Back, Home, Money, Page string
}

type BookViewUBBPageService interface {
	LoadBookViewUBBPage(context.Context, *http.Request) (BookViewUBBView, []string, int, error)
}

// The native writer builds only an ordinary editor return; it never copies
// the incoming URI, SID, CSRF token, form controls or post body into a link.
func BookViewUBBLinks(site, class, page string) (back, help, home string, err error) {
	if !bookViewAddNumber(site, false) || !bookViewAddNumber(class, false) || !bookViewAddNumber(page, false) {
		return "", "", "", errors.New("invalid UBB guide page identity")
	}
	q := url.Values{"siteid": {site}, "classid": {class}, "page": {page}}
	back = BookViewAddPath + "?" + q.Encode()
	q.Set("backurl", back)
	q.Set("action", "class")
	help = BookViewUBBPath + "?" + q.Encode()
	home = HomepagePath + "?" + url.Values{"siteid": {site}, "classid": {"0"}}.Encode()
	return back, help, home, nil
}

// Direct visits have no editor to return to; the original guide uses MyFile.
func BookViewUBBDirectLinks(site, class, page string) (back, home string, err error) {
	if !bookViewAddNumber(site, false) || !bookViewAddNumber(class, true) || !bookViewAddNumber(page, false) {
		return "", "", errors.New("invalid direct UBB guide page identity")
	}
	return MyFilePath + "?" + url.Values{"siteid": {site}}.Encode(),
		HomepagePath + "?" + url.Values{"siteid": {site}, "classid": {"0"}}.Encode(), nil
}

func renderBookViewUBB(w io.Writer, view BookViewUBBView) error {
	back, home, err := BookViewUBBDirectLinks(view.SiteID, view.ClassID, view.Page)
	if err == nil && back != view.Back {
		back, _, home, err = BookViewUBBLinks(view.SiteID, view.ClassID, view.Page)
	}
	if err != nil || back != view.Back || home != view.Home {
		return errors.New("UBB guide navigation differs from resolved page")
	}
	public, err := bookViewPublicContext(view.PageContext)
	if err != nil {
		return err
	}
	title := "UBB使用方法"
	if public.Lang != "0" && public.Lang != "1" {
		title = "bank list"
	}
	layout, err := newPageLayout(public, title)
	if err != nil {
		return err
	}
	data := struct {
		Layout                   pageLayout
		Title, Back, Home, Money string
		Custom                   bool
	}{layout, title, back, home, view.Money, view.CustomLayout != nil}
	return renderNativeLayout(w, bookViewUBBTemplate, "book_view_ubb.html", view.CustomLayout, nativeLayoutData{Layout: layout, Page: data})
}

func (f *BookViewAddFrontend) ubb(c *gin.Context) {
	view, cookies, status, err := f.service.(BookViewUBBPageService).LoadBookViewUBBPage(c.Request.Context(), c.Request)
	if err != nil {
		unavailable(c, err)
		return
	}
	if status == http.StatusForbidden || status == http.StatusBadRequest {
		respondNativePage(c, status, cookies, func(w io.Writer) error { _, err := io.WriteString(w, http.StatusText(status)); return err })
		return
	}
	if status != http.StatusOK {
		unavailable(c, errors.New("invalid UBB page result"))
		return
	}
	respondNativePage(c, status, cookies, func(w io.Writer) error { return renderBookViewUBB(w, view) })
}
