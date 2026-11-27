package legacy

import "strings"

// WapTool.Browser keeps only the first 50 UTF-16 units; it is not a modern UA
// parser. Osystem's NT match is case-sensitive and must be after position zero.
func VisitAgent(ua string) (string, string) {
	units := TextFromString(ua)
	browser := units[:min(50, len(units))].String()
	if ua == "" {
		browser = "Mobile Visit"
	}
	system := units[:min(50, len(units))].String()
	if strings.Index(ua, "NT") > 0 {
		system = "Windows XP/2000/NT..."
	}
	return browser, system
}
