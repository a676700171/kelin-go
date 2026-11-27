package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const referenceClassSiteSQL = "SELECT `userid` FROM `class` WHERE `classid`=? LIMIT 1"
const referenceDomainSiteCandidatesSQL = "SELECT `domain`,`realpath` FROM `domainname` WHERE `ID`<>1"
const referenceUsernameSiteCandidatesSQL = "SELECT `username`,`siteid` FROM `user`"

func referenceClassSiteReadPending(name string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPReferenceClassSitePending, name)
}

// WapTool uses its current static connection, not a new class/user BLL. Keep
// provider resolution lazy and independent for each reached ExecuteDataset.
func (r *WAPBLLRuntime) ReferenceClassSiteLookups(ctx context.Context, instance func() (legacy.Text, error)) auth.WAPReferenceClassSiteSteps {
	lookup := func(kind string, argument any) (legacy.Text, error) {
		if r == nil || r.Resolve == nil || instance == nil {
			return nil, referenceClassSiteReadPending("current WapTool provider")
		}
		name, err := instance()
		if err != nil {
			return nil, err
		}
		c, err := r.Resolve(name)
		if err != nil {
			return nil, err
		}
		return readReferenceClassSite(ctx, c, kind, argument)
	}
	return auth.WAPReferenceClassSiteSteps{
		DomainPath:   func(v legacy.Text) (legacy.Text, error) { return lookup("domain", v) },
		UsernameSite: func(v legacy.Text) (legacy.Text, error) { return lookup("username", v) },
		ClassSite:    func(v int64) (legacy.Text, error) { return lookup("class", v) },
	}
}

func readReferenceClassSite(ctx context.Context, c *WAPBLLConnection, kind string, argument any) (legacy.Text, error) {
	conn, ctx, cancel, err := domainOpen(ctx, c)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	x := legacy.TextFromString
	if kind == "class" {
		class, ok := argument.(int64)
		if !ok {
			return nil, referenceClassSiteReadPending("BIGINT class parameter")
		}
		var value sql.NullString
		if err := conn.QueryRowContext(ctx, referenceClassSiteSQL, class).Scan(&value); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return x("0"), nil
			}
			return nil, err
		}
		if !utf8.ValidString(value.String) {
			return nil, referenceClassSiteReadPending("class userid encoding")
		}
		// DBNull.ToString is empty, unlike a dataset without rows.
		return x(value.String), nil
	}
	query, missing := referenceDomainSiteCandidatesSQL, ""
	if kind == "username" {
		query, missing = referenceUsernameSiteCandidatesSQL, "0"
	} else if kind != "domain" {
		return nil, referenceClassSiteReadPending("source SELECT kind")
	}
	value, ok := argument.(legacy.Text)
	if !ok {
		return nil, referenceClassSiteReadPending("NVARCHAR parameter")
	}
	if !slices.Equal(value, x(value.String())) {
		return nil, referenceClassSiteReadPending("parameter UTF-16 storage")
	}
	key, err := wapVuserComparisonKey(value.String())
	if err != nil {
		return nil, err
	}
	// As in the retained domain reader, binary MySQL equality cannot decide
	// source CI_AS equality. Preserve native row order; add no synthetic sort.
	rows, err := conn.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type row struct{ match, result sql.NullString }
	var data []row
	for rows.Next() {
		var v row
		if err := rows.Scan(&v.match, &v.result); err != nil {
			return nil, err
		}
		data = append(data, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := conn.Close(); err != nil {
		return nil, err
	}
	var unresolved error
	for _, v := range data {
		if value == nil || !v.match.Valid {
			continue
		}
		stored, err := wapVuserComparisonKey(v.match.String)
		if err != nil {
			unresolved = referenceClassSiteReadPending("stored CI_AS comparison alphabet")
			continue
		}
		if stored != key {
			continue
		}
		if unresolved != nil {
			return nil, unresolved
		}
		if !utf8.ValidString(v.result.String) {
			return nil, referenceClassSiteReadPending("result UTF-16 storage")
		}
		return x(v.result.String), nil
	}
	if unresolved != nil {
		return nil, unresolved
	}
	return x(missing), nil
}
