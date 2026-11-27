package frontend

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

func memberGuestbookAsset(w http.ResponseWriter, r *http.Request, path, mime string) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	data, err := memberGuestbookAssets.ReadFile(path)
	if err != nil {
		http.Error(w, "native guestbook asset unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func MemberGuestbookStylesheetHandler(w http.ResponseWriter, r *http.Request) {
	memberGuestbookAsset(w, r, "assets/member-guestbook.css", "text/css; charset=utf-8")
}
func MemberGuestbookScriptHandler(w http.ResponseWriter, r *http.Request) {
	memberGuestbookAsset(w, r, "assets/member-guestbook.js", "application/javascript; charset=utf-8")
}

// Neither registrar claims the independently owned guestbook page route.
func InstallMemberGuestbookAssets(mux *http.ServeMux) error {
	if mux == nil {
		return errors.New("native guestbook asset mux is missing")
	}
	paths := []string{MemberGuestbookStylesheetPath, MemberGuestbookScriptPath}
	for _, path := range paths {
		r, _ := http.NewRequest(http.MethodGet, path, nil)
		_, pattern := mux.Handler(r)
		if pattern != "" {
			return errors.New("native guestbook asset route is occupied")
		}
	}
	mux.HandleFunc(MemberGuestbookStylesheetPath, MemberGuestbookStylesheetHandler)
	mux.HandleFunc(MemberGuestbookScriptPath, MemberGuestbookScriptHandler)
	return nil
}

func RegisterMemberGuestbookAssets(engine *gin.Engine) error {
	if engine == nil {
		return errors.New("native guestbook asset engine is missing")
	}
	routes := []nativeRoute{{http.MethodGet, MemberGuestbookStylesheetPath, gin.WrapF(MemberGuestbookStylesheetHandler)}, {http.MethodGet, MemberGuestbookScriptPath, gin.WrapF(MemberGuestbookScriptHandler)}}
	if err := memberEditorPreflight(engine, routes); err != nil {
		return err
	}
	for _, route := range routes {
		engine.Handle(route.method, route.path, route.handler)
	}
	return nil
}
