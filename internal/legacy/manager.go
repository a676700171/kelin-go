package legacy

import "strings"

type ManagerContext struct {
	UserID, Role, ClassAdmin, Path string
}

// ManagerAllowed mirrors PageWap.CheckManagerLvl(string, string). Keep original
// role strings and class-admin precedence; do not substitute a new role hierarchy.
func (c ManagerContext) ManagerAllowed(allow string) bool {
	if c.UserID == "0" {
		return false
	}
	if strings.Contains("|"+c.ClassAdmin+"|", "|"+c.UserID+"|") {
		return true
	}
	switch allow {
	case "00":
		return c.Role == "00"
	case "01":
		return c.Role == "00" || c.Role == "01"
	case "03":
		return c.Role == "00" || c.Role == "01" || c.Role == "03"
	case "04":
		return c.Role == "00" || c.Role == "01" || c.Role == "03" ||
			(c.Role == "04" && strings.HasPrefix(strings.ToLower(c.Path), "/bbs/"))
	default:
		return false
	}
}
