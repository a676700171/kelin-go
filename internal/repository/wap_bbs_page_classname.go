package repository

import (
	"database/sql"
	"slices"
	"strconv"
)

type bbsListClassnamePage struct {
	first, last int32
}

func bbsListClassnameCast16(id sql.NullString) error {
	if !id.Valid {
		return nil
	}
	n, err := strconv.ParseInt(id.String, 10, 64)
	if err != nil || strconv.FormatInt(n, 10) != id.String {
		return bbsListPending("classname source BIGINT mapping")
	}
	if n < -999999999999999 || n > 9999999999999999 {
		return &WAPBBSListSQLError{Number: 8115}
	}
	return nil
}

// SQL orders and filters the inner TOP. Check its entire CAST domain, but
// retain only the final TOP rows; discarded rows never reach the CLR mapper.
type bbsListClassnameWindow[T any] struct {
	first, last int32
	read        int32
	next        int
	selected    []T
}

func (w *bbsListClassnameWindow[T]) add(row T, classID func(T) sql.NullString) error {
	if w.first < 0 || w.last < 0 {
		return bbsListPending("unchecked classname page window")
	}
	if w.first == 0 || w.last == 0 || w.read >= w.first {
		return nil
	}
	w.read++
	if classID != nil {
		if err := bbsListClassnameCast16(classID(row)); err != nil {
			return err
		}
	}
	if len(w.selected) < int(w.last) {
		w.selected = append(w.selected, row)
	} else {
		w.selected[w.next] = row
		w.next = (w.next + 1) % len(w.selected)
	}
	return nil
}

func (w *bbsListClassnameWindow[T]) rows() []T {
	if w.next == 0 {
		return w.selected
	}
	return slices.Concat(w.selected[w.next:], w.selected[:w.next])
}

func bbsListClassnamePageRows[T any](ordered []T, first, last int32, classID func(T) sql.NullString) ([]T, error) {
	if first < 0 || last < 0 {
		return nil, bbsListPending("unchecked classname page window")
	}
	window := bbsListClassnameWindow[T]{first: first, last: last}
	if first != 0 && last != 0 {
		for _, row := range ordered[:min(len(ordered), int(first))] {
			if err := window.add(row, classID); err != nil {
				return nil, err
			}
		}
	}
	return window.rows(), nil
}
