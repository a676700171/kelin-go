package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSPreNextPending = errors.New("original GetPreNextTitle dependency is pending")

type WAPBBSPreNextEvent struct {
	Stage   string
	Text    legacy.Text
	Number  string
	Builder legacy.Text
}

type WAPBBSPreNextSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPCounterParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPBBSPreNextEvent) error
}

type wapBBSPreNextRun struct {
	p       WAPBBSPreNextSteps
	builder legacy.Text
	queries int
}

func (r *wapBBSPreNextRun) event(stage string, text legacy.Text, number string) error {
	if r.p.Observe == nil {
		return nil
	}
	var snapshot legacy.Text
	if r.builder != nil {
		snapshot = append(legacy.Text{}, r.builder...)
	}
	return r.p.Observe(&WAPBBSPreNextEvent{Stage: stage, Text: text, Number: number, Builder: snapshot})
}

func (r *wapBBSPreNextRun) parse(text legacy.Text) (int64, error) {
	if err := r.event("parse", text, ""); err != nil {
		return 0, err
	}
	value, err := legacy.ParseCLRInt64ZhCN(text)
	if err != nil {
		return 0, err
	}
	if err := r.event("parse-completed", nil, strconv.FormatInt(value, 10)); err != nil {
		return 0, err
	}
	return value, nil
}

func (r *wapBBSPreNextRun) append(text legacy.Text) error {
	if err := r.event("append", text, ""); err != nil {
		return err
	}
	r.builder = append(r.builder, text...)
	return r.event("append-completed", nil, "")
}

func (r *wapBBSPreNextRun) cell(dataset *WAPCounterDataset, name string) (legacy.Text, error) {
	steps := WAPCounterDatasetSteps(r.p.Formatting)
	if r.p.ToString != nil {
		steps.ToString = r.p.ToString
	}
	tables, err := steps.Tables(dataset)
	if err != nil {
		return nil, err
	}
	table, err := steps.Table(tables, 0)
	if err != nil {
		return nil, err
	}
	rows, err := steps.Rows(table)
	if err != nil {
		return nil, err
	}
	row, err := steps.Row(rows, 0)
	if err != nil {
		return nil, err
	}
	mapper := wapBBSListMapper{steps: steps, options: WAPBBSListDatasetOptions{
		Observe: func(e *WAPBBSListDatasetEvent) error {
			var text legacy.Text
			if e.Stage == "cell" {
				text = legacy.TextFromString(e.Name)
			}
			return r.event(e.Stage, text, "")
		},
	}}
	result, err := mapper.cell(row.(*WAPCounterRow), name)
	if err != nil {
		return nil, err
	}
	return result, r.event("to-string-completed", result, "")
}

func wapBBSPreNextRowCount(dataset *WAPCounterDataset, format WAPCounterFormatting) (int32, error) {
	steps := WAPCounterDatasetSteps(format)
	tables, err := steps.Tables(dataset)
	if err != nil {
		return 0, err
	}
	table, err := steps.Table(tables, 0)
	if err != nil {
		return 0, err
	}
	rows, err := steps.Rows(table)
	if err != nil {
		return 0, err
	}
	return steps.Count(rows)
}

// SQL order is fixed. myOrder controls only arrows, and classID is the
// original SQL fragment (including the caller's optional topic predicate).
// The saved DAL connection is read separately after each command is built.
func WAPBBSGetPreNextTitle(ver, lang, httpStart, siteID, classID, id, myOrder legacy.Text, p WAPBBSPreNextSteps) (legacy.Text, error) {
	r := wapBBSPreNextRun{p: p}
	if err := r.event("builder-new", nil, ""); err != nil {
		return nil, err
	}
	r.builder = legacy.Text{}
	if err := r.event("builder-new-completed", nil, ""); err != nil {
		return nil, err
	}
	parameters := []*WAPCounterParameter{}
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
		command, err := legacy.ConcatCLRVisitBoxesZhCN([]any{legacy.TextFromString(prefix), site, legacy.TextFromString(" and book_classid="), classID, legacy.TextFromString(suffix), book, legacy.TextFromString(order)})
		if err != nil {
			return nil, err
		}
		if err := r.event("connection", nil, ""); err != nil {
			return nil, err
		}
		if p.Connection == nil {
			return nil, fmt.Errorf("%w: saved DAL b", ErrWAPBBSPreNextPending)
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
			return nil, fmt.Errorf("%w: ExecuteDataset", ErrWAPBBSPreNextPending)
		}
		dataset, err := p.ExecuteDataset(owner, 1, command, parameters)
		if err != nil {
			return nil, err
		}
		if err := r.event("query-completed", nil, ""); err != nil {
			return nil, err
		}
		count, err := wapBBSPreNextRowCount(dataset, p.Formatting)
		if err != nil {
			return nil, err
		}
		if count == 0 {
			continue
		}
		rowID, err := r.cell(dataset, "id")
		if err != nil {
			return nil, err
		}
		if err := r.append(concatWAPGateText(legacy.TextFromString("<a href=\""), httpStart, legacy.TextFromString("&amp;id="), rowID, legacy.TextFromString("\">"))); err != nil {
			return nil, err
		}
		arrow := "&lt;&lt;"
		if textEqual(myOrder, "desc") != (direction == 1) {
			arrow = "&gt;&gt;"
		}
		if err := r.append(legacy.TextFromString(arrow)); err != nil {
			return nil, err
		}
		title, err := r.cell(dataset, "book_title")
		if err != nil {
			return nil, err
		}
		ending := "</a>"
		if direction == 0 {
			ending += "<br/>"
		}
		if err := r.append(concatWAPGateText(title, legacy.TextFromString(ending))); err != nil {
			return nil, err
		}
	}
	if err := r.event("builder-read", nil, ""); err != nil {
		return nil, err
	}
	if len(r.builder) != 0 {
		if textEqual(ver, "1") {
			if err := r.append(legacy.TextFromString("<br/>")); err != nil {
				return nil, err
			}
		} else {
			if err := r.append(legacy.TextFromString("</div>")); err != nil {
				return nil, err
			}
			start := legacy.TextFromString("<div class=\"nexttitle\">")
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
