package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPSiteSetDefaultStoragePending = errors.New("original SiteSetDefault Version storage is pending")

func siteSetDefaultStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPSiteSetDefaultStoragePending, stage)
}

// Accept only the original Version assignment; retain the full user write guard.
func planWAPSiteSetDefaultWrite(source legacy.Text) ([]any, int64, error) {
	tokens, literals, err := chargeBanklogSQLTokens(source)
	if err != nil || len(literals) != 1 {
		return nil, 0, siteSetDefaultStoragePending("one original non-N Version literal")
	}
	p := userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}
	if !p.take("update") || p.ident() != "user" || !p.take("set") || p.ident() != "version" || !p.take("=") {
		return nil, 0, siteSetDefaultStoragePending("original Version-only assignment")
	}
	version, err := p.literalWithByteLimit(8000)
	if err != nil {
		return nil, 0, siteSetDefaultStoragePending("original non-N CP936 literal domain")
	}
	if !p.take("where") || p.ident() != "userid" || !p.take("=") {
		return nil, 0, siteSetDefaultStoragePending("original site userid predicate")
	}
	site, err := p.integer()
	if err != nil || p.pos != len(tokens) {
		return nil, 0, siteSetDefaultStoragePending("original BigInt site/trailing command domain")
	}
	return []any{version, site}, 4096 + int64(len(version))*2, nil
}

func (c *WAPBLLConnection) executeWAPSiteSetDefault(ctx context.Context, source legacy.Text) (int32, error) {
	if c == nil || c.CommandDB == nil {
		return 0, siteSetDefaultStoragePending("saved MainBll command connection")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args, packetBytes, err := planWAPSiteSetDefaultWrite(source)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, siteSetDefaultStoragePending("original matched ExecuteNonQuery result")
	}
	if err := guardWAPUserPersonal(ctx, conn, packetBytes); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrWAPSiteSetDefaultStoragePending, err)
	}
	result, err := conn.ExecContext(ctx, "UPDATE `user` SET `version`=? WHERE `userid`=?", args...)
	if err != nil {
		return 0, err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return 0, fmt.Errorf("%w: post-command RowsAffected: %w", ErrWAPSiteSetDefaultStoragePending, err)
	}
	if count < math.MinInt32 || count > math.MaxInt32 {
		return 0, siteSetDefaultStoragePending("post-command Int32 result")
	}
	return int32(count), nil
}

func (b *WAPUserBLL) UpdateSQLSiteSetDefault(ctx context.Context, source legacy.Text) (int64, error) {
	if b == nil {
		return 0, legacy.ErrCLRNullString
	}
	return auth.UpdateSQLWAPUserBLL(&auth.WAPUserVisitBLLReference{DAL: b.dal}, source, auth.WAPUserVisitBLLSteps{UpdateSQL: func(saved any, raw legacy.Text) (int64, error) {
		dal, ok := saved.(*wapUserDAL)
		if !ok {
			return 0, siteSetDefaultStoragePending("saved MainBll DAL receiver")
		}
		if dal == nil {
			return 0, legacy.ErrCLRNullString
		}
		return auth.UpdateSQLWAPUserDAL(raw, auth.WAPUserVisitDALSteps{
			Connection: func() (any, error) { return dal.connection, nil },
			ExecuteQuery: func(owner any, raw legacy.Text) (int32, error) {
				c, ok := owner.(*WAPBLLConnection)
				if !ok {
					return 0, siteSetDefaultStoragePending("saved command receiver")
				}
				return c.executeWAPSiteSetDefault(ctx, raw)
			},
		})
	}})
}
