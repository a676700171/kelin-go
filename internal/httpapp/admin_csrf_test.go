package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/repository"
)

func TestAdminUserManagementCSRFRejectsBeforeDatabase(t *testing.T) {
	for _, form := range []string{"", "csrf=wrong", "csrf=other&csrf=test-token"} {
		for _, path := range []string{"/Admin/UserManage.html", "/Admin/UserModify.html?UserID=72", "/Admin/admin_wapreg.html"} {
			t.Run(path+"/"+form, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				store, err := NewASPNETSessionStore(time.Hour, time.Now, func() (string, error) { return "aaaaaaaaaaaaaaaaaaaaaaaa", nil })
				if err != nil {
					t.Fatal(err)
				}
				session, _, err := store.Open(nil)
				if err != nil {
					t.Fatal(err)
				}
				for key, value := range map[string]string{"Cache:ManagerLvl": "01", "Cache:SiteId": "7", "Cache:UserID": "7", "AdminUserManagement:CSRF": "test-token", "AdminUserAdd:CSRF": "test-token"} {
					session.SetString(key, value)
				}
				flow := LegacyFlow{Sessions: store, Users: repository.Users{DB: db, Timeout: time.Second}}
				separator := "?"
				if strings.Contains(path, "?") {
					separator = "&"
				}
				r := httptest.NewRequest(http.MethodPost, path+separator+"csrf=test-token", strings.NewReader(form))
				r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				r.AddCookie(&http.Cookie{Name: ASPNETSessionCookieName, Value: session.ID()})
				var response Response
				switch path {
				case "/Admin/UserManage.html":
					response, err = flow.ServeAdminUserManage(context.Background(), r)
				case "/Admin/admin_wapreg.html":
					response, err = flow.ServeAdminWapReg(context.Background(), r)
				default:
					response, err = flow.ServeAdminUserModify(context.Background(), r)
				}
				if err != nil || response.Status != http.StatusForbidden {
					t.Fatalf("status=%d err=%v", response.Status, err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
