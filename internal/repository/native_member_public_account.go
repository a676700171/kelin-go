package repository

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"
	"unicode/utf8"
)

var (
	ErrNativeMemberPublicAccountDependencies = errors.New("native member public-account dependencies are missing")
	ErrNativeMemberPublicAccountUnconfirmed  = errors.New("native member public-account projection is unconfirmed")
)

type NativeMemberPublicAccount struct {
	SiteID   int64
	ID, Name string
}

// The configured native read pool selects only the public display projection.
// Credentials, tokens, publicID and app secrets never enter this result.
type NativeMemberPublicAccountRepository struct {
	ReadDB  *sql.DB
	Timeout time.Duration
}

const nativeMemberPublicAccountSQL = "SELECT `siteid`,`weiXinName`,`publicName` FROM `wap_weixin_config` WHERE `siteid`=? LIMIT 2"

type nativeMemberPublicAccountText string

func (text *nativeMemberPublicAccountText) Scan(value any) error {
	var decoded string
	switch value := value.(type) {
	case nil:
		// The latest NVarChar DataRow.ToString maps DBNull to an empty string.
	case string:
		decoded = value
	case []byte:
		decoded = string(value)
	default:
		return ErrNativeMemberPublicAccountUnconfirmed
	}
	if !utf8.ValidString(decoded) {
		return ErrNativeMemberPublicAccountUnconfirmed
	}
	*text = nativeMemberPublicAccountText(decoded)
	return nil
}

func (r NativeMemberPublicAccountRepository) FindMemberLoginPublicAccount(ctx context.Context, siteID int64) (*NativeMemberPublicAccount, error) {
	if ctx == nil || r.ReadDB == nil || r.Timeout <= 0 || siteID <= 0 {
		return nil, ErrNativeMemberPublicAccountDependencies
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	rows, err := r.ReadDB.QueryContext(ctx, nativeMemberPublicAccountSQL, siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(columns, []string{"siteid", "weiXinName", "publicName"}) {
		return nil, ErrNativeMemberPublicAccountUnconfirmed
	}
	var account *NativeMemberPublicAccount
	for rows.Next() {
		if account != nil {
			return nil, ErrNativeMemberPublicAccountUnconfirmed
		}
		var site sql.NullInt64
		var id, name nativeMemberPublicAccountText
		if err := rows.Scan(&site, &id, &name); err != nil {
			return nil, err
		}
		if !site.Valid || site.Int64 != siteID {
			return nil, ErrNativeMemberPublicAccountUnconfirmed
		}
		account = &NativeMemberPublicAccount{SiteID: site.Int64, ID: string(id), Name: string(name)}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return account, nil
}
