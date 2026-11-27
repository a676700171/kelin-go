package staticassets

import (
	"embed"
	"io/fs"
	"mime"
	"path"
	"strings"
)

// Embed only audited public assets, never the original reference tree.
//
//go:embed files
var files embed.FS

var byLowerPath = func() map[string]string {
	result := make(map[string]string)
	_ = fs.WalkDir(files, "files", func(name string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			public := strings.TrimPrefix(name, "files/")
			result[strings.ToLower("/"+public)] = name
		}
		return nil
	})
	return result
}()

// These are the audited encodings of the original files; ASCII-only files
// retain the compatible legacy GB2312 label. No response transcoding occurs.
var textCharsetByLowerPath = map[string]string{
	"/chinabank/alipay/images/layout.css":     "gb2312",
	"/chinabank_wap/alipay/images/layout.css": "gb2312",
	"/netcss/classtree.js":                    "gb2312",
	"/netcss/day.js":                          "utf-8",
	"/netcss/popshow.js":                      "gb2312",
	"/netcss/style.css":                       "gb2312",
	"/netcss/table.js":                        "gb2312",
	"/netcss/teamdtree.css":                   "windows-1252",
	"/netcss/tree.js":                         "windows-1252",
	"/netcss/treeweb.js":                      "windows-1252",
	"/netcss/webcss.css":                      "gb2312",
	"/netimages/edit/pop.css":                 "gb2312",
	"/wapstyle/images/css.css":                "utf-8",
	"/wapstyle/images/cssdesigner.css":        "utf-8",
	"/wapstyle/images/cssdesigner.js":         "gb2312",
	"/web/css/superfish.css":                  "gb2312",
	"/web/editpage/images/1edit.css":          "gb2312",
	"/web/editpage/images/dhtmledit.js":       "utf-8",
	"/web/editpage/images/edit.css":           "gb2312",
	"/web/editpage/images/editor.js":          "utf-8",
	"/web/editpage/images/pop.css":            "gb2312",
	"/web/editpage/images/post.js":            "utf-8",
	"/web/style/images/css.css":               "utf-8",
	"/web/style/images/cssdesigner.css":       "utf-8",
	"/web/style/images/cssdesigner.js":        "gb2312",
	"/webmodel/01/images/css.css":             "gb2312",
}

func Read(requestPath string) ([]byte, string, bool) {
	// The legacy IIS skin-only rule owns the old URL; compact CSS stays in Go.
	if strings.EqualFold(path.Clean(requestPath), "/Template/unified/kelin-compact.css") {
		requestPath = "/Template/unified/kelin-compat.css"
	}
	name, ok := byLowerPath[strings.ToLower(path.Clean(requestPath))]
	if !ok {
		return nil, "", false
	}
	data, err := files.ReadFile(name)
	if err != nil {
		return nil, "", false
	}
	contentType := mime.TypeByExtension(path.Ext(name))
	switch strings.ToLower(path.Ext(name)) {
	case ".css":
		contentType = "text/css"
	case ".js":
		contentType = "text/javascript"
	}
	if charset := textCharsetByLowerPath[strings.ToLower(strings.TrimPrefix(name, "files"))]; charset != "" {
		contentType += "; charset=" + charset
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return data, contentType, true
}
