package repository

import (
	"context"
	"database/sql"
	"errors"

	"kelin-go/internal/legacy"
)

const nativeWAPStyleDefault = "SELECT ID,siteid,style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1"
const nativeWAPStyleByID = "SELECT ID,siteid,style FROM wap2_style WHERE siteid=? AND id=? LIMIT 1"

// NativeWAPStylePresentation identifies the same unordered row as GetWAPUserCSS.
// Global header markup is not a wap2_style column; do not infer it from Style.
type NativeWAPStylePresentation struct {
	Found           bool
	ID, SiteID      int64
	Style           legacy.Text
	StyleWasSQLNull bool
}

func prepareNativeWAPStyle(site, css legacy.Text) (string, []legacy.Text, error) {
	query, values, err := prepareWAPCSS(site, css, false)
	if err != nil {
		return "", nil, err
	}
	if query == userCSSDefault {
		return nativeWAPStyleDefault, values, nil
	}
	return nativeWAPStyleByID, values, nil
}

// GetNativeWAPStylePresentation reads identity and CSS in one statement. Callers
// must consume this Style rather than issuing a second default CSS lookup.
func (r Users) GetNativeWAPStylePresentation(ctx context.Context, site, css legacy.Text) (*NativeWAPStylePresentation, error) {
	query, values, err := prepareNativeWAPStyle(site, css)
	if err != nil {
		return nil, err
	}
	if r.DB == nil {
		return nil, bllPending("web CSS DAL database connection")
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	args, err := wapWebCSSArgs(values)
	if err != nil {
		return nil, err
	}
	row := &NativeWAPStylePresentation{Style: legacy.Text{}}
	var style sql.NullString
	err = conn.QueryRowContext(ctx, query, args...).Scan(&row.ID, &row.SiteID, &style)
	if errors.Is(err, sql.ErrNoRows) {
		return row, nil
	}
	if err != nil {
		return nil, err
	}
	row.Found = true
	row.Style = legacy.TextFromString(style.String)
	row.StyleWasSQLNull = !style.Valid
	return row, nil
}
