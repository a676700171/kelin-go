package auth

import (
	"context"
	"fmt"
	"math"
	"slices"

	"kelin-go/internal/legacy"
)

type WAPCardIDConnection interface {
	QueryCardIDNames(context.Context, int32, legacy.Text) (*WAPCardIDDataset, error)
}

type WAPCardIDDataset struct {
	Tables  *WAPCardIDTables
	invalid bool
}
type WAPCardIDTables struct{ Values []*WAPCardIDTable }
type WAPCardIDTable struct {
	Rows     *WAPCardIDRows
	Attached bool
}
type WAPCardIDRows struct {
	values  []*WAPCardIDRow
	version uint64
	invalid bool
}
type WAPCardIDRow struct {
	Cells    map[string]any
	detached bool
	owner    *WAPCardIDRows
}

func NewWAPCardIDDataset(rows []*WAPCardIDRow) *WAPCardIDDataset {
	collection := &WAPCardIDRows{values: slices.Clone(rows)}
	data := &WAPCardIDDataset{Tables: &WAPCardIDTables{Values: []*WAPCardIDTable{{Rows: collection, Attached: true}}}}
	seen := make(map[*WAPCardIDRow]bool, len(rows))
	for _, row := range rows {
		if row == nil || seen[row] || row.owner != nil || row.detached {
			data.invalid, collection.invalid = true, true
			return data
		}
		seen[row] = true
	}
	// Validate the entire input before attaching any row; a rejected constructor
	// must not modify rows owned by an earlier valid DataSet.
	for _, row := range rows {
		row.owner = collection
	}
	return data
}

// Removing a table from its DataSet does not clear or detach its DataRows.
func (t *WAPCardIDTables) Clear() {
	for _, table := range t.Values {
		if table != nil {
			table.Attached = false
		}
	}
	t.Values = nil
}

func (r *WAPCardIDRows) Add(row *WAPCardIDRow) error {
	if r == nil || row == nil {
		return legacy.ErrCLRNullString
	}
	if r.invalid || row.owner != nil || row.detached || len(r.values) >= math.MaxInt32 || slices.Contains(r.values, row) {
		return wapCardIDNamesPending("unsupported DataRowCollection.Add state")
	}
	row.owner = r
	r.values = append(r.values, row)
	r.version++
	return nil
}

func (r *WAPCardIDRows) Remove(row *WAPCardIDRow) error {
	if r == nil {
		return legacy.ErrCLRNullString
	}
	if r.invalid {
		return wapCardIDNamesPending("unsupported card row collection input")
	}
	index := slices.Index(r.values, row)
	if row == nil || index < 0 || row.owner != r {
		return wapCardIDNamesPending("unsupported DataRowCollection.Remove state")
	}
	row.detached = true
	row.owner = nil
	r.values = slices.Delete(r.values, index, index+1)
	r.version++
	return nil
}

func (r *WAPCardIDRows) Clear() {
	if r == nil || r.invalid {
		return
	}
	for _, row := range r.values {
		if row != nil {
			row.detached = true
			row.owner = nil
		}
	}
	r.values = nil
	r.version++ // The original Clear invalidates even an empty enumerator.
}

type WAPCardIDEnumeratorError struct{}

func (*WAPCardIDEnumeratorError) Error() string {
	return "original DataRowCollection was modified during enumeration"
}
func (*WAPCardIDEnumeratorError) CLRType() string { return "System.InvalidOperationException" }

type WAPCardIDDetachedRowError struct{}

func (*WAPCardIDDetachedRowError) Error() string {
	return "original removed DataRow has no accessible record"
}
func (*WAPCardIDDetachedRowError) CLRType() string { return "System.Data.RowNotInTableException" }

type WAPCardIDIndexError struct{ Index int32 }

func (e *WAPCardIDIndexError) Error() string {
	return fmt.Sprintf("original card table index %d is out of range", e.Index)
}
func (*WAPCardIDIndexError) CLRType() string { return "System.IndexOutOfRangeException" }

type WAPCardIDColumnError struct{ Name legacy.Text }

func (e *WAPCardIDColumnError) Error() string {
	return "original card column was not found: " + e.Name.String()
}
func (*WAPCardIDColumnError) CLRType() string { return "System.ArgumentException" }

type wapCardIDEnumerator struct {
	owner   *WAPCardIDRows
	version uint64
	next    int
	current *WAPCardIDRow
}

func (e *wapCardIDEnumerator) moveNext() (bool, error) {
	if e.version != e.owner.version {
		return false, &WAPCardIDEnumeratorError{}
	}
	if e.next >= len(e.owner.values) {
		e.current = nil
		return false, nil
	}
	e.current = e.owner.values[e.next]
	e.next++
	return true, nil
}

