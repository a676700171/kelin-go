package httpapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

const failureDiagnosticPrivate = "PRIVATE_DIAGNOSTIC_SENTINEL_password_sid_sql"

type failureDiagnosticFlow struct {
	page func(*gin.Context) error
	err  error
}

func (f failureDiagnosticFlow) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{Status: http.StatusAccepted, Body: []byte(failureDiagnosticPrivate)}, f.err
}

func (f failureDiagnosticFlow) ServeHomepagePreview(context.Context, *http.Request) (Response, error) {
	return Response{Status: http.StatusAccepted, Body: []byte(failureDiagnosticPrivate)}, f.err
}

func (f failureDiagnosticFlow) ServeWAPLogin(c *gin.Context) error    { return f.page(c) }
func (f failureDiagnosticFlow) ServeWAPHomepage(c *gin.Context) error { return f.page(c) }
func (f failureDiagnosticFlow) ServeWAPBookList(c *gin.Context) error { return f.page(c) }
func (f failureDiagnosticFlow) ServeWAPBookAdd(c *gin.Context) error  { return f.page(c) }
func (f failureDiagnosticFlow) ServeWAPMyFile(c *gin.Context) error   { return f.page(c) }

type failureDiagnosticPreviewFlow struct {
	PendingLoginFlow
	err error
}

func (f failureDiagnosticPreviewFlow) ServeHomepagePreview(context.Context, *http.Request) (Response, error) {
	return Response{Status: http.StatusAccepted, Body: []byte(failureDiagnosticPrivate)}, f.err
}

func failureDiagnosticRequest(path string) *http.Request {
	method := http.MethodPost
	if path == "/" || path == "/index.aspx" || path == "/web/index.aspx" {
		method = http.MethodGet
	}
	r := httptest.NewRequest(method, path+"?sid="+failureDiagnosticPrivate, strings.NewReader("username="+failureDiagnosticPrivate+"&password="+failureDiagnosticPrivate))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Cookie", "ASP.NET_SessionId="+failureDiagnosticPrivate)
	r.RemoteAddr = "192.0.2.18:9137"
	return r
}

func failureDiagnosticPrefix(c *gin.Context) {
	c.Header("X-Original-Private", failureDiagnosticPrivate)
	c.Data(http.StatusAccepted, "text/plain; charset=utf-8", []byte("original partial response\n"))
}

func failureDiagnosticBaseline(path string, partial, panicked bool) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = failureDiagnosticRequest(path)
	if partial {
		failureDiagnosticPrefix(c)
	}
	if panicked {
		c.AbortWithStatus(http.StatusInternalServerError)
	} else if !partial {
		unavailable(c)
	} else {
		c.Abort()
	}
	return w
}

