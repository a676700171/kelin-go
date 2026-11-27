package render

import _ "embed"

//go:embed assets/admin_mid.html
var adminMidHTML string

func AdminMid() string {
	return adminMidHTML
}
