package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPUserVisitDALPending = errors.New("original user visit DAL dependency is pending")

// The caller supplies the original DAL's saved connection, not current config.
// Parameter Values remain CLR strings/null. Provider coercion, Open, command
// setup/cleanup and DATEDIFF SQL boundaries belong to the execution adapter.
type WAPUserVisitDALSteps struct {
	Connection     func() (any, error)
	NewParameter   func(legacy.Text, int32) (any, error)
	SetValue       func(any, legacy.Text) error
	SQLText        func(legacy.Text) (legacy.Text, error)
	ExecuteDataset func(any, int32, legacy.Text, []any) (any, error)
	ExecuteQuery   func(any, legacy.Text) (int32, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
	Row            func(any, int32) (any, error)
	Cell           func(any, legacy.Text) (any, error)
	ToString       func(any) (legacy.Text, error)
	ParseInt64     func(legacy.Text) (int64, error)
}

type wapUserVisitDALRun struct{ p WAPUserVisitDALSteps }
type wapUserVisitDALFailure struct{ err error }

func (r wapUserVisitDALRun) check(err error) {
	if err != nil {
		panic(wapUserVisitDALFailure{err})
	}
}

func (r wapUserVisitDALRun) require(ok bool, name string) {
	if !ok {
		r.check(fmt.Errorf("%w: %s", ErrWAPUserVisitDALPending, name))
	}
}

func wapUserVisitDALRecover(err *error) {
	if value := recover(); value != nil {
		if failure, ok := value.(wapUserVisitDALFailure); ok {
			*err = failure.err
		} else {
			panic(value)
		}
	}
}

func (r wapUserVisitDALRun) reference(value any) {
	if wapNullModelReference(value) {
		r.check(legacy.ErrCLRNullString)
	}
}

func (r wapUserVisitDALRun) dataset(sql string, names []string, types []int32, values []legacy.Text) any {
	parameters := make([]any, len(names))
	// The original array initializer constructs every parameter before setters.
	for i, name := range names {
		r.require(r.p.NewParameter != nil, "SqlParameter constructor")
		parameter, err := r.p.NewParameter(legacy.TextFromString(name), types[i])
		r.check(err)
		parameters[i] = parameter
	}
	for i, parameter := range parameters {
		r.reference(parameter)
		r.require(r.p.SetValue != nil, "SqlParameter.Value")
		r.check(r.p.SetValue(parameter, values[i]))
	}
	r.require(r.p.Connection != nil, "saved user_DAL.b")
	connection, err := r.p.Connection()
	r.check(err)
	r.require(r.p.SQLText != nil, "StringBuilder.ToString")
	text, err := r.p.SQLText(legacy.TextFromString(sql))
	r.check(err)
	r.require(r.p.ExecuteDataset != nil, "DbHelperSQL.ExecuteDataset")
	data, err := r.p.ExecuteDataset(connection, 1, text, parameters)
	r.check(err)
	return data
}

func (r wapUserVisitDALRun) rows(data any) any {
	r.reference(data)
	r.require(r.p.Tables != nil, "DataSet.Tables")
	tables, err := r.p.Tables(data)
	r.check(err)
	r.reference(tables)
	r.require(r.p.Table != nil, "DataTableCollection[0]")
	table, err := r.p.Table(tables, 0)
	r.check(err)
	r.reference(table)
	r.require(r.p.Rows != nil, "DataTable.Rows")
	rows, err := r.p.Rows(table)
	r.check(err)
	return rows
}

func (r wapUserVisitDALRun) count(rows any) int32 {
	r.reference(rows)
	r.require(r.p.Count != nil, "DataRowCollection.Count")
	count, err := r.p.Count(rows)
	r.check(err)
	return count
}

// IsLoginWAPUserDAL has no null dataset/table-count guard and reads no row/cell.
func IsLoginWAPUserDAL(site, user, ip legacy.Text, p WAPUserVisitDALSteps) (result bool, err error) {
	defer wapUserVisitDALRecover(&err)
	r := wapUserVisitDALRun{p}
	data := r.dataset("select  top 1 fid  from fcount where fip=@ip and fuserid=@siteid and userid=@userid",
		[]string{"@ip", "@siteid", "@userid"}, []int32{12, 0, 0}, []legacy.Text{ip, site, user})
	return r.count(r.rows(data)) > 0, nil
}

// UserActionTimeWAPUserDAL compares UTF16/null exactly; only n and ss query.
// The positive-count path repeats Tables[0].Rows before reading column n.
func UserActionTimeWAPUserDAL(site, user, ip, unit legacy.Text, p WAPUserVisitDALSteps) (result int64, err error) {
	defer wapUserVisitDALRecover(&err)
	r := wapUserVisitDALRun{p}
	var data any
	if textEqual(unit, "n") {
		data = r.dataset("select DATEDIFF(n,lastLogintime,GETDATE()) as n  from [user] where siteid=@siteid and userid=@userid",
			[]string{"@siteid", "@userid"}, []int32{0, 0}, []legacy.Text{site, user})
	} else if textEqual(unit, "ss") {
		data = r.dataset("select top 1 DATEDIFF(ss,ftime,GETDATE()) as n  from [fcount] where fip=@fip and fuserid=@siteid and userid=@userid",
			[]string{"@siteid", "@userid", "@fip"}, []int32{0, 0, 12}, []legacy.Text{site, user, ip})
	} else {
		return 0, nil
	}
	if r.count(r.rows(data)) <= 0 {
		return 0, nil
	}
	rows := r.rows(data)
	r.reference(rows)
	r.require(p.Row != nil, "DataRowCollection[0]")
	row, e := p.Row(rows, 0)
	r.check(e)
	r.reference(row)
	r.require(p.Cell != nil, "DataRow[n]")
	cell, e := p.Cell(row, legacy.TextFromString("n"))
	r.check(e)
	r.reference(cell)
	r.require(p.ToString != nil, "Object.ToString")
	text, e := p.ToString(cell)
	r.check(e)
	// Null ToString is passed to Int64.Parse; DBNull instead yields empty text.
	r.require(p.ParseInt64 != nil, "Int64.Parse CurrentCulture")
	result, e = p.ParseInt64(text)
	r.check(e)
	return result, nil
}

// UpdateSQLWAPUserDAL retains ExecuteQuery's Int32 -> Int64 conversion, not bool.
// ExecuteQuery's SqlCommand uses its Framework default timeout of 30, not 120.
func UpdateSQLWAPUserDAL(sql legacy.Text, p WAPUserVisitDALSteps) (result int64, err error) {
	defer wapUserVisitDALRecover(&err)
	r := wapUserVisitDALRun{p}
	r.require(p.Connection != nil, "saved user_DAL.b")
	connection, e := p.Connection()
	r.check(e)
	r.require(p.ExecuteQuery != nil, "DbHelperSQL.ExecuteQuery")
	count, e := p.ExecuteQuery(connection, sql)
	r.check(e)
	return int64(count), nil
}
