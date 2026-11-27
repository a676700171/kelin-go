package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

const webTemplateColumns = "siteid,classid,html3_2,config3_2,html3_3,config3_3,html4_2,config4_2,html4_3,config4_3,MakerID,addtime,hangbiaoshi"
const webTemplateByID = "SELECT " + webTemplateColumns + " FROM wap3_htmlContent WHERE siteid=? AND classid=? LIMIT 1"
const webCSSDefault = "SELECT style FROM wap3_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1"
const webCSSByID = "SELECT style FROM wap3_style WHERE siteid=? AND id=? LIMIT 1"
const userCSSDefault = "SELECT style FROM wap2_style WHERE siteid=? AND style_type=1 AND issystem<>1 LIMIT 1"
const userCSSByID = "SELECT style FROM wap2_style WHERE siteid=? AND id=? LIMIT 1"
const publicWAPStyleOptions = "SELECT `ID`,`siteid`,`style`,`style_type`,`style_name`,`create_user`,`create_time`,`rank`,`style_color`,`isSystem` FROM `%s` WHERE `siteid`=? AND `isSystem`<>1 ORDER BY `rank` ASC"

type WebTemplateColumnError struct {
	Column string
	Cause  error
}

func (e *WebTemplateColumnError) Error() string {
	return "legacy web template conversion failed at " + e.Column
}
func (e *WebTemplateColumnError) Unwrap() error { return e.Cause }

// GetWAPWebTemplate preserves the original 13-column projection and unique
// site/class lookup. A missing row is nil, never a fabricated default template.
func (r Users) GetWAPWebTemplate(ctx context.Context, site, column int64) (*auth.WAPWebTemplateModel, error) {
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	var cells [13]sql.NullString
	dest := make([]any, len(cells))
	for i := range cells {
		dest[i] = &cells[i]
	}
	err := r.DB.QueryRowContext(ctx, webTemplateByID, site, column).Scan(dest...)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeWAPWebTemplate(cells)
}

func decodeWAPWebTemplate(cells [13]sql.NullString) (*auth.WAPWebTemplateModel, error) {
	m := auth.NewWAPWebTemplateModel()
	fields := []struct {
		name  string
		index int
		dest  any
	}{
		{"siteid", 0, &m.SiteID}, {"classid", 1, &m.ClassID},
		{"html3_2", 2, &m.HTML3List}, {"config3_2", 3, &m.Config3List}, {"html3_3", 4, &m.HTML3View}, {"config3_3", 5, &m.Config3View},
		{"html4_2", 6, &m.HTML4List}, {"config4_2", 7, &m.Config4List}, {"html4_3", 8, &m.HTML4View}, {"config4_3", 9, &m.Config4View},
		{"MakerID", 10, &m.MakerID}, {"addtime", 11, &m.Added}, {"hangbiaoshi", 12, &m.HangBiaoShi},
	}
	for _, f := range fields {
		value := cells[f.index].String
		var err error
		switch target := f.dest.(type) {
		case *legacy.Text:
			// Original DBNull.ToString() assigns a non-null empty string.
			*target = legacy.TextFromString(value)
		case *int64:
			if value != "" {
				*target, err = legacy.ParseInt64(value)
			}
		case *time.Time:
			if value != "" {
				var parsed time.Time
				parsed, err = time.ParseInLocation("2006-01-02 15:04:05", value, legacy.Shanghai())
				if err != nil || parsed.Year() < 1 {
					err = legacy.ErrCLRFormat
				} else {
					// SqlClient DateTime.ToString()/Parse loses fractions before
					// hydration, not during MySQL storage.
					*target = parsed.Truncate(time.Second)
				}
			}
		}
		if err != nil {
			return nil, &WebTemplateColumnError{Column: f.name, Cause: err}
		}
	}
	return m, nil
}

type WAPWebCSSParameterError struct {
	Name  string
	Cause error
}

func (e *WAPWebCSSParameterError) Error() string {
	return "legacy web CSS parameter conversion failed at " + e.Name
}
func (e *WAPWebCSSParameterError) Unwrap() error { return e.Cause }

