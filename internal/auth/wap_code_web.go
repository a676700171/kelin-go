package auth

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

// A resolved _ConnStr owner is independent of the mutable _InstanceName.
// Queries open their own database scope; the handle is not a live SQL session.
type WAPToolConnection interface {
	QueryCodeWEB(context.Context, legacy.Text) (*WAPTitleDataset, error)
}

type wapToolConnectionSlot struct{ value WAPToolConnection }

var (
	ErrWAPCodeIndex  = errors.New("original GetCode_WEB DataTable index out of range")
	ErrWAPCodeColumn = errors.New("original GetCode_WEB htmlcontent column was not found")
)

func (r *WAPCacheRuntime) ConnectionHandle() (WAPToolConnection, error) {
	if err := r.Ensure(); err != nil {
		return nil, err
	}
	if p := r.connection.Load(); p != nil {
		return p.value, nil
	}
	return nil, nil
}

// Models replacement of the original public _ConnStr by another resolved
// provider result. Arbitrary connection-string parsing is not a fallback.
func (r *WAPCacheRuntime) SetConnectionHandle(value WAPToolConnection) error {
	if err := r.Ensure(); err != nil {
		return err
	}
	r.connection.Store(&wapToolConnectionSlot{value})
	return nil
}

func (r *WAPCacheRuntime) GetCodeWEB(ctx context.Context, id legacy.Text, w *WAPWMLContext) (legacy.Text, error) {
	connection, err := r.ConnectionHandle()
	if err != nil {
		return nil, err
	}
	return GetWAPCodeWEB(id, w, func(sql legacy.Text) (*WAPTitleDataset, error) {
		if connection == nil {
			return nil, fmt.Errorf("%w: GetCode_WEB resolved _ConnStr", ErrWAPToWMLPending)
		}
		return connection.QueryCodeWEB(ctx, sql)
	})
}

// There is no local catch or numeric conversion in the original method.
// The surrounding ToWML owns IsNumeric, Regex replacement and its catch.
func GetWAPCodeWEB(id legacy.Text, w *WAPWMLContext, query func(legacy.Text) (*WAPTitleDataset, error)) (legacy.Text, error) {
	if w == nil {
		return nil, legacy.ErrCLRNullString
	}
	sql := concatWAPGateText(legacy.TextFromString("select htmlcontent from [wap3_ModelFunc] where id ="), id,
		legacy.TextFromString(" and siteid="), w.SiteID)
	if query == nil {
		return nil, fmt.Errorf("%w: GetCode_WEB ExecuteDataset", ErrWAPToWMLPending)
	}
	data, err := query(sql)
	if err != nil {
		return nil, err
	}
	if data == nil {
		// The original takes the empty branch, then dereferences data.Clear().
		return nil, legacy.ErrCLRNullString
	}
	if len(data.Tables) == 0 {
		return nil, ErrWAPCodeIndex
	}
	if len(data.Tables[0]) == 0 {
		for i := range data.Tables {
			data.Tables[i] = nil
		}
		return legacy.Text{}, nil
	}
	value, found := data.Tables[0][0]["htmlcontent"]
	if !found {
		return nil, ErrWAPCodeColumn
	}
	return value, nil
}
