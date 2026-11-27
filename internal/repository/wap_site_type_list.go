package repository

import (
	"context"
	"database/sql"
	"math"
	"slices"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

type WAPSiteTypeBLL struct {
	ctx        context.Context
	connection *WAPBLLConnection
}

func (r *WAPBLLRuntime) NewSiteTypeBLL(ctx context.Context, instance legacy.Text) (*WAPSiteTypeBLL, error) {
	if r == nil {
		return nil, baseSiteInfoStoragePending("sitetype_BLL runtime")
	}
	r.siteTypeLast.Store(&instance)
	if r.Resolve == nil {
		return nil, baseSiteInfoStoragePending("sitetype_DAL connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPSiteTypeBLL{ctx: ctx, connection: connection}, nil
}

func (r *WAPBLLRuntime) LastSiteTypeInstance() legacy.Text {
	if r == nil || r.siteTypeLast.Load() == nil {
		return legacy.TextFromString("")
	}
	return *r.siteTypeLast.Load()
}

func (c *WAPBLLConnection) QueryWAPSiteTypeList(ctx context.Context, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
	if c == nil || c.CommandDB == nil {
		return nil, baseSiteInfoStoragePending("saved sitetype_DAL CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPSiteTypeListSQL)) {
		return nil, baseSiteInfoStoragePending("original sitetype list command")
	}
	rows, err := conn.QueryContext(ctx, "SELECT * FROM `sitetype` ORDER BY `rank` ASC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	if !slices.Equal(names, []string{"ID", "classname", "rank", "HangBiaoShi"}) {
		return nil, baseSiteInfoStoragePending("original four-column sitetype projection")
	}
	var values []*auth.WAPCountRow
	for rows.Next() {
		var id, rank, hang sql.NullInt64
		var className sql.NullString
		if err := rows.Scan(&id, &className, &rank, &hang); err != nil {
			return nil, err
		}
		cells := make(map[string]any, 4)
		for _, v := range []struct {
			name  string
			value sql.NullInt64
		}{{"id", id}, {"rank", rank}, {"HangBiaoShi", hang}} {
			var cell any = &auth.WAPCountDBNull{}
			if v.value.Valid {
				if v.value.Int64 < math.MinInt32 || v.value.Int64 > math.MaxInt32 {
					return nil, baseSiteInfoStoragePending("sitetype SQL Int32 box")
				}
				cell = &auth.WAPCounterInt32{Value: int32(v.value.Int64)}
			}
			cells[v.name] = cell
		}
		cells["classname"] = &auth.WAPCountDBNull{}
		if className.Valid {
			cells["classname"] = &auth.WAPCountString{Value: legacy.TextFromString(className.String)}
		}
		values = append(values, &auth.WAPCountRow{Cells: cells})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	return auth.NewWAPCountDataset(values), nil
}

func (b *WAPSiteTypeBLL) GetListVoALL() (*auth.WAPSiteTypeList, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	return auth.WAPSiteTypeGetListVoALL(auth.WAPSiteTypeDatasetSteps{
		Connection: func() (any, error) { return b.connection, nil },
		ExecuteDataset: func(owner any, command int32, source legacy.Text) (*auth.WAPCountDataset, error) {
			if owner == nil {
				return nil, legacy.ErrCLRNullString
			}
			c, ok := owner.(*WAPBLLConnection)
			if !ok {
				return nil, baseSiteInfoStoragePending("saved site type provider")
			}
			return c.QueryWAPSiteTypeList(b.ctx, command, source)
		},
	})
}
