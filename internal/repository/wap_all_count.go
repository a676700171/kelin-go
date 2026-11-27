package repository

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"math/big"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// One statement supplies both the result and an order-independent safety
// witness. Separate queries could observe different concurrent vcount states.
const wapAllCountAggregateSQL = "SELECT SUM(`vtotal`) AS `mm`, SUM(CASE WHEN `vtotal` > 0 THEN `vtotal` ELSE 0 END) AS `__all_count_positive`, SUM(CASE WHEN `vtotal` < 0 THEN `vtotal` ELSE 0 END) AS `__all_count_negative` FROM `vcount`"

type WAPAllCountSQLError struct {
	Number   int
	State    byte
	Severity byte
}

func (e *WAPAllCountSQLError) Error() string {
	return "original SUM(bigint) arithmetic overflow (SQL Server 8115)"
}
func (e *WAPAllCountSQLError) CLRType() string { return "System.Data.SqlClient.SqlException" }

func allCountStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPAllCountPending, stage)
}

func (c *WAPBLLConnection) QueryAllCount(ctx context.Context, command int32, source legacy.Text) (*auth.WAPAllCountDataset, error) {
	if c == nil || c.Users.DB == nil {
		return nil, allCountStoragePending("GetAllCount saved connection database mapping")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Users.Timeout)
	defer cancel()
	conn, err := c.Users.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 || !slices.Equal(source, legacy.TextFromString("select  sum(vtotal) as mm  from vcount")) {
		return nil, allCountStoragePending("non-GetAllCount SQL/command shape")
	}
	rows, err := conn.QueryContext(ctx, wapAllCountAggregateSQL)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"mm", "__all_count_positive", "__all_count_negative"}) {
		return nil, allCountStoragePending("MySQL SUM projection")
	}
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	for _, typ := range types {
		if typ.DatabaseTypeName() != "DECIMAL" {
			return nil, allCountStoragePending("MySQL BIGINT SUM DECIMAL mapping")
		}
	}
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, allCountStoragePending("SUM without GROUP BY returned no row")
	}
	var total, positive, negative sql.NullString
	if err := rows.Scan(&total, &positive, &negative); err != nil {
		return nil, err
	}
	if rows.Next() {
		return nil, allCountStoragePending("SUM without GROUP BY returned multiple rows")
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return TranslateWAPAllCountAggregate(total, positive, negative)
}

// TranslateWAPAllCountAggregate adapts the actual DECIMAL widening, not a
// preformatted DataRow. Its inputs must come from the same aggregate statement.
// Positive/negative bounds are sufficient to exclude overflow in every order.
// Outside those bounds, mixed-sign SQL Server execution remains unresolved.
func TranslateWAPAllCountAggregate(total, positive, negative sql.NullString) (*auth.WAPAllCountDataset, error) {
	t, err := allCountInteger(total)
	if err != nil {
		return nil, err
	}
	p, err := allCountInteger(positive)
	if err != nil {
		return nil, err
	}
	n, err := allCountInteger(negative)
	if err != nil {
		return nil, err
	}
	if t == nil {
		if (p == nil && n == nil) || (p != nil && n != nil && p.Sign() == 0 && n.Sign() == 0) {
			return auth.NewWAPAllCountDataset(nil), nil
		}
		return nil, allCountStoragePending("inconsistent nullable SUM witnesses")
	}
	if p == nil || n == nil || p.Sign() < 0 || n.Sign() > 0 || new(big.Int).Add(p, n).Cmp(t) != 0 {
		return nil, allCountStoragePending("inconsistent signed SUM witnesses")
	}
	if p.Cmp(big.NewInt(math.MaxInt64)) > 0 || n.Cmp(big.NewInt(math.MinInt64)) < 0 {
		if p.Sign() != 0 && n.Sign() != 0 {
			return nil, allCountStoragePending("mixed-sign SUM intermediate overflow/order")
		}
		return nil, &WAPAllCountSQLError{Number: 8115, State: 2, Severity: 16}
	}
	if !t.IsInt64() {
		return nil, allCountStoragePending("SUM witness failed Int64 proof")
	}
	value := t.Int64()
	return auth.NewWAPAllCountDataset(&value), nil
}

func allCountInteger(value sql.NullString) (*big.Int, error) {
	if !value.Valid {
		return nil, nil
	}
	digits := value.String
	if len(digits) != 0 && digits[0] == '-' {
		digits = digits[1:]
	}
	if len(digits) == 0 {
		return nil, allCountStoragePending("non-integral MySQL SUM DECIMAL")
	}
	for _, digit := range []byte(digits) {
		if digit < '0' || digit > '9' {
			return nil, allCountStoragePending("non-integral MySQL SUM DECIMAL")
		}
	}
	number, ok := new(big.Int).SetString(value.String, 10)
	if !ok {
		return nil, allCountStoragePending("MySQL SUM integer decoding")
	}
	return number, nil
}
