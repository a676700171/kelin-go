package httpapp

import (
	"math"
	"slices"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// This owner binds the existing three-column DAL table, not projected list
// items. General DataSet managers, relations, row versions, filter/sort,
// AddNew, dynamic schemas and concurrent table mutation remain host domains.
type linkDesktopTypeDataSourceOwner struct {
	Views     map[*auth.LinkDesktopTypeTable]*linkDesktopTypeDataView
	RowTables map[*auth.WAPCounterRow]*auth.LinkDesktopTypeTable

	FormatValue     func(legacy.Text, any) (legacy.Text, error)
	MissingProperty func(legacy.Text, legacy.Text) (exception error, failure error)
}

type linkDesktopTypeDataView struct {
	Owner      *linkDesktopTypeDataSourceOwner
	Table      *auth.LinkDesktopTypeTable
	Rows       *auth.LinkDesktopTypeRows
	RowViews   map[*auth.WAPCounterRow]*linkDesktopTypeDataRowView
	Properties *linkDesktopTypePropertyDescriptors
}

type linkDesktopTypeDataRowView struct {
	View *linkDesktopTypeDataView
	Row  *auth.WAPCounterRow
}

type linkDesktopTypeColumnDescriptor struct {
	Column *auth.LinkDesktopTypeColumn
	Name   legacy.Text
	Key    string
}

type linkDesktopTypePropertyDescriptors struct {
	Columns *auth.LinkDesktopTypeColumns
	Values  []*linkDesktopTypeColumnDescriptor
	Found   map[string]*linkDesktopTypeColumnDescriptor
}

// The DAL's per-cell markers represent the original DBNull.Value singleton.
// Use a non-zero-sized object so identity comparison is unambiguous in Go.
type linkDesktopTypeDBNull struct{ Identity byte }

var linkDesktopTypeDBNullValue = &linkDesktopTypeDBNull{}

func newLinkDesktopTypeDataSourceOwner() *linkDesktopTypeDataSourceOwner {
	return &linkDesktopTypeDataSourceOwner{
		Views:     make(map[*auth.LinkDesktopTypeTable]*linkDesktopTypeDataView),
		RowTables: make(map[*auth.WAPCounterRow]*auth.LinkDesktopTypeTable),
	}
}

func (o *linkDesktopTypeDataSourceOwner) validate(source any) error {
	if o == nil {
		return linkDesktopStateObjectPending("typed data-source owner")
	}
	if linkDesktopControlStateNull(source) {
		return nil
	}
	switch value := source.(type) {
	case *auth.LinkDesktopTypeTable:
		// ValidateDataSource checks IListSource, without calling GetList yet.
		return nil
	case *linkDesktopTypeDataView:
		return o.ownsView(value)
	default:
		return linkDesktopStateObjectPending("ValidateDataSource other IListSource/IEnumerable/IDataSource and localized invalid-source error")
	}
}

func (o *linkDesktopTypeDataSourceOwner) ownsView(view *linkDesktopTypeDataView) error {
	if o == nil || view == nil || view.Owner != o || view.Table == nil || o.Views[view.Table] != view {
		return linkDesktopStateObjectPending("actual DataView/table owner identity")
	}
	return nil
}

func (o *linkDesktopTypeDataSourceOwner) defaultView(table *auth.LinkDesktopTypeTable) (*linkDesktopTypeDataView, error) {
	if o == nil || o.Views == nil || o.RowTables == nil {
		return nil, linkDesktopStateObjectPending("typed data-source owner caches")
	}
	if table == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "DataTable.get_DefaultView")
	}
	if view := o.Views[table]; view != nil {
		return view, o.ownsView(view)
	}
	if table.Rows == nil {
		return nil, linkDesktopStateObjectPending("actual DataTable.Rows collection")
	}
	view := &linkDesktopTypeDataView{
		Owner: o, Table: table, Rows: table.Rows,
		RowViews: make(map[*auth.WAPCounterRow]*linkDesktopTypeDataRowView),
	}
	if err := view.refreshRows(); err != nil {
		return nil, err
	}
	o.Views[table] = view
	return view, nil
}

func (o *linkDesktopTypeDataSourceOwner) resolve(source any, member legacy.Text) (any, error) {
	if o == nil {
		return nil, linkDesktopStateObjectPending("typed data-source owner")
	}
	if linkDesktopControlStateNull(source) {
		return nil, nil
	}
	switch value := source.(type) {
	case *auth.LinkDesktopTypeTable:
		// IListSource.GetList -> DefaultView; ContainsListCollection is false.
		// The member is therefore ignored, including null and nonempty names.
		return o.defaultView(value)
	case *linkDesktopTypeDataView:
		return value, o.ownsView(value)
	default:
		return nil, linkDesktopStateObjectPending("DataSourceHelper.GetResolvedDataSource other source identity")
	}
}

