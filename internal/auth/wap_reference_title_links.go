package auth

import (
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

// This profile selects front-end BBS title links and the GetTitle2 random pool.
// Account pages, admin previews and other modules keep their original profiles.
func (p WAPRenderSteps) ForReferenceBBSTitles(rewrite func() (legacy.Text, error)) WAPRenderSteps {
	p = p.ForLayout()
	p.Title.ReferenceBBSLinks = rewrite
	p.Title.ReferenceBBSRandomPool = true
	p.Mid.CacheKeyPrefix = wapTitleLiteral("reference-bbs-layout:")
	return p
}

// WapTool.GetTitle2's common BBS branches (second package, lines 2742-2837).
// Keep SQL and the old row catch separate: this is not a GetTitle2 replacement.
func (r *wapTitleRun) renderReferenceBBSTitleRow(number int, cell func(string) legacy.Text) bool {
	if r.p.ReferenceBBSLinks == nil || !textEqual(r.module, "bbs") || textEqual(r.in.Ver, "0") {
		return false
	}
	mode := r.long(r.mode)
	if mode > 0 {
		switch r.mode.String() {
		case "1", "2", "3", "4":
		default:
			return false
		}
	}
	t := wapTitleLiteral
	appendText := func(values ...legacy.Text) { r.output = wapTitleJoin(append([]legacy.Text{r.output}, values...)...) }
	if mode > 0 {
		if number > 1 {
			appendText(t("<br/>"))
		}
	} else if number > 1 && (wapTitleInt32(r.size) > 5 || r.index(t(" |0|-2|-3|"), "|"+r.size.String()) > 0) {
		appendText(t("<br/>"))
	} else {
		appendText(t(" "))
	}
	value, err := r.p.ReferenceBBSLinks()
	if err != nil {
		panic(wapUBBFailure{fmt.Errorf("%w: reference BBS title rewrite: %w", ErrWAPTitlePending, err)})
	}
	rewrite := textEqual(value, "1")
	link := func() legacy.Text {
		if rewrite {
			return wapTitleJoin(t(`<a href="`), r.in.HTTPStart, r.module, t("-"), cell("id"), t(`.html">`))
		}
		return wapTitleJoin(t(`<a href="`), r.in.HTTPStart, r.module, t("/view.aspx?id="), cell("id"), t(`">`))
	}
	if mode > 0 {
		switch r.mode.String() {
		case "1":
			var column legacy.Text
			if rewrite {
				column = wapTitleJoin(t("\uff3b<a href=\""), r.in.HTTPStart, r.module, t("list-"), cell("book_classid"), t(`.html">`))
			} else {
				column = wapTitleJoin(t("\uff3b<a href=\""), r.in.HTTPStart, t("wapindex.aspx?siteid="), cell("userid"), t("&amp;classid="), cell("book_classid"), t(`">`))
			}
			appendText(column, cell("classname"), t("</a>\uff3d"), link(), r.image(cell("book_title")), t("</a>"))
		case "2":
			appendText(link(), r.image(cell("book_title")), t(` <span class="right">`), r.date(cell("book_date"), "{0:MM-dd}"), t("</span></a>"))
		case "3":
			appendText(t("\uff3b"), r.date(cell("book_date"), "{0:MM-dd}"), t("\uff3d"), link(), r.image(cell("book_title")), t("</a>"))
		case "4":
			appendText(t(strconv.Itoa(number)+"."), link(), r.image(cell("book_title")), t("</a>"))
		}
	} else if textEqual(r.size, "-1") || textEqual(r.size, "-2") {
		appendText(link(), t(`<img src="`), r.in.HTTPStart, r.module, t("/"), cell("book_img"), t(`" alt="`), cell("book_title"), t(`"/></a>`))
	} else {
		appendText(link(), r.image(cell("book_title")), t("</a>"))
	}
	return true
}
