package auth

import (
	"fmt"

	"kelin-go/internal/legacy"
)

type WAPReferenceBBSPreNextSteps struct {
	WAPBBSPreNextSteps
	Rewrite func() (legacy.Text, error)
}

// The reference DAL keeps both original SQL commands and their order. Only its
// URL/label/title rendering differs; old GetPreNextTitle stays independent.
func WAPReferenceBBSGetPreNextTitle(ver, lang, httpStart, siteID, classID, id, myOrder legacy.Text, p WAPReferenceBBSPreNextSteps) (legacy.Text, error) {
	r := wapBBSPreNextRun{p: p.WAPBBSPreNextSteps}
	if err := r.event("builder-new", nil, ""); err != nil {
		return nil, err
	}
	r.builder = legacy.Text{}
	if err := r.event("builder-new-completed", nil, ""); err != nil {
		return nil, err
	}
	parameters := []*WAPCounterParameter{}
	t := legacy.TextFromString
	for direction := 0; direction < 2; direction++ {
		site, err := r.parse(siteID)
		if err != nil {
			return nil, err
		}
		book, err := r.parse(id)
		if err != nil {
			return nil, err
		}
		prefix, suffix := "select  top 1 id,userid,book_classid,book_title from wap_bbs where ischeck=0 and  userid=", " and id<"
		order := " order by book_top,redate desc"
		if direction == 1 {
			prefix, suffix = "select  top 1 id,userid,book_classid,book_title from wap_bbs where ischeck=0 and userid=", " and id>"
			order = " order by book_top,redate asc"
		}
		command, err := legacy.ConcatCLRVisitBoxesZhCN([]any{t(prefix), site, t(" and book_classid="), classID, t(suffix), book, t(order)})
		if err != nil {
			return nil, err
		}
		if err := r.event("connection", nil, ""); err != nil {
			return nil, err
		}
		if p.Connection == nil {
			return nil, fmt.Errorf("%w: reference saved DAL", ErrWAPBBSPreNextPending)
		}
		owner, err := p.Connection()
		if err != nil {
			return nil, err
		}
		r.queries++
		if err := r.event("query", command, fmt.Sprint(r.queries)); err != nil {
			return nil, err
		}
		if p.ExecuteDataset == nil {
			return nil, fmt.Errorf("%w: reference ExecuteDataset", ErrWAPBBSPreNextPending)
		}
		data, err := p.ExecuteDataset(owner, 1, command, parameters)
		if err != nil {
			return nil, err
		}
		if err := r.event("query-completed", nil, ""); err != nil {
			return nil, err
		}
		count, err := wapBBSPreNextRowCount(data, p.Formatting)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			continue
		}
		if p.Rewrite == nil {
			return nil, fmt.Errorf("%w: reference ISAPI_Rewrite3_Open", ErrWAPBBSPreNextPending)
		}
		rewrite, err := p.Rewrite()
		if err != nil {
			return nil, err
		}
		rowID, err := r.cell(data, "id")
		if err != nil {
			return nil, err
		}
		var url legacy.Text
		if textEqual(rewrite, "1") {
			// The id argument is evaluated before a null Replace receiver fails.
			if httpStart == nil {
				return nil, legacy.ErrCLRNullString
			}
			url = replaceWAPMessageText(httpStart, "[id]", rowID)
		} else {
			url = concatWAPGateText(httpStart, t("&amp;id="), rowID)
		}
		if err := r.append(concatWAPGateText(t("<a href=\""), url, t("\">"))); err != nil {
			return nil, err
		}
		marker := "nextpre"
		if textEqual(myOrder, "desc") != (direction == 1) {
			marker = "nextgo"
		}
		if err := r.append(t("<span id=\"" + marker + "\">&nbsp;</span> ")); err != nil {
			return nil, err
		}
		title, err := r.cell(data, "book_title")
		if err != nil {
			return nil, err
		}
		if title == nil {
			return nil, legacy.ErrCLRNullString
		}
		ending := "</a>"
		if direction == 0 {
			ending += "<br/>"
		}
		if err := r.append(concatWAPGateText(title.Replace("[img]face/", "[img]/bbs/face/"), t(ending))); err != nil {
			return nil, err
		}
	}
	if err := r.event("builder-read", nil, ""); err != nil {
		return nil, err
	}
	if len(r.builder) != 0 {
		if textEqual(ver, "1") {
			if err := r.append(t("<br/>")); err != nil {
				return nil, err
			}
		} else {
			if err := r.append(t("</div>")); err != nil {
				return nil, err
			}
			start := t("<div class=\"nexttitle\">")
			if err := r.event("insert", start, "0"); err != nil {
				return nil, err
			}
			r.builder = concatWAPGateText(start, r.builder)
			if err := r.event("insert-completed", nil, ""); err != nil {
				return nil, err
			}
		}
	}
	if err := r.event("native-return", r.builder, ""); err != nil {
		return nil, err
	}
	return r.builder, nil
}
