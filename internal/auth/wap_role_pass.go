package auth

import (
	"errors"
	"fmt"

	"kelin-go/internal/legacy"
)

var ErrWAPRolePassPending = errors.New("original isUserRightPASS reached dependency is missing")

type WAPRolePassSteps struct {
	Connection     func() (any, error)
	ExecuteDataset func(any, int32, legacy.Text) (any, error)
	Tables         func(any) (any, error)
	Table          func(any, int32) (any, error)
	Rows           func(any) (any, error)
	Count          func(any) (int32, error)
}

func wapRolePassPending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPRolePassPending, stage)
}

// IsWAPUserRightPASS preserves the complete original helper's short circuits,
// raw UTF16 SQL and saved connection read. It does not initialize WapTool or
// inspect dataset cells; only the first table's Rows.Count decides permission.
func IsWAPUserRightPASS(userID, classID legacy.Text, p WAPRolePassSteps) (bool, error) {
	if textEqual(classID, "") || textEqual(classID, "0") {
		return true, nil
	}
	if textEqual(userID, "") || textEqual(userID, "0") {
		return false, nil
	}
	source := concatWAPGateText(legacy.TextFromString("SELECT top 1 a.* FROM sys_role_class a WHERE a.role_id IN  (SELECT b.role_id from sys_user_role b WHERE b.user_id = "), userID, legacy.TextFromString(") and a.classid="), classID)
	if p.Connection == nil {
		return false, wapRolePassPending("_ConnStr")
	}
	connection, err := p.Connection()
	if err != nil {
		return false, err
	}
	if p.ExecuteDataset == nil {
		return false, wapRolePassPending("ExecuteDataset")
	}
	data, err := p.ExecuteDataset(connection, 1, source)
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, nil
	}
	if p.Tables == nil {
		return false, wapRolePassPending("DataSet.Tables")
	}
	tables, err := p.Tables(data)
	if err != nil {
		return false, err
	}
	if p.Table == nil {
		return false, wapRolePassPending("DataTableCollection[0]")
	}
	table, err := p.Table(tables, 0)
	if err != nil {
		return false, err
	}
	if p.Rows == nil {
		return false, wapRolePassPending("DataTable.Rows")
	}
	rows, err := p.Rows(table)
	if err != nil {
		return false, err
	}
	if p.Count == nil {
		return false, wapRolePassPending("DataRowCollection.Count")
	}
	count, err := p.Count(rows)
	return count > 0 && err == nil, err
}