func WAPCardIDDatasetSteps() WAPCardIDNamesSteps {
	return WAPCardIDNamesSteps{
		Tables: func(v any) (any, error) {
			d, ok := v.(*WAPCardIDDataset)
			if !ok {
				return nil, wapCardIDNamesPending("typed card DataSet")
			}
			if d == nil {
				return nil, legacy.ErrCLRNullString
			}
			if d.invalid {
				return nil, wapCardIDNamesPending("card constructor requires fresh unique rows")
			}
			return d.Tables, nil
		},
		TableCount: func(v any) (int32, error) {
			t, ok := v.(*WAPCardIDTables)
			if !ok {
				return 0, wapCardIDNamesPending("typed card table collection")
			}
			if t == nil {
				return 0, legacy.ErrCLRNullString
			}
			if len(t.Values) > math.MaxInt32 {
				return 0, wapCardIDNamesPending("CLR table capacity")
			}
			return int32(len(t.Values)), nil
		},
		Table: func(v any, index int32) (any, error) {
			t, ok := v.(*WAPCardIDTables)
			if !ok {
				return nil, wapCardIDNamesPending("typed card table collection")
			}
			if t == nil {
				return nil, legacy.ErrCLRNullString
			}
			if index < 0 || int64(index) >= int64(len(t.Values)) {
				return nil, &WAPCardIDIndexError{index}
			}
			return t.Values[index], nil
		},
		Rows: func(v any) (any, error) {
			t, ok := v.(*WAPCardIDTable)
			if !ok {
				return nil, wapCardIDNamesPending("typed card table")
			}
			if t == nil {
				return nil, legacy.ErrCLRNullString
			}
			return t.Rows, nil
		},
		RowCount: func(v any) (int32, error) {
			r, ok := v.(*WAPCardIDRows)
			if !ok {
				return 0, wapCardIDNamesPending("typed card row collection")
			}
			if r == nil {
				return 0, legacy.ErrCLRNullString
			}
			if r.invalid {
				return 0, wapCardIDNamesPending("unsupported card row collection input")
			}
			if len(r.values) > math.MaxInt32 {
				return 0, wapCardIDNamesPending("CLR row capacity")
			}
			return int32(len(r.values)), nil
		},
		GetEnumerator: func(v any) (any, error) {
			r, ok := v.(*WAPCardIDRows)
			if !ok {
				return nil, wapCardIDNamesPending("typed card row collection")
			}
			if r == nil {
				return nil, legacy.ErrCLRNullString
			}
			if r.invalid {
				return nil, wapCardIDNamesPending("unsupported card row collection input")
			}
			return &wapCardIDEnumerator{owner: r, version: r.version}, nil
		},
		MoveNext: func(v any) (bool, error) {
			e, ok := v.(*wapCardIDEnumerator)
			if !ok {
				return false, wapCardIDNamesPending("typed card enumerator")
			}
			if e == nil {
				return false, legacy.ErrCLRNullString
			}
			return e.moveNext()
		},
		Current: func(v any) (any, error) {
			e, ok := v.(*wapCardIDEnumerator)
			if !ok {
				return nil, wapCardIDNamesPending("typed card enumerator")
			}
			if e == nil {
				return nil, legacy.ErrCLRNullString
			}
			// Framework Current keeps its cached row through version errors.
			if e.current == nil {
				return nil, nil
			}
			return e.current, nil
		},
		CastRow: func(v any) (any, error) {
			if wapNullModelReference(v) {
				return nil, nil
			}
			if _, ok := v.(*WAPCardIDRow); !ok {
				return nil, wapCardIDNamesPending("typed card DataRow cast")
			}
			return v, nil
		},
		Cell: func(v any, name legacy.Text) (any, error) {
			r, ok := v.(*WAPCardIDRow)
			if !ok {
				return nil, wapCardIDNamesPending("typed card DataRow")
			}
			if r == nil {
				return nil, legacy.ErrCLRNullString
			}
			if !slices.Equal(name, legacy.TextFromString("subclassname")) {
				return nil, wapCardIDNamesPending("non-card column lookup")
			}
			// Only the captured production schema mapping is represented. Extra
			// names could introduce culture-sensitive ambiguity, not a fallback.
			for column := range r.Cells {
				if column != "subclassName" {
					return nil, wapCardIDNamesPending("non-schema card column collection")
				}
			}
			cell, found := r.Cells["subclassName"]
			if !found {
				return nil, &WAPCardIDColumnError{Name: name}
			}
			if r.detached {
				return nil, &WAPCardIDDetachedRowError{}
			}
			return cell, nil
		},
		ToString: func(v any) (legacy.Text, error) {
			switch cell := v.(type) {
			case *WAPCountString:
				if cell == nil || cell.Value == nil {
					return nil, legacy.ErrCLRNullString
				}
				return cell.Value, nil
			case *WAPCountDBNull:
				if cell == nil {
					return nil, legacy.ErrCLRNullString
				}
				return legacy.Text{}, nil
			case nil:
				return nil, legacy.ErrCLRNullString
			default:
				return nil, wapCardIDNamesPending("unsupported card boxed ToString")
			}
		},
		Disposable: func(v any) (any, error) {
			if wapNullModelReference(v) {
				return nil, nil
			}
			if _, ok := v.(*wapCardIDEnumerator); !ok {
				return nil, wapCardIDNamesPending("typed card IDisposable cast")
			}
			return v, nil
		},
		Dispose: func(v any) error {
			e, ok := v.(*wapCardIDEnumerator)
			if !ok {
				return wapCardIDNamesPending("typed card IDisposable")
			}
			if e == nil {
				return legacy.ErrCLRNullString
			}
			return nil // Actual Framework RBTreeEnumerator.Dispose has no effect.
		},
	}
}

func (r *WAPCacheRuntime) GetCardIDNames(ctx context.Context, site, ids, lang legacy.Text, myIDSteps WAPMyIDSteps) (legacy.Text, error) {
	p := WAPCardIDDatasetSteps()
	p.Trim, p.Numeric = TrimWAPVersionAuto, WAPRequestNumeric
	p.Connection = func() (any, error) { return r.ConnectionHandle() }
	p.ExecuteDataset = func(owner any, command int32, source legacy.Text) (any, error) {
		connection, ok := owner.(WAPCardIDConnection)
		if !ok {
			return nil, wapCardIDNamesPending("card resolved _ConnStr")
		}
		data, err := connection.QueryCardIDNames(ctx, command, source)
		if data == nil {
			return nil, err
		}
		return data, err
	}
	p.MyID = func(name, lang legacy.Text) (legacy.Text, error) { return GetWAPMyID(name, lang, myIDSteps) }
	return GetWAPCardIDNames(site, ids, lang, p)
}
