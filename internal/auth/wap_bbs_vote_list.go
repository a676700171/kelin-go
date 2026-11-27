package auth

import (
	"errors"
	"fmt"
	"strconv"

	"kelin-go/internal/legacy"
)

var ErrWAPBBSVoteListPending = errors.New("original vote GetListVo dependency is pending")

type WAPBBSVoteParameter struct {
	Name  legacy.Text
	Type  int32
	Value any
}

type WAPBBSVoteEvent struct {
	Stage, Name, Number string
	Text, Builder       legacy.Text
	Completed           bool
	Parameter           *WAPBBSVoteParameter
	Model               *WAPBBSVoteModel
	List                *WAPBBSVoteList
}

type WAPBBSVoteListSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text, []*WAPBBSVoteParameter) (*WAPCounterDataset, error)
	Formatting     WAPCounterFormatting
	ToString       func(any) (legacy.Text, error)
	Observe        func(*WAPBBSVoteEvent) error
	NewModel       func(*WAPBBSVoteModel)
	GetEnumerator  func(*WAPCounterRows) (WAPBBSVoteEnumerator, error)
}

const WAPBBSVoteListCommand = "exec UP_GetRecordByPageOrder @tblName,@fldName,@OrderfldName,@StatfldName,@TotalCount,@PageSize,@PageIndex,@IsReCount,@OrderType,@strWhere"

func wapBBSVotePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBBSVoteListPending, stage)
}

// This is the original BLL/DAL list call with saved connection and dataset I/O
// supplied by the caller. Configuration constructors are a separate boundary.
func WAPBBSVoteGetListVo(size, index int32, where, fields, order legacy.Text, total int64, typ int32, p WAPBBSVoteListSteps) (*WAPBBSVoteList, error) {
	r := wapBBSVoteMapper{options: WAPBBSVoteDatasetOptions{
		Formatting: p.Formatting, ToString: p.ToString, Observe: p.Observe,
		NewModel: p.NewModel, GetEnumerator: p.GetEnumerator,
	}}
	if err := r.op("builder-new", "", func(e *WAPBBSVoteEvent) error { r.builder = legacy.Text{}; return nil }); err != nil {
		return nil, err
	}
	if err := r.newList(); err != nil {
		return nil, err
	}
	if err := r.op("append", "", func(e *WAPBBSVoteEvent) error {
		e.Text = legacy.TextFromString(WAPBBSVoteListCommand)
		r.builder = append(r.builder, e.Text...)
		return nil
	}); err != nil {
		return nil, err
	}
	var parameters []*WAPBBSVoteParameter
	if err := r.op("parameter-array-new", "", func(e *WAPBBSVoteEvent) error {
		parameters = make([]*WAPBBSVoteParameter, 10)
		e.Number = "10"
		return nil
	}); err != nil {
		return nil, err
	}
	names := []string{"@tblName", "@fldName", "@OrderfldName", "@StatfldName", "@TotalCount", "@PageSize", "@PageIndex", "@IsReCount", "@OrderType", "@strWhere"}
	types := []int32{22, 22, 22, 22, 8, 8, 8, 8, 2, 22}
	for i, name := range names {
		if err := r.op("parameter-new", name, func(e *WAPBBSVoteEvent) error {
			parameters[i] = &WAPBBSVoteParameter{Name: legacy.TextFromString(name), Type: types[i]}
			e.Parameter = parameters[i]
			e.Number = strconv.FormatInt(int64(types[i]), 10)
			return nil
		}); err != nil {
			return nil, err
		}
	}
	values := []any{legacy.TextFromString("wap_bbs_vote"), fields, order, legacy.Text{}, total, size, index, int32(0), typ, where}
	for i, name := range names {
		if err := r.op("parameter-value", name, func(e *WAPBBSVoteEvent) error {
			parameters[i].Value = values[i]
			e.Parameter = parameters[i]
			return nil
		}); err != nil {
			return nil, err
		}
	}
	var owner any
	if err := r.op("connection", "", func(e *WAPBBSVoteEvent) (err error) {
		if p.Connection == nil {
			return wapBBSVotePending("saved DAL b")
		}
		owner, err = p.Connection()
		return err
	}); err != nil {
		return nil, err
	}
	var sql legacy.Text
	if err := r.op("builder-to-string", "", func(e *WAPBBSVoteEvent) error {
		sql = append(legacy.Text{}, r.builder...)
		e.Text = sql
		return nil
	}); err != nil {
		return nil, err
	}
	var dataset *WAPCounterDataset
	if err := r.op("query", "", func(e *WAPBBSVoteEvent) (err error) {
		e.Text, e.Number = sql, "1"
		if p.ExecuteDataset == nil {
			return wapBBSVotePending("ExecuteDataset")
		}
		dataset, err = p.ExecuteDataset(owner, 1, sql, parameters)
		return err
	}); err != nil {
		return nil, err
	}
	return r.mapDataset(dataset)
}
