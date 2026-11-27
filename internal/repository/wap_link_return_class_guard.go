package repository

import "strings"

// Return only reads classid/smallimg. Pin its current restored table without
// changing the older index-edit writer's default-value or row-format contract.
func linkReturnClassDDLProven(ddl string) bool {
	if wapIndexEditClassDDLProven(ddl) {
		return true
	}
	for name, kind := range map[string]string{
		"classname": "varchar(50)", "position": "varchar(50)", "smallimg": "longtext", "siteimg": "varchar(255)",
		"siterowremark": "longtext", "sitedowntip": "longtext", "adminusername": "varchar(200)", "introduce": "longtext",
		"password": "varchar(50)", "needMoney": "varchar(10)", "subMoney": "varchar(10)", "allowUser": "varchar(500)",
		"topicID": "varchar(50)", "bbsFace": "longtext", "bbsType": "longtext",
	} {
		prefix := "\n  `" + name + "` " + kind
		ddl = strings.Replace(ddl, prefix+" CHARACTER SET utf8mb4 COLLATE utf8mb4_bin", prefix+" COLLATE utf8mb4_bin", 1)
	}
	return wapIndexEditDDLHash(ddl) == "67737880AB60C2ABFC36FF806C5B21FB4AA42AE7B3FC9C9C9DB774978BBED261"
}
