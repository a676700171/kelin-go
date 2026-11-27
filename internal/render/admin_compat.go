package render

import "strings"

// The supplied archive has no /images directory. Preserve legacy assets and
// replace only these missing decorative backgrounds with CSS equivalents.
func adminCompatible(body string) string {
	return strings.Replace(body, "</head>", `<style>
td.column { background-image: linear-gradient(#f7fbff, #c8e4f9); }
td.h1a { background-image: linear-gradient(#f3f7fc, #d6e6f5); }
td.h1 { background-image: linear-gradient(#647ec2, #4455aa); }
td.fh1 { background-image: linear-gradient(#ffffff, #eef6fc); }
</style></head>`, 1)
}
