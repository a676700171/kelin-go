package auth

import "kelin-go/internal/legacy"

// LoadType needs DataColumn objects even when its query returns no rows.
// Keep this schema separate from the rows-only counter datasets.
type LinkDesktopTypeColumn struct{ Name legacy.Text }
type LinkDesktopTypeColumns struct{ Values []*LinkDesktopTypeColumn }
type LinkDesktopTypeRows struct{ Values []*WAPCounterRow }
type LinkDesktopTypeTable struct {
	Columns *LinkDesktopTypeColumns
	Rows    *LinkDesktopTypeRows
}
type LinkDesktopTypeTables struct{ Values []*LinkDesktopTypeTable }
type LinkDesktopTypeDataset struct{ Tables *LinkDesktopTypeTables }

func NewLinkDesktopTypeDataset(rows []*WAPCounterRow) *LinkDesktopTypeDataset {
	columns := &LinkDesktopTypeColumns{}
	for _, name := range []string{"classid", "classname", "link"} {
		columns.Values = append(columns.Values, &LinkDesktopTypeColumn{Name: legacy.TextFromString(name)})
	}
	return &LinkDesktopTypeDataset{Tables: &LinkDesktopTypeTables{Values: []*LinkDesktopTypeTable{{
		Columns: columns, Rows: &LinkDesktopTypeRows{Values: rows},
	}}}}
}
