package httpapp

import (
	"math"
	"slices"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func (f *LegacySiteRuntime) newLinkDesktopAddUserHTTP(c *gin.Context) (*basePageHTTP, *auth.LinkDesktopAddUserPageState, func(), error) {
	var derived *auth.LinkDesktopAddUserPageState
	p, _, unlock, err := f.newDerivedBasePageHTTP(c, func(base auth.BasePageInitSteps) (*auth.BasePageState, error) {
		var err error
		derived, err = auth.NewLinkDesktopAddUserPageState(f.linkDesktopAddUser, auth.LinkDesktopAddUserPageConstructorSteps{
			Config: f.WAPSettings.GetAppString, Base: base,
		})
		if err != nil {
			return nil, err
		}
		return derived.BasePageState, nil
	})
	if err != nil {
		return nil, nil, nil, err
	}
	return p, derived, unlock, nil
}

// Connect the original LoadType method to its saved sys_wap_all_type DAL.
// Control implementations and rendering belong to the separate renderer owner.
func (f *LegacySiteRuntime) linkDesktopAddUserTypeSteps(p *basePageHTTP, controls auth.LinkDesktopAddUserPageControls) auth.LinkDesktopAddUserLoadTypeSteps {
	pending := func() error { return auth.ErrLinkDesktopAddUserPagePending }
	return auth.LinkDesktopAddUserLoadTypeSteps{
		UserID: func() (legacy.Text, error) {
			if p == nil || p.session == nil {
				return nil, pending()
			}
			return p.readSessionProperty("Cache:UserID")
		},
		NewBLL: func(instance legacy.Text) (any, error) {
			if f.WAPBLL == nil {
				return nil, pending()
			}
			return f.WAPBLL.NewLinkDesktopTypeBLL(instance)
		},
		GetListBySQL: func(owner any, source legacy.Text) (any, error) {
			bll, ok := owner.(*repository.LinkDesktopTypeBLL)
			if !ok || bll == nil || p == nil || p.http == nil {
				return nil, pending()
			}
			return bll.GetListBySQL(p.http.context.Request.Context(), source)
		},
		Tables: func(value any) (any, error) {
			data, ok := value.(*auth.LinkDesktopTypeDataset)
			if !ok || data == nil {
				return nil, pending()
			}
			return data.Tables, nil
		},
		TableAt: func(value any, index int32) (any, error) {
			tables, ok := value.(*auth.LinkDesktopTypeTables)
			if !ok || tables == nil {
				return nil, pending()
			}
			if index < 0 || int(index) >= len(tables.Values) {
				return nil, &auth.WAPCounterDataIndexError{Collection: "tables", Index: index}
			}
			return tables.Values[index], nil
		},
		Rows: func(value any) (any, error) {
			table, ok := value.(*auth.LinkDesktopTypeTable)
			if !ok || table == nil {
				return nil, pending()
			}
			return table.Rows, nil
		},
		RowCount: func(value any) (int32, error) {
			rows, ok := value.(*auth.LinkDesktopTypeRows)
			if !ok || rows == nil || len(rows.Values) > math.MaxInt32 {
				return 0, pending()
			}
			return int32(len(rows.Values)), nil
		},
		Columns: func(value any) (any, error) {
			table, ok := value.(*auth.LinkDesktopTypeTable)
			if !ok || table == nil {
				return nil, pending()
			}
			return table.Columns, nil
		},
		ColumnAt: func(value any, name legacy.Text) (any, error) {
			columns, ok := value.(*auth.LinkDesktopTypeColumns)
			if !ok || columns == nil {
				return nil, pending()
			}
			for _, column := range columns.Values {
				if column != nil && slices.Equal(column.Name, name) {
					return column, nil
				}
			}
			return nil, nil
		},
		ColumnToString: func(value any) (legacy.Text, error) {
			column, ok := value.(*auth.LinkDesktopTypeColumn)
			if !ok || column == nil {
				return nil, pending()
			}
			return append(legacy.Text{}, column.Name...), nil
		},
		Controls: controls,
	}
}