func (o *linkDesktopTypeDataSourceOwner) asCollection(value any) (bool, error) {
	if o == nil {
		return false, linkDesktopStateObjectPending("typed data-source owner")
	}
	if linkDesktopControlStateNull(value) {
		return false, nil
	}
	switch source := value.(type) {
	case *linkDesktopTypeDataView:
		if err := o.ownsView(source); err != nil {
			return false, err
		}
		return true, nil
	case *auth.LinkDesktopTypeTable:
		// A DataTable is IListSource, not itself ICollection/IEnumerable.
		return false, nil
	default:
		return false, linkDesktopStateObjectPending("other source ICollection cast")
	}
}

// The typed DAL has only current, attached rows. Keep row-view identities for
// retained rows when observing that live collection; never clone cell values.
// Raw edits cannot express intermediate DataRow events or version transitions.
func (view *linkDesktopTypeDataView) refreshRows() error {
	if view == nil || view.Owner == nil || view.Table == nil || view.RowViews == nil || view.Owner.RowTables == nil {
		return linkDesktopStateObjectPending("actual DataView row-view cache")
	}
	if view.Rows == nil || view.Table.Rows != view.Rows {
		return linkDesktopStateObjectPending("DataTable immutable Rows collection identity")
	}
	if len(view.Rows.Values) > math.MaxInt32 {
		return linkDesktopStateObjectPending("DataView CLR row-view cache capacity")
	}
	current := make(map[*auth.WAPCounterRow]*linkDesktopTypeDataRowView, len(view.Rows.Values))
	for _, row := range view.Rows.Values {
		if row == nil || current[row] != nil {
			return linkDesktopStateObjectPending("typed DataTable null/duplicate row identity")
		}
		if table := view.Owner.RowTables[row]; table != nil && table != view.Table {
			return linkDesktopStateObjectPending("DataRow cannot belong to another DataTable")
		}
		rowView := view.RowViews[row]
		if rowView == nil {
			rowView = &linkDesktopTypeDataRowView{View: view, Row: row}
		}
		current[row] = rowView
	}
	for row := range current {
		view.Owner.RowTables[row] = view.Table
	}
	view.RowViews = current
	return nil
}

func (o *linkDesktopTypeDataSourceOwner) count(value any) (int32, error) {
	if linkDesktopControlStateNull(value) {
		return 0, linkDesktopStateFailure("NullReferenceException", "ICollection.get_Count")
	}
	view, ok := value.(*linkDesktopTypeDataView)
	if !ok {
		return 0, linkDesktopStateObjectPending("actual DataView ICollection.Count")
	}
	if err := o.ownsView(view); err != nil {
		return 0, err
	}
	if err := view.refreshRows(); err != nil {
		return 0, err
	}
	return int32(len(view.RowViews)), nil
}

func (o *linkDesktopTypeDataSourceOwner) enumerator(value any) (*linkDesktopDispatchEnumerator, error) {
	if _, err := o.count(value); err != nil {
		return nil, err
	}
	view := value.(*linkDesktopTypeDataView)
	// DataView.GetEnumerator creates a DataRowView[] and uses Array.GetEnumerator.
	// Only its references are snapshotted; this is not ArrayList's live iterator.
	values := make([]any, len(view.RowViews))
	for i, row := range view.Rows.Values {
		values[i] = view.RowViews[row]
	}
	return linkDesktopListSZEnumerator(values), nil
}

func (view *linkDesktopTypeDataView) properties() (*linkDesktopTypePropertyDescriptors, error) {
	if view.Table.Columns == nil {
		return nil, linkDesktopStateObjectPending("actual DataTable.Columns collection")
	}
	columns := view.Table.Columns
	expected := [...]string{"classid", "classname", "link"}
	if len(columns.Values) != len(expected) {
		return nil, linkDesktopStateObjectPending("typed DataTable three-column schema/relations")
	}
	for i, name := range expected {
		column := columns.Values[i]
		if column == nil || !slices.Equal(column.Name, legacy.TextFromString(name)) {
			return nil, linkDesktopStateObjectPending("typed DataColumn identity/name/order")
		}
	}
	if properties := view.Properties; properties != nil {
		if properties.Columns != columns || len(properties.Values) != len(columns.Values) {
			return nil, linkDesktopStateObjectPending("DataTable dynamic schema invalidation")
		}
		for i, descriptor := range properties.Values {
			if descriptor.Column != columns.Values[i] || !slices.Equal(descriptor.Name, descriptor.Column.Name) {
				return nil, linkDesktopStateObjectPending("DataColumn descriptor schema identity")
			}
		}
		return properties, nil
	}
	properties := &linkDesktopTypePropertyDescriptors{
		Columns: columns, Found: make(map[string]*linkDesktopTypeColumnDescriptor),
	}
	for i, column := range columns.Values {
		properties.Values = append(properties.Values, &linkDesktopTypeColumnDescriptor{
			Column: column, Name: slices.Clone(column.Name), Key: expected[i],
		})
	}
	view.Properties = properties
	return properties, nil
}

