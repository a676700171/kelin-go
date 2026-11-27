package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"time"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var smallTypeDeleteSource = regexp.MustCompile(`^delete  from wap2_smallType where siteid=(-?[0-9]+) and systype='card' and id=(-?[0-9]+)$`)

var smallTypeDeleteQuery = buildSmallTypeDeleteQuery()

const smallTypeDeleteDomain = "^[0-9A-Za-z._@? '\uff10-\uff19\uff21-\uff3a\uff41-\uff5a-]*[ \u3000]*\\z"

func buildSmallTypeDeleteQuery() string {
	// Evaluate the witnessed collation predicate inside the DELETE itself. An
	// unproved target value raises a statement error, not a silent binary miss.
	value := "`systype`"
	for _, unit := range "cCaArRdD" {
		value = "REPLACE(" + value + ",'" + string(unit+0xfee0) + "','" + string(unit) + "')"
	}
	value = "REPLACE(" + value + ",'\u3000',' ')"
	return "DELETE FROM `wap2_smalltype` WHERE `siteid`=? AND `id`=? AND (CASE WHEN REGEXP_LIKE(`systype`,?,'c') THEN CAST(RTRIM(LOWER(" + value + ")) AS BINARY)=CAST('card' AS BINARY) WHEN CAST(`systype` AS BINARY) IN (CAST('c\u00e1rd' AS BINARY),CAST('car\u0111' AS BINARY)) THEN 0 ELSE JSON_EXTRACT(CONCAT('unproved-smallType:',`systype`),'$') END)"
}

func planSmallTypeDelete(source legacy.Text) ([]any, error) {
	parts := smallTypeDeleteSource.FindStringSubmatch(source.String())
	if parts == nil {
		return nil, smallTypeListStoragePending("Delete original site/card/id literal command")
	}
	args := make([]any, 2)
	for i, raw := range parts[1:] {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || strconv.FormatInt(n, 10) != raw {
			return nil, smallTypeListStoragePending("Delete canonical original parsed signed Int64 literal")
		}
		args[i] = n
	}
	return append(args, smallTypeDeleteDomain), nil
}

func (c *WAPBLLConnection) executeWAPSmallTypeDelete(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, smallTypeListStoragePending("Delete saved MainBll CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if len(source) == 0 {
		return 0, &WAPUserVisitEmptyCommand{}
	}
	if len(source) == 1 && source[0] == ' ' {
		return -1, nil
	}
	args, err := planSmallTypeDelete(source)
	if err != nil {
		return 0, err
	}
	if err := guardSmallTypeUpdate(ctx, conn, 4096); err != nil {
		return 0, err
	}
	result, err := conn.ExecContext(ctx, smallTypeDeleteQuery, args...)
	if err != nil {
		var native *mysql.MySQLError
		if errors.As(err, &native) && native.Number == 3141 {
			return 0, fmt.Errorf("%w: Delete atomic systype comparison outside witnessed domain: %w", auth.ErrWAPSmallTypeListPending, err)
		}
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if count < math.MinInt32 || count > math.MaxInt32 {
		return 0, smallTypeListStoragePending("Delete post-command original Int32 result")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateSQLSmallTypeDelete(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, raw legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, smallTypeListStoragePending("Delete saved MainBll DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(raw, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, sql legacy.Text) (int32, error) {
				c, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, smallTypeListStoragePending("Delete saved command receiver")
				}
				return c.executeWAPSmallTypeDelete(ctx, sql)
			},
		})
	}})
}
