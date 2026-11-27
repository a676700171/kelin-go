package httpapp

import (
	"bytes"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

func TestNativeApplicationLogsPageFailureWithoutPrivateContent(t *testing.T) {
	for _, test := range []struct {
		name, stage string
		failure     error
	}{
		{"source", "profile", &NativeMemberLoginError{Stage: "native page admission", Cause: nativeMemberPageSourceFailure("profile", &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}, nil)}},
		{"homepage", "complete display definition", &NativeHomepageError{Stage: "complete display definition", Cause: &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}}},
		{"login", "submission", &NativeMemberLoginError{Stage: "submission", Cause: &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}}},
		{"visit", "Count daily save", &NativeHomepageError{Stage: "homepage Visit", Cause: &NativeMemberVisitError{Stage: "Count daily save", Cause: &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}}}},
		{"joined-count", "Count daily read", &NativeHomepageError{Stage: "homepage Visit", Cause: &NativeMemberVisitError{Stage: "daily and detail Count", Cause: errors.Join(ErrNativeMemberVisitUnconfirmed, &NativeMemberVisitError{Stage: "Count daily read", Cause: &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate}})}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var logs bytes.Buffer
			original := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(original) })
			r, err := NativeApplication(nativeApplicationRegistrar(func(r *gin.Engine) error {
				r.GET("/test.html", func(c *gin.Context) {
					_ = c.Error(test.failure)
					c.Data(http.StatusServiceUnavailable, "text/plain; charset=utf-8", []byte("FUNCTION_UNAVAILABLE\n"))
					c.Abort()
				})
				return nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/test.html?sid="+failureDiagnosticPrivate, nil))
			if w.Code != http.StatusServiceUnavailable || w.Body.String() != "FUNCTION_UNAVAILABLE\n" {
				t.Fatal("diagnostics changed the native failure response")
			}
			entry := failureDiagnosticReadLog(t, logs.Bytes())
			if entry["route"] != "/test.html" || entry["stage"] != test.stage || entry["mysql_number"] != float64(1146) {
				t.Fatal("native failure stage was not recorded")
			}
		})
	}
}

type nativeApplicationRegistrar func(*gin.Engine) error

func (f nativeApplicationRegistrar) RegisterNativeRoutes(r *gin.Engine) error { return f(r) }

func TestNativeApplicationDoesNotRequireHistoricalLoginFlow(t *testing.T) {
	r, err := NativeApplication(nativeApplicationRegistrar(func(r *gin.Engine) error {
		r.GET("/test.html", func(c *gin.Context) { c.String(200, "native") })
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path   string
		status int
	}{{"/test.html", 200}, {"/waplogout.aspx", 404}, {"/waplogout.html", 404}, {"/test.html/", 404}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if w.Code != tc.status || w.Header().Get("Location") != "" {
			t.Fatalf("missing module silently fell back: %s %d", tc.path, w.Code)
		}
	}
}

func TestNativeApplicationRejectsIncompleteAndASPXRegistrars(t *testing.T) {
	for _, registrars := range [][]NativeRouteRegistrar{
		nil,
		{nil},
		{nativeApplicationRegistrar(nil)},
		{nativeApplicationRegistrar(func(*gin.Engine) error { return errors.New("unavailable provider") })},
		{nativeApplicationRegistrar(func(*gin.Engine) error { panic("broken registration") })},
		{nativeApplicationRegistrar(func(r *gin.Engine) error { r.GET("/old.ASPX", func(*gin.Context) {}); return nil })},
	} {
		if r, err := NativeApplication(registrars...); err == nil || r != nil {
			t.Fatal("incomplete/ASPX registration produced an application")
		}
	}
}

func TestNativeApplicationRejectsDuplicateRoutesAcrossModules(t *testing.T) {
	registrar := nativeApplicationRegistrar(func(r *gin.Engine) error {
		r.GET("/test.html", func(*gin.Context) {})
		return nil
	})
	if r, err := NativeApplication(registrar, registrar); err == nil || r != nil {
		t.Fatal("duplicate route produced a partially assembled application")
	}
}