func (properties *linkDesktopTypePropertyDescriptors) find(name legacy.Text) (*linkDesktopTypeColumnDescriptor, error) {
	// Saved System.dll token06000982 uses OrdinalIgnoreCase. Only ASCII is
	// implemented here; Go Unicode EqualFold is not a CLR/NLS substitute.
	key := make([]byte, len(name))
	for i, unit := range name {
		if unit > 0x7f {
			return nil, linkDesktopStateObjectPending("PropertyDescriptorCollection.Find non-ASCII OrdinalIgnoreCase/HybridDictionary")
		}
		if unit >= 'A' && unit <= 'Z' {
			unit += 'a' - 'A'
		}
		key[i] = byte(unit)
	}
	lookup := string(key)
	if descriptor := properties.Found[lookup]; descriptor != nil {
		return descriptor, nil
	}
	for _, descriptor := range properties.Values {
		if descriptor.Key == lookup {
			properties.Found[lookup] = descriptor
			return descriptor, nil
		}
	}
	return nil, nil
}

func linkDesktopTypeCell(value any) any {
	if linkDesktopControlStateNull(value) {
		return nil
	}
	switch cell := value.(type) {
	case *auth.WAPCountDBNull:
		return linkDesktopTypeDBNullValue
	case *auth.WAPCountString:
		// The wrapper is the DAL representation of the actual CLR String.
		return cell.Value
	default:
		return value
	}
}

func (descriptor *linkDesktopTypeColumnDescriptor) getValue(row *linkDesktopTypeDataRowView) (any, error) {
	if row == nil {
		return nil, linkDesktopStateFailure("NullReferenceException", "DataRowView.GetColumnValue")
	}
	if row.View == nil || row.Row == nil || descriptor == nil || descriptor.Column == nil {
		return nil, linkDesktopStateObjectPending("actual DataColumnPropertyDescriptor/DataRowView")
	}
	if err := row.View.refreshRows(); err != nil {
		return nil, err
	}
	if row.View.RowViews[row.Row] != row {
		return nil, linkDesktopStateObjectPending("removed/reinserted snapshot DataRowView RowVersionDefault")
	}
	value, found := row.Row.Cells[descriptor.Key]
	if !found {
		return nil, linkDesktopStateObjectPending("typed DataRow missing schema cell")
	}
	return linkDesktopTypeCell(value), nil
}

func (o *linkDesktopTypeDataSourceOwner) propertyText(row any, name, format legacy.Text) (legacy.Text, error) {
	// DataBinder.GetPropertyValue tests container before propName, then uses
	// ICustomTypeDescriptor.GetProperties -> Find(true) -> descriptor.GetValue.
	if linkDesktopControlStateNull(row) {
		return nil, linkDesktopStateFailure("ArgumentNullException", "container")
	}
	if len(name) == 0 {
		return nil, linkDesktopStateFailure("ArgumentNullException", "propName")
	}
	rowView, ok := row.(*linkDesktopTypeDataRowView)
	if !ok {
		return nil, linkDesktopStateObjectPending("DataBinder TypeDescriptor for other row types")
	}
	if err := o.ownsView(rowView.View); err != nil {
		return nil, err
	}
	properties, err := rowView.View.properties()
	if err != nil {
		return nil, err
	}
	descriptor, err := properties.find(name)
	if err != nil {
		return nil, err
	}
	if descriptor == nil {
		if o.MissingProperty == nil {
			return nil, linkDesktopStateObjectPending("DataBinder_Prop_Not_Found localized SR.GetString/HttpException")
		}
		exception, failure := o.MissingProperty(legacy.TextFromString("System.Data.DataRowView"), name)
		if failure != nil {
			return nil, failure
		}
		if exception == nil {
			return nil, linkDesktopStateObjectPending("DataBinder missing-property exception returned null")
		}
		return nil, exception
	}
	value, err := descriptor.getValue(rowView)
	if err != nil {
		return nil, err
	}
	if linkDesktopControlStateNull(value) || value == linkDesktopTypeDBNullValue {
		return legacy.Text{}, nil
	}
	if len(format) == 0 {
		return o.toText(value)
	}
	if o.FormatValue == nil {
		return nil, linkDesktopStateObjectPending("DataBinder String.Format CurrentCulture")
	}
	return o.FormatValue(format, value)
}

func (o *linkDesktopTypeDataSourceOwner) toText(value any) (legacy.Text, error) {
	value = linkDesktopTypeCell(value)
	if linkDesktopControlStateNull(value) {
		return nil, linkDesktopStateFailure("NullReferenceException", "Object.ToString")
	}
	switch item := value.(type) {
	case legacy.Text:
		return item, nil
	case *auth.WAPCountInt64:
		return legacy.FormatCLRMembershipInt64ZhCN(item.Value)
	case *linkDesktopTypeDBNull:
		if item != linkDesktopTypeDBNullValue {
			return nil, linkDesktopStateObjectPending("DBNull.Value singleton identity")
		}
		return legacy.Text{}, nil
	case *linkDesktopTypeDataRowView:
		if err := o.ownsView(item.View); err != nil {
			return nil, err
		}
		return legacy.TextFromString("System.Data.DataRowView"), nil
	default:
		return nil, linkDesktopStateObjectPending("DataBinder Object.ToString other CLR type/culture")
	}
}
