package repository

import (
	"context"
	"database/sql"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
)

// A proof is prepared and checked on the SAME bound command lease. Failure
// after Exec is an unknown/partial prefix, never permission to replay a write.
type nativeReplyProof func(context.Context, *sql.Conn) (func(NativeForumReplyReceipt) error, error)

func nativeReplyInsertProof(table string, columns []string, args []any) nativeReplyProof {
	return func(ctx context.Context, conn *sql.Conn) (func(NativeForumReplyReceipt) error, error) {
		if len(columns) != len(args) || len(args) == 0 {
			return nil, auth.ErrNativeForumReply
		}
		return func(receipt NativeForumReplyReceipt) error {
			if receipt.Rows != 1 || receipt.Identity <= 0 {
				return auth.ErrNativeForumReply
			}
			parts := []string{"`id`=?"}
			values := []any{receipt.Identity}
			for i, name := range columns {
				if strings.ContainsAny(name, "`\x00") {
					return auth.ErrNativeForumReply
				}
				// Binary comparison retains original string equality even under a
				// case-insensitive database collation; SQL NULL remains distinct.
				if _, ok := args[i].(string); ok && !strings.EqualFold(name, "redate") {
					parts = append(parts, "BINARY `"+name+"` <=> BINARY ?")
				} else {
					parts = append(parts, "`"+name+"` <=> ?")
				}
				values = append(values, args[i])
			}
			var count int64
			if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM "+table+" WHERE "+strings.Join(parts, " AND "), values...).Scan(&count); err != nil {
				return err
			}
			if count != 1 {
				return auth.ErrNativeForumReply
			}
			return nil
		}, nil
	}
}

// The read projection includes stable row identity and all changed cells. It
// admits SQL NULL arithmetic, validates SQL BIGINT range, and checks every row.
func nativeReplyUpdateProof(query string, args []any, change func(*nativeCommonRow) error) nativeReplyProof {
	return func(ctx context.Context, conn *sql.Conn) (func(NativeForumReplyReceipt) error, error) {
		before, err := nativeCommonRead(ctx, conn, query, args...)
		if err != nil {
			return nil, err
		}
		expected := make([]nativeCommonRow, len(before))
		for i, row := range before {
			expected[i] = nativeCommonRow{columns: slices.Clone(row.columns), values: slices.Clone(row.values)}
			if err := change(&expected[i]); err != nil {
				return nil, err
			}
		}
		return func(receipt NativeForumReplyReceipt) error {
			if receipt.Rows != int64(len(before)) {
				return auth.ErrNativeForumReply
			}
			after, err := nativeCommonRead(ctx, conn, query, args...)
			if err != nil {
				return err
			}
			if len(after) != len(expected) {
				return auth.ErrNativeForumReply
			}
			for i := range after {
				if !nativeCommonSame(after[i], expected[i]) {
					return auth.ErrNativeForumReply
				}
			}
			return nil
		}, nil
	}
}

func nativeReplyAddCell(row *nativeCommonRow, name string, delta int64) error {
	i, err := nativeCommonColumn(*row, name)
	if err != nil {
		return err
	}
	cell := &row.values[i]
	if !cell.Valid {
		return nil
	}
	n, ok := new(big.Int).SetString(cell.String, 10)
	if !ok {
		return auth.ErrNativeForumReply
	}
	n.Add(n, big.NewInt(delta))
	if !n.IsInt64() {
		return auth.ErrNativeForumReply
	}
	cell.String = n.String()
	return nil
}

func nativeReplySetCell(row *nativeCommonRow, name, value string) error {
	i, err := nativeCommonColumn(*row, name)
	if err != nil {
		return err
	}
	row.values[i] = sql.NullString{String: value, Valid: true}
	return nil
}

func nativeReplyActionCell(row *nativeCommonRow) error {
	i, err := nativeCommonColumn(*row, "numFinish")
	if err != nil {
		return err
	}
	j, err := nativeCommonColumn(*row, "num")
	if err != nil {
		return err
	}
	state := "0"
	if row.values[i].Valid && row.values[j].Valid {
		count, ok := new(big.Int).SetString(row.values[i].String, 10)
		if !ok {
			return auth.ErrNativeForumReply
		}
		n, ok := new(big.Int).SetString(row.values[j].String, 10)
		if !ok {
			return auth.ErrNativeForumReply
		}
		count.Add(count, big.NewInt(1))
		if count.Cmp(n) >= 0 {
			state = "1"
		}
	}
	if err := nativeReplySetCell(row, "state", state); err != nil {
		return err
	}
	return nativeReplyAddCell(row, "numFinish", 1)
}

func nativeReplyMemberChange(money, expr int64, count *int64, action bool) func(*nativeCommonRow) error {
	return func(row *nativeCommonRow) error {
		if err := nativeReplyAddCell(row, "money", money); err != nil {
			return err
		}
		if err := nativeReplyAddCell(row, "expR", expr); err != nil {
			return err
		}
		if count != nil {
			if err := nativeReplySetCell(row, "bbsReCount", strconv.FormatInt(*count, 10)); err != nil {
				return err
			}
		}
		if action {
			return nativeReplySetCell(row, "actionstate", "1")
		}
		return nil
	}
}
