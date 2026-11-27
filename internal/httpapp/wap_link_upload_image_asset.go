package httpapp

import (
	"errors"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

var nativeLinkUploadImagePath = regexp.MustCompile(`^/link/upload/[1-9][0-9]{0,18}/[1-9][0-9]{0,3}/(0[1-9]|1[0-2])/(0[1-9]|[12][0-9]|3[01])/(0|[1-9][0-9]{0,18})_([01][0-9]|2[0-3])[0-5][0-9][0-5][0-9][0-9]+\.(png|gif|jpe?g)$`)

// Serve only generated link image names from the writable site. A missing
// image is left to the existing immutable asset handler.
func ServeNativeWAPLinkUploadImage(w http.ResponseWriter, r *http.Request, site *os.Root) bool {
	if site == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) || !strings.HasPrefix(r.URL.Path, "/link/upload/") ||
		!nativeLinkUploadImagePath.MatchString(r.URL.Path) {
		return false
	}
	reject := func(err error) bool {
		if errors.Is(err, os.ErrNotExist) {
			return false
		}
		http.NotFound(w, r)
		return true
	}
	parts := strings.Split(r.URL.Path[1:], "/")
	dir := site
	for _, name := range parts[:len(parts)-1] {
		child, err := nativeWAPLinkPinDirectory(dir, name, false)
		if err != nil {
			return reject(err)
		}
		defer child.Close()
		dir = child
	}
	name := parts[len(parts)-1]
	info, err := dir.Lstat(name)
	if err != nil {
		return reject(err)
	}
	if !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return true
	}
	file, err := dir.Open(name)
	if err != nil {
		return reject(err)
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		http.NotFound(w, r)
		return true
	}
	var header [512]byte
	n, err := file.ReadAt(header[:], 0)
	mime := http.DetectContentType(header[:n])
	ext := name[strings.LastIndexByte(name, '.')+1:]
	if ext == "jpg" {
		ext = "jpeg"
	}
	if err != nil && !errors.Is(err, io.EOF) || mime != "image/"+ext {
		http.NotFound(w, r)
		return true
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, name, opened.ModTime(), file)
	return true
}
