package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPAttachmentListPending = errors.New("original attachment GetListVo dependency is pending")

type WAPAttachmentEvent struct {
	Stage, Name, Number string
	Text, Builder       legacy.Text
	Completed           bool
	Model               *WAPAttachmentModel
	List                *WAPAttachmentList
}

type WAPAttachmentListSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPAttachmentEvent) error
	NewModel       func(*WAPAttachmentModel)
	GetEnumerator  func(*WAPCounterRows) (WAPAttachmentEnumerator, error)
}

const WAPAttachmentSelect = "select ID,siteid,userid,book_id,book_title,book_ext,book_size,book_type,book_file,book_content,book_click,platform,screen,serial,manual "

func wapAttachmentPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPAttachmentListPending, stage)
}

func WAPAttachmentGetListVo(where legacy.Text, p WAPAttachmentListSteps) (*WAPAttachmentList, error) {
	r := wapAttachmentMapper{options: WAPAttachmentDatasetOptions{Formatting: p.Formatting, ToString: p.ToString, Observe: p.Observe, NewModel: p.NewModel, GetEnumerator: p.GetEnumerator}}
	if err := r.op("builder-new", "", func(e *WAPAttachmentEvent) error { r.builder = legacy.Text{}; return nil }); err != nil {
		return nil, err
	}
	if err := r.newList(); err != nil {
		return nil, err
	}
	appendText := func(value legacy.Text) error {
		return r.op("append", "", func(e *WAPAttachmentEvent) error { e.Text = value; r.builder = append(r.builder, value...); return nil })
	}
	if err := appendText(legacy.TextFromString(WAPAttachmentSelect)); err != nil {
		return nil, err
	}
	if err := appendText(legacy.TextFromString(" FROM wap2_attachment ")); err != nil {
		return nil, err
	}
	if where == nil {
		return nil, legacy.ErrCLRNullString
	}
	if len(where.Trim()) != 0 {
		if err := appendText(concatWAPGateText(legacy.TextFromString(" where "), where)); err != nil {
			return nil, err
		}
	}
	if err := appendText(legacy.TextFromString(" order by id asc")); err != nil {
		return nil, err
	}
	var owner any
	if err := r.op("connection", "", func(e *WAPAttachmentEvent) (err error) {
		if p.Connection == nil {
			return wapAttachmentPending("saved DAL b")
		}
		owner, err = p.Connection()
		return err
	}); err != nil {
		return nil, err
	}
	var sql legacy.Text
	if err := r.op("builder-to-string", "", func(e *WAPAttachmentEvent) error { sql = append(legacy.Text{}, r.builder...); e.Text = sql; return nil }); err != nil {
		return nil, err
	}
	var dataset *WAPCounterDataset
	if err := r.op("query", "", func(e *WAPAttachmentEvent) (err error) {
		e.Text, e.Number = sql, "1"
		if p.ExecuteDataset == nil {
			return wapAttachmentPending("ExecuteDataset")
		}
		dataset, err = p.ExecuteDataset(owner, 1, sql)
		return err
	}); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}
