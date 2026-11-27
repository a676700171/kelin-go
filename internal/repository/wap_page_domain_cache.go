package repository

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const pageDomainCacheQuery = "SELECT `id`,`domain` FROM `domainname`"

func (r *WAPBLLRuntime) PageDomainCacheSteps(ctx context.Context, config func(legacy.Text) (legacy.Text, error)) auth.WAPPageDomainCacheSteps {
	return auth.WAPPageDomainCacheSteps{
		Config: config,
		Connection: func(instance legacy.Text) (any, error) {
			if r == nil || r.Resolve == nil {
				return nil, domainStoragePending("PageWap current connection provider")
			}
			// c() creates no BLL and assigns none of their independent statics.
			return r.Resolve(instance)
		},
		ExecuteDataset: func(owner any, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
			c, ok := owner.(*WAPBLLConnection)
			if !ok {
				return nil, domainStoragePending("PageWap resolved connection")
			}
			return c.queryPageDomainCache(ctx, command, source)
		},
	}
}

func (c *WAPBLLConnection) queryPageDomainCache(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	conn, ctx, cancel, err := domainOpen(ctx, c)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPPageDomainCacheSQL)) {
		return nil, domainStoragePending("original PageWap id/domain SELECT")
	}
	rows, err := conn.QueryContext(ctx, pageDomainCacheQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"id", "domain"}) {
		return nil, domainStoragePending("PageWap id/domain projection")
	}
	var result []*auth.WAPCountRow
	for rows.Next() {
		var id sql.NullInt64
		var domain sql.NullString
		if err := rows.Scan(&id, &domain); err != nil {
			return nil, err
		}
		var idValue, domainValue any = &auth.WAPCountDBNull{}, &auth.WAPCountDBNull{}
		if id.Valid {
			if id.Int64 < math.MinInt32 || id.Int64 > math.MaxInt32 {
				return nil, domainStoragePending("PageWap original ID Int32 box")
			}
			idValue = &auth.WAPCounterInt32{Value: int32(id.Int64)}
		}
		if domain.Valid {
			if !utf8.ValidString(domain.String) {
				return nil, domainStoragePending("PageWap domain UTF16 storage")
			}
			domainValue = &auth.WAPCountString{Value: legacy.TextFromString(domain.String)}
		}
		result = append(result, &auth.WAPCountRow{Cells: map[string]any{"id": idValue, "domain": domainValue}})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(result), nil
}
