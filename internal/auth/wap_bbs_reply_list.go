package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSReplyListPending = errors.New("original reply GetListVo dependency is pending")

type WAPBBSReplyParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPBBSReplyEvent struct {
	Stage, Name, Number string
	Text, Builder       legacy.Text
	Completed           bool
	Parameter           *WAPBBSReplyParameter
	Model               *WAPBBSReplyModel
	List                *WAPBBSReplyList
}

type WAPBBSReplyListSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPBBSReplyParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPBBSReplyEvent) error
	NewModel       func(*WAPBBSReplyModel)
	GetEnumerator  func(*WAPCounterRows) (WAPBBSReplyEnumerator, error)
}

const WAPBBSReplyListCommand = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

func wapBBSReplyPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSReplyListPending, stage)
}

// This is the original BLL/DAL list call with saved connection and dataset I/O
// supplied by the caller. Configuration constructors are a separate boundary.
func WAPBBSReplyGetListVo(size, index int64, where, fields, order legacy.Text, total int64, typ int32, p WAPBBSReplyListSteps) (*WAPBBSReplyList, error) {
	return wapBBSReplyGetListVo(size, index, where, fields, order, total, typ, p, false)
}

func wapBBSReplyGetListVo(size, index int64, where, fields, order legacy.Text, total int64, typ int32, p WAPBBSReplyListSteps, reference bool) (*WAPBBSReplyList, error) {
	r := wapBBSReplyMapper{reference: reference, options: WAPBBSReplyDatasetOptions{
		Formatting: p.Formatting, ToString: p.ToString, Observe: p.Observe,
		NewModel: p.NewModel, GetEnumerator: p.GetEnumerator,
	}}
	if err := r.op("builder-new", "", func(e *WAPBBSReplyEvent) error { r.builder = legacy.Text{}; return nil }); err != nil {
		return nil, err
	}
	if err := r.newList(); err != nil {
		return nil, err
	}
	if err := r.op("append", "", func(e *WAPBBSReplyEvent) error {
		e.Text = legacy.TextFromString(WAPBBSReplyListCommand)
		r.builder = append(r.builder, e.Text...)
		return nil
	}); err != nil {
		return nil, err
	}
	var parameters []*WAPBBSReplyParameter
	if err := r.op("parameter-array-new", "", func(e *WAPBBSReplyEvent) error {
		parameters = make([]*WAPBBSReplyParameter, 10)
		e.Number = "10"
		return nil
	}); err != nil {
		return nil, err
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, name := range names {
		if err := r.op("parameter-new", name, func(e *WAPBBSReplyEvent) error {
			parameters[i] = &WAPBBSReplyParameter{Name: legacy.TextFromString(name), Type: types[i]}
			e.Parameter = parameters[i]
			e.Number = strconv.FormatInt(int64(types[i]), 10)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	table := "wap_bbsre"
	if reference {
		table = "wap_bbsre_VIEW"
	}
	values := []any{legacy.TextFromString(table), fields, order, legacy.Text{}, total, size, index, int32(0), typ, where}
	for i, name := range names {
		if err := r.op("parameter-value", name, func(e *WAPBBSReplyEvent) error {
			parameters[i].Value = values[i]
			e.Parameter = parameters[i]
			return nil
		}); err != nil {
			return nil, err
		}
	}
	var owner any
	if err := r.op("connection", "", func(e *WAPBBSReplyEvent) (err error) {
		if p.Connection == nil {
			return wapBBSReplyPending("saved DAL b")
		}
		owner, err = p.Connection()
		return err
	}); err != nil {
		return nil, err
	}
	var sql legacy.Text
	if err := r.op("builder-to-string", "", func(e *WAPBBSReplyEvent) error {
		sql = append(legacy.Text{}, r.builder...)
		e.Text = sql
		return nil
	}); err != nil {
		return nil, err
	}
	var dataset *WAPCounterDataset
	if err := r.op("query", "", func(e *WAPBBSReplyEvent) (err error) {
		e.Text, e.Number = sql, "1"
		if p.ExecuteDataset == nil {
			return wapBBSReplyPending("ExecuteDataset")
		}
		dataset, err = p.ExecuteDataset(owner, 1, sql, parameters)
		return err
	}); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}
