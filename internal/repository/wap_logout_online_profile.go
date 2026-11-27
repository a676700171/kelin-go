package repository

// Scoped to the original Logout DELETE/NULL timeout commands. Defaults omitted
// by the online backup do not affect these statements; general inserts and
// financial commands must retain their independently qualified profiles.
func logoutCommandDDLProven(table string) func(string) bool {
	var original func(string) bool
	switch table {
	case "user":
		original = userVisitWriteDDLProven
	case "fcount":
		original = fcountVisitWriteDDLProven
	default:
		return nil
	}
	return func(ddl string) bool {
		return original(ddl) || onlineVisitDDLProven(table, ddl)
	}
}
