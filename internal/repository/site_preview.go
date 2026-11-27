package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type SitePreviewStyleConnection struct {
	DB       *sql.DB
	Identity legacy.Text
}

// Each style BLL retains its own DAL provider resolved during construction.
// The original static InstanceName changes, but never retargets older owners.
type SitePreviewStyleBLLRuntime struct {
	Resolve func(legacy.Text) (*SitePreviewStyleConnection, error)
	mu      sync.Mutex
	name    legacy.Text
}

func NewSitePreviewStyleBLLRuntime(resolve func(legacy.Text) (*SitePreviewStyleConnection, error)) *SitePreviewStyleBLLRuntime {
	return &SitePreviewStyleBLLRuntime{Resolve: resolve, name: legacy.Text{}}
}

func (r *SitePreviewStyleBLLRuntime) New(instance legacy.Text) (*SitePreviewStyleConnection, error) {
	if r == nil {
		return nil, auth.ErrSitePreviewPending
	}
	r.mu.Lock()
	if instance == nil {
		r.name = nil
	} else {
		r.name = append(legacy.Text{}, instance...)
	}
	r.mu.Unlock()
	if r.Resolve == nil {
		return nil, auth.ErrSitePreviewPending
	}
	owner, err := r.Resolve(instance)
	if err == nil && owner == nil {
		return nil, auth.ErrSitePreviewPending
	}
	return owner, err
}

const sitePreviewStyleProjection = "`ID`,`siteid`,`style`,`style_type`,`style_name`,`create_user`,`create_time`,`rank`,`style_color`,`isSystem`"

func sitePreviewStyleNativeSQL(model *auth.WAP2StyleModel) (string, []any, error) {
	if model == nil {
		return "", nil, legacy.ErrCLRNullString
	}
	query := "SELECT " + sitePreviewStyleProjection + " FROM `wap2_style` WHERE 1=1"
	args := []any{}
	if model.SiteID != 0 {
		query += " AND `siteid`=?"
		args = append(args, model.SiteID)
	}
	if model.IsSystem == 1 {
		query += " AND `isSystem`=1"
	} else {
		query += " AND `isSystem`<>1"
	}
	return query + " ORDER BY `rank` ASC", args, nil
}

func (owner *SitePreviewStyleConnection) GetStyleList(ctx context.Context, model *auth.WAP2StyleModel) ([]*auth.WAP2StyleModel, error) {
	if owner == nil {
		return nil, legacy.ErrCLRNullString
	}
	query, args, err := sitePreviewStyleNativeSQL(model)
	if err != nil {
		return nil, err
	}
	if owner.DB == nil {
		return nil, auth.ErrSitePreviewPending
	}
	// The string overload opens first; PrepareCommand then sets 120 seconds.
	conn, err := owner.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	rows, err := conn.QueryContext(ctx, query, args...)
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
		row := map[string]*auth.SitePreviewStyleCell{}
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
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.MapSitePreviewStyleDataset(dataset, auth.SitePreviewStyleMapSteps{ParseDate: func(value legacy.Text) (legacy.CLRDateTimeValue, error) {
		if len(value) == 0 {
			return legacy.CLRDateTimeValue{}, legacy.ErrCLRFormat
		}
		return legacy.ParseCLRVisitGeneralDateZhCN(value)
	}})
}

func sitePreviewStyleNativeCell(column string, value any) (*auth.SitePreviewStyleCell, error) {
	if value == nil {
		return &auth.SitePreviewStyleCell{DBNull: true}, nil
	}
	if strings.EqualFold(column, "create_time") {
		var civil time.Time
		switch date := value.(type) {
		case time.Time:
			civil = date
		case []byte:
			var err error
			civil, err = time.Parse("2006-01-02 15:04:05", string(date))
			if err != nil {
				return nil, legacy.ErrCLRFormat
			}
		case string:
			var err error
			civil, err = time.Parse("2006-01-02 15:04:05", date)
			if err != nil {
				return nil, legacy.ErrCLRFormat
			}
		default:
			return nil, errors.New("style datetime driver type pending")
		}
		if civil.Year() < 1 || civil.Year() > 9999 {
			return nil, legacy.ErrCLRFormat
		}
		text := fmt.Sprintf("%04d/%d/%d %d:%02d:%02d", civil.Year(), civil.Month(), civil.Day(), civil.Hour(), civil.Minute(), civil.Second())
		return &auth.SitePreviewStyleCell{Text: legacy.TextFromString(text)}, nil
	}
	var text string
	switch value := value.(type) {
	case string:
		text = value
	case []byte:
		text = string(value)
	case int64:
		text = strconv.FormatInt(value, 10)
	default:
		return nil, errors.New("style driver cell type pending")
	}
	return &auth.SitePreviewStyleCell{Text: legacy.TextFromString(text)}, nil
}