// Preparation stops at ExecuteDataset, before SqlClient converts the BigInt
// parameters. Null cs throws before any query is prepared.
func prepareWAPWebCSS(site, css legacy.Text) (string, []legacy.Text, error) {
	return prepareWAPCSS(site, css, true)
}

func prepareWAPCSS(site, css legacy.Text, web bool) (string, []legacy.Text, error) {
	if css == nil {
		return "", nil, legacy.ErrCLRNullString
	}
	css = css.Trim()
	defaultQuery, idQuery := userCSSDefault, userCSSByID
	if web {
		defaultQuery, idQuery = webCSSDefault, webCSSByID
	}
	if len(css) == 0 || (len(css) == 1 && css[0] == '0') {
		return defaultQuery, []legacy.Text{site}, nil
	}
	return idQuery, []legacy.Text{site, css}, nil
}

func wapWebCSSArgs(values []legacy.Text) ([]any, error) {
	args := make([]any, len(values))
	for i, value := range values {
		name := "@siteid"
		if i == 1 {
			name = "@id"
		}
		n, err := legacy.CoerceSQLBigInt(value)
		if err != nil {
			return nil, &WAPWebCSSParameterError{Name: name, Cause: err}
		}
		args[i] = n
	}
	// The shared original DbHelperSQL attaches null Values as DBNull.
	return args, nil
}

// GetWAPWebCSS is the web CSS DAL, not the WAP/user CSS helper. Both branches
// retain unordered TOP 1; ID lookup does not add a type/system predicate.
func (r Users) GetWAPWebCSS(ctx context.Context, site, css legacy.Text) (legacy.Text, error) {
	return r.getWAPCSS(ctx, site, css, true)
}

func (r Users) GetWAPUserCSS(ctx context.Context, site, css legacy.Text) (legacy.Text, error) {
	return r.getWAPCSS(ctx, site, css, false)
}

// GetPublicWAPStyleOptions mirrors both public skin-page GetStyleList DALs.
// The table is selected only from the two native public style families.
func (r Users) GetPublicWAPStyleOptions(ctx context.Context, siteID int64, web bool) ([]*auth.WAP2StyleModel, error) {
	table := "wap2_style"
	if web {
		table = "wap3_style"
	}
	if r.DB == nil || r.Timeout <= 0 || siteID <= 0 {
		return nil, auth.ErrSitePreviewPending
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	conn, err := r.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	rows, err := conn.QueryContext(ctx, fmt.Sprintf(publicWAPStyleOptions, table), siteID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if len(columns) != 10 {
		return nil, auth.ErrSitePreviewPending
	}
	dataset := &auth.SitePreviewStyleDataset{Tables: [][]map[string]*auth.SitePreviewStyleCell{{}}}
	for rows.Next() {
		cells := make([]any, len(columns))
		dest := make([]any, len(columns))
		for i := range cells {
			dest[i] = &cells[i]
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, err
		}
		row := make(map[string]*auth.SitePreviewStyleCell, len(columns))
		for i, column := range columns {
			cell, err := sitePreviewStyleNativeCell(column, cells[i])
			if err != nil {
				return nil, &auth.SitePreviewStyleColumnError{Column: column, Cause: err}
			}
			row[column] = cell
		}
		dataset.Tables[0] = append(dataset.Tables[0], row)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return auth.MapSitePreviewStyleDataset(dataset, auth.SitePreviewStyleMapSteps{ParseDate: func(value legacy.Text) (legacy.CLRDateTimeValue, error) {
		if len(value) == 0 {
			return legacy.CLRDateTimeValue{}, legacy.ErrCLRFormat
		}
		return legacy.ParseCLRVisitGeneralDateZhCN(value)
	}})
}

func (r Users) getWAPCSS(ctx context.Context, site, css legacy.Text, web bool) (legacy.Text, error) {
	query, params, err := prepareWAPCSS(site, css, web)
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
	args, err := wapWebCSSArgs(params)
	if err != nil {
		return nil, err
	}
	var style sql.NullString
	err = conn.QueryRowContext(ctx, query, args...).Scan(&style)
	if errors.Is(err, sql.ErrNoRows) {
		return legacy.Text{}, nil
	}
	if err != nil {
		return nil, err
	}
	return legacy.TextFromString(style.String), nil
}
