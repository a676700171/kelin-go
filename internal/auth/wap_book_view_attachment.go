package auth

import (
	"strconv"

	"kelin-go/internal/legacy"
)

type WAPBookViewAttachmentSteps struct {
	Intrinsics       WAPBookViewChargeSteps
	Construct        func(legacy.Text) (any, error)
	GetList          func(any, legacy.Text) (*WAPAttachmentList, error)
	Lower            func(legacy.Text) (legacy.Text, error)
	AttachmentText   func(*WAPAttachmentModel, string) (legacy.Text, error)
	AttachmentNumber func(*WAPAttachmentModel, string) (int64, error)
	Continue         func(*WAPBookViewState, any, any) error
}

// This starts at the first attachment setting read. The caller already tested
// isdown. Continue must enter the original [go]/viewtype gate, not isdown again.
func LoadWAPBookViewAttachment(s *WAPBookViewState, user, ad any, p WAPBookViewAttachmentSteps) (err error) {
	defer func() {
		if caught := recover(); caught != nil {
			if f, ok := caught.(wapBookViewFailure); ok {
				err = f.err
			} else {
				panic(caught)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil || s.SIDReadState == nil {
		return legacy.ErrCLRNullString
	}
	r, t := &wapBookViewChargeRun{s: s, p: p.Intrinsics, user: user, ad: ad}, legacy.TextFromString
	debit, credit := r.part(r.class("smallimg"), 17), r.part(r.class("smallimg"), 18)
	if !r.numeric(debit) {
		debit = t("0")
	}
	if !r.numeric(credit) {
		credit = t("0")
	}
	label := t("")
	if r.parse(debit) > 0 {
		label = concatWAPGateText(t("\u6263"), debit, t("\u4e2a"), r.modelText("site", "sitemoneyname"))
	}
	if r.parse(credit) > 0 {
		if !textEqual(label, "") {
			label = concatWAPGateText(label, t("/"))
		}
		label = concatWAPGateText(label, t("\u9001"), credit, t("\u4e2a"), r.modelText("site", "sitemoneyname"))
	}
	if !textEqual(label, "") {
		label = concatWAPGateText(t("("), label, t(")"))
	}
	owner := wapBookViewChargeOp(p.Intrinsics, "attachment-constructor", "", []any{s.InstanceName}, func() (any, error) {
		if p.Construct == nil {
			return nil, wapBookViewPending("attachment constructor")
		}
		return p.Construct(s.InstanceName)
	})
	where := concatWAPGateText(t(" book_type='bbs' and book_id="), t(strconv.FormatInt(r.parse(s.ID), 10)))
	list := wapBookViewChargeOp(p.Intrinsics, "attachment-list", "", []any{owner, where}, func() (*WAPAttachmentList, error) {
		if p.GetList == nil {
			return nil, wapBookViewPending("attachment GetListVo")
		}
		if wapNullModelReference(owner) {
			return nil, legacy.ErrCLRNullString
		}
		return p.GetList(owner, where)
	})
	textAt := func(i int, name string) legacy.Text {
		row := list.Rows[i]
		if p.AttachmentText != nil {
			return wapBookViewMust(p.AttachmentText(row, name))
		}
		if row == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		switch name {
		case "book_title":
			return row.BookTitle
		case "book_ext":
			return row.BookExt
		case "book_size":
			return row.BookSize
		case "book_file":
			return row.BookFile
		case "book_content":
			return row.BookContent
		}
		panic(wapBookViewFailure{wapBookViewPending("attachment text " + name)})
	}
	numberAt := func(i int, name string) legacy.Text {
		row := list.Rows[i]
		if p.AttachmentNumber != nil {
			return t(strconv.FormatInt(wapBookViewMust(p.AttachmentNumber(row, name)), 10))
		}
		if row == nil {
			panic(wapBookViewFailure{legacy.ErrCLRNullString})
		}
		if name == "ID" {
			return t(strconv.FormatInt(row.ID, 10))
		}
		return t(strconv.FormatInt(row.BookClick, 10))
	}
	encode := func(value legacy.Text) legacy.Text {
		if p.Intrinsics.URLEncode != nil {
			return wapBookViewMust(p.Intrinsics.URLEncode(value))
		}
		if value == nil {
			return nil
		}
		return t(legacy.URLEncode(value))
	}
	savePath := func() legacy.Text {
		return wapBookViewChargeOp(p.Intrinsics, "getter", "SaveUpFilesPath", []any{s.Site, "site"}, func() (legacy.Text, error) {
			if p.Intrinsics.ModelText != nil {
				return p.Intrinsics.ModelText(s.Site, "SaveUpFilesPath")
			}
			if wapNullModelReference(s.Site) {
				return nil, legacy.ErrCLRNullString
			}
			model, ok := s.Site.(*WAPUserModel)
			if !ok {
				return nil, wapBookViewPending("attachment site model")
			}
			return model.SaveUpFilesPath, nil
		})
	}
	builder := t("")
	if list != nil {
		builder = concatWAPGateText(builder, t("<br/>\u5171\u6709"), t(strconv.Itoa(len(list.Rows))), t("\u4e2a\u9644\u4ef6"), label, t(":<br/>"))
		for i := 0; i < len(list.Rows) && i <= 2; i++ {
			builder = concatWAPGateText(builder, t(strconv.Itoa(i+1)), t("."), textAt(i, "book_title"))
			builder = concatWAPGateText(builder, t("."), textAt(i, "book_ext"), t("("), textAt(i, "book_size"), t(")<br/>"))
			ext := textAt(i, "book_ext")
			if ext == nil {
				return legacy.ErrCLRNullString
			}
			if p.Lower == nil {
				return wapBookViewPending("attachment String.ToLower")
			}
			lower := wapBookViewMust(p.Lower(ext))
			if p.Intrinsics.IndexOf == nil {
				return wapBookViewPending("attachment culture String.IndexOf")
			}
			image := wapBookViewMust(p.Intrinsics.IndexOf(t(".gif|.jpg|.jpeg|.png|.bmp|"), lower)) >= 0
			if image {
				prefix := concatWAPGateText(t("<a href=\""), s.HTTPStart, t("bbs/picDIY.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;path="))
				path := encode(concatWAPGateText(t("bbs\\"), textAt(i, "book_file")))
				builder = concatWAPGateText(builder, prefix, path, t("&amp;sid="), s.SID, t("\"><img src=\""), s.HTTPStart, t("bbs/"), textAt(i, "book_file"), t("\" alt=\""), textAt(i, "book_title"), t("\"/></a><br/>"))
			} else {
				prefix := concatWAPGateText(t("<a href=\""), s.HTTPStart, t("bbs/download.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;book_id="), s.ID, t("&amp;sid="), s.SID, t("&amp;id="), numberAt(i, "ID"), t("&amp;RndPath="), savePath(), t("&amp;n="))
				title := encode(textAt(i, "book_title"))
				builder = concatWAPGateText(builder, prefix, title, t("."), textAt(i, "book_ext"), t("\">\u70b9\u51fb\u4e0b\u8f7d</a>("), numberAt(i, "book_click"), t("\u6b21)<br/>"))
			}
			builder = concatWAPGateText(builder, textAt(i, "book_content"), t("<br/>"))
		}
		if len(list.Rows) > 2 {
			builder = concatWAPGateText(builder, t("{<a href=\""), s.HTTPStart, t("bbs/book_view_showfile.aspx?siteid="), s.SiteID, t("&amp;classid="), s.ClassID, t("&amp;id="), s.ID, t("&amp;lpage="), s.LPage, s.STypeLink, t("&amp;sid="), s.SID, t("\">\u67e5\u770b\u6240\u6709\u9644\u4ef6</a>}<br/>"))
		}
	}
	r.content(concatWAPGateText(s.Content, builder), 0x3ebc)
	if p.Continue == nil {
		return wapBookViewPending("attachment [go]/viewtype continuation")
	}
	return p.Continue(s, user, ad)
}