func failureDiagnosticReadLog(t *testing.T, data []byte) map[string]any {
	t.Helper()
	if strings.Contains(string(data), failureDiagnosticPrivate) || strings.Contains(string(data), "192.0.2.18") {
		t.Fatal("private request/error/panic content reached diagnostics")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	var entry map[string]any
	if err := decoder.Decode(&entry); err != nil {
		t.Fatal("missing structured diagnostic", err)
	}
	var extra map[string]any
	if err := decoder.Decode(&extra); err != io.EOF {
		t.Fatal("unexpected additional diagnostic", err)
	}
	allowed := map[string]bool{"time": true, "level": true, "msg": true, "route": true, "stage": true, "failure_kind": true, "failure_type": true, "response_written": true, "http_status": true, "mysql_number": true}
	for key := range entry {
		if !allowed[key] {
			t.Fatalf("unapproved diagnostic field %q", key)
		}
	}
	return entry
}

func failureDiagnosticAssertResponse(t *testing.T, actual, original *httptest.ResponseRecorder) {
	t.Helper()
	if actual.Code != original.Code || !bytes.Equal(actual.Body.Bytes(), original.Body.Bytes()) || !reflect.DeepEqual(actual.Header(), original.Header()) {
		t.Fatalf("diagnostics changed original response: actual=%d/%q/%v original=%d/%q/%v", actual.Code, actual.Body.Bytes(), actual.Header(), original.Code, original.Body.Bytes(), original.Header())
	}
}

func TestLegacyRequestFailureDiagnosticsPrivateAndResponse(t *testing.T) {
	cases := []struct {
		path, route, stage string
		composed           bool
		previewOnly        bool
	}{
		{"/", "/wapindex.aspx", "serve", true, false},
		{"/index.aspx", "/wapindex.aspx", "serve", true, false},
		{"/web/index.aspx", "/wapindex.aspx", "serve", true, false},
		{"/wapindex.aspx", "/wapindex.aspx", "serve", true, false},
		{"/", "/web/index.aspx", "preview", false, true},
		{"/index.aspx", "/web/index.aspx", "preview", false, true},
		{"/web/index.aspx", "/web/index.aspx", "preview", false, true},
		{"/wapindex.aspx", "/web/index.aspx", "preview", false, true},
		{"/admin/login.aspx", "/admin/login.aspx", "serve", false, false},
		{"/waplogin.aspx", "/waplogin.aspx", "serve", true, false},
		{"/bbs/book_list.aspx", "/bbs/book_list.aspx", "serve", true, false},
		{"/bbs/book_view_add.aspx", "/bbs/book_view_add.aspx", "serve", true, false},
		{"/myfile.aspx", "/myfile.aspx", "serve", true, false},
	}
	for _, test := range cases {
		for _, partial := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/preview-only=%t/partial=%t", test.path, test.previewOnly, partial), func(t *testing.T) {
				var logs bytes.Buffer
				originalLogger := slog.Default()
				slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
				t.Cleanup(func() { slog.SetDefault(originalLogger) })
				failure := fmt.Errorf("%s: %w", failureDiagnosticPrivate, &mysql.MySQLError{Number: 1146, Message: failureDiagnosticPrivate})
				flow := failureDiagnosticFlow{err: failure, page: func(c *gin.Context) error {
					if partial {
						failureDiagnosticPrefix(c)
					}
					return failure
				}}
				var dispatch LoginFlow = flow
				if test.previewOnly {
					dispatch = failureDiagnosticPreviewFlow{err: failure}
				}
				request := failureDiagnosticRequest(test.path)
				if test.previewOnly {
					request.Method = http.MethodGet
				}
				actual := httptest.NewRecorder()
				Router(dispatch, PendingAuthenticator{}).ServeHTTP(actual, request)
				written := partial && test.composed
				failureDiagnosticAssertResponse(t, actual, failureDiagnosticBaseline(test.path, written, false))
				entry := failureDiagnosticReadLog(t, logs.Bytes())
				status := float64(http.StatusOK)
				if written {
					status = http.StatusAccepted
				}
				if entry["route"] != test.route || entry["stage"] != test.stage || entry["failure_kind"] != "error" || entry["failure_type"] != "*fmt.wrapError" || entry["mysql_number"] != float64(1146) || entry["response_written"] != written || entry["http_status"] != status {
					t.Fatal("incorrect failure-boundary diagnostic", entry)
				}
			})
		}
	}
}

func TestLegacyRequestPanicDiagnosticsPrivateAndResponse(t *testing.T) {
	for _, partial := range []bool{false, true} {
		t.Run(fmt.Sprintf("partial=%t", partial), func(t *testing.T) {
			var logs bytes.Buffer
			originalLogger := slog.Default()
			slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
			t.Cleanup(func() { slog.SetDefault(originalLogger) })
			flow := failureDiagnosticFlow{page: func(c *gin.Context) error {
				if partial {
					failureDiagnosticPrefix(c)
				}
				panic(failureDiagnosticPrivate)
			}}
			actual := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(actual, failureDiagnosticRequest("/bbs/book_list.aspx"))
			failureDiagnosticAssertResponse(t, actual, failureDiagnosticBaseline("/bbs/book_list.aspx", partial, true))
			entry := failureDiagnosticReadLog(t, logs.Bytes())
			if entry["route"] != "router" || entry["stage"] != "panic-recovery" || entry["failure_kind"] != "panic" || entry["failure_type"] != "string" || entry["response_written"] != partial {
				t.Fatal("incorrect panic diagnostic", entry)
			}
			if _, exists := entry["mysql_number"]; exists {
				t.Fatal("panic unexpectedly treated as a driver error", entry)
			}
		})
	}
}

type failureDiagnosticPanickingHandler struct{}

func (failureDiagnosticPanickingHandler) Enabled(context.Context, slog.Level) bool { return true }
func (failureDiagnosticPanickingHandler) Handle(context.Context, slog.Record) error {
	panic(failureDiagnosticPrivate)
}
func (h failureDiagnosticPanickingHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h failureDiagnosticPanickingHandler) WithGroup(string) slog.Handler      { return h }

func TestLegacyRequestFailureDiagnosticSinkCannotChangeResponse(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = failureDiagnosticRequest("/myfile.aspx")
	logger := slog.New(failureDiagnosticPanickingHandler{})
	recordLegacyRequestFailure(logger, c, "/myfile.aspx", "serve", fmt.Errorf("%s", failureDiagnosticPrivate), false)
	if c.Writer.Written() || w.Body.Len() != 0 || len(w.Header()) != 0 {
		t.Fatal("diagnostics committed a response")
	}
	unavailable(c)
	failureDiagnosticAssertResponse(t, w, failureDiagnosticBaseline("/myfile.aspx", false, false))
}
