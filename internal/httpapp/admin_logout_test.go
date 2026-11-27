package httpapp

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestAdminLogoutClearsOriginalFieldsOnlyOnGET(t *testing.T) {
	store, err := NewASPNETSessionStore(20*time.Minute, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
	if err != nil {
		t.Fatal(err)
	}
	session, _, err := store.Open(nil)
	if err != nil {
		t.Fatal(err)
	}
	keys := []string{"UserName", "NickName", "ManagerLvl", "UserID", "SiteId", "SiteSpace", "MySpace", "IsCheck", "ChangedSiteID"}
	for _, key := range keys {
		session.SetString("Cache:"+key, "value")
	}
	session.SetString("Cache:SID", "original-token")
	router := Router(LegacyFlow{Sessions: store}, PendingAuthenticator{})
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		r := httptest.NewRequest(method, "/Admin/Logout.html", nil)
		r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if method == http.MethodPost && w.Code != 200 || method == http.MethodGet && (w.Code != 302 || w.Header().Get("Location") != "/") {
			t.Fatalf("logout %s status=%d location=%s", method, w.Code, w.Header().Get("Location"))
		}
		for _, key := range keys {
			value, _ := session.GetText("Cache:" + key)
			if method == http.MethodPost && value.String() != "value" || method == http.MethodGet && value != nil {
				t.Fatal("wrong logout session state", method, key)
			}
		}
		if value, _ := session.GetString("Cache:SID"); value != "original-token" {
			t.Fatal("logout unexpectedly cleared original SID")
		}
	}
}
