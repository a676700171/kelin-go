package httpapp

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/clrculture"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func homepagePreviewGuardFlow(resolve func(legacy.Text) (*repository.WAPBLLConnection, error)) LegacyFlow {
	return LegacyFlow{
		WAPBLL:     &repository.WAPBLLRuntime{Resolve: resolve},
		WAPCache:   &auth.WAPCacheRuntime{},
		Culture:    &clrculture.Engine{},
		WAPStatics: &WAPPageStatics{},
	}
}

func homepagePreviewRequest(method, target, remote string) *http.Request {
	r := httptest.NewRequest(method, "http://localhost:8080"+target, nil)
	r.RemoteAddr = remote
	return r
}

func TestHomepagePreviewRejectsNonlocalAndNonGETBeforeProvider(t *testing.T) {
	f := homepagePreviewGuardFlow(func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("rejected preview reached storage provider")
		return nil, nil
	})
	for _, tc := range []struct{ name, method, remote string }{
		{"remote-v4", http.MethodGet, "192.0.2.1:4000"},
		{"remote-v6", http.MethodGet, "[2001:db8::1]:4000"},
		{"missing-port", http.MethodGet, "127.0.0.1"},
		{"hostname", http.MethodGet, "localhost:4000"},
		{"post", http.MethodPost, "127.0.0.1:4000"},
		{"head", http.MethodHead, "[::1]:4000"},
		{"delete", http.MethodDelete, "127.0.0.1:4000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := homepagePreviewRequest(tc.method, "/WapIndex.aspx?siteid=1000", tc.remote)
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			result, err := f.ServeHomepagePreview(r.Context(), r)
			if !errors.Is(err, ErrCompatibilityPending) || result.Status != 0 || len(result.Body) != 0 || len(result.Header.Values("Set-Cookie")) != 0 {
				t.Fatal("rejected request fabricated a page or identity", result, err)
			}
		})
	}
	for _, r := range []*http.Request{nil, {Method: http.MethodGet, RemoteAddr: "127.0.0.1:4000", Host: "localhost"}} {
		if result, err := f.ServeHomepagePreview(context.Background(), r); !errors.Is(err, ErrCompatibilityPending) || len(result.Body) != 0 {
			t.Fatal("missing request/URL fabricated a preview", result, err)
		}
	}
}

func TestHomepagePreviewRootRestrictionDoesNotEnterPermissionOrStorage(t *testing.T) {
	f := homepagePreviewGuardFlow(func(legacy.Text) (*repository.WAPBLLConnection, error) {
		t.Fatal("non-root preview entered module/storage flow")
		return nil, nil
	})
	for _, class := range []string{"7", "00", "+0", "-0", "NULL", "7%3BSELECT%201"} {
		r := homepagePreviewRequest(http.MethodGet, "/wapindex.aspx?siteid=1000&classid="+class+"&sid=member-looking&userid=8", "127.0.0.1:4000")
		r.Header.Set("Cookie", "sid=member-looking; ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
		result, err := f.ServeHomepagePreview(r.Context(), r)
		if err != nil || result.Status != http.StatusServiceUnavailable || result.Header.Get("X-Kelin-Preview") != "read-only" || result.Header.Get("Cache-Control") != "no-store" || len(result.Header.Values("Set-Cookie")) != 0 || bytes.Contains(result.Body, []byte("member-looking")) {
			t.Fatal("non-root preview became a successful/identity-bearing page", class, result, err)
		}
	}
	for _, target := range []string{"/wapindex.aspx?siteid=0", "/wapindex.aspx?siteid=01000", "/wapindex.aspx?siteid=%2B1000", "/wapindex.aspx?siteid=9223372036854775808"} {
		r := homepagePreviewRequest(http.MethodGet, target, "127.0.0.1:4000")
		if result, err := f.ServeHomepagePreview(r.Context(), r); !errors.Is(err, ErrCompatibilityPending) || len(result.Body) != 0 {
			t.Fatal("unsupported site was normalized into a preview", target, result, err)
		}
	}
	for _, host := range []string{"", "localhost\"<script>", "localhost/other", "localhost&siteid=8"} {
		r := homepagePreviewRequest(http.MethodGet, "/wapindex.aspx", "127.0.0.1:4000")
		r.Host = host
		if result, err := f.ServeHomepagePreview(r.Context(), r); !errors.Is(err, ErrCompatibilityPending) || len(result.Body) != 0 {
			t.Fatal("unsupported host reached preview rendering", host, result, err)
		}
	}
}

func TestHomepagePreviewStorageFailureDoesNotInventSuccessfulBody(t *testing.T) {
	failure := errors.New("controlled preview provider failure")
	for _, remote := range []string{"127.0.0.1:4000", "[::1]:4000"} {
		for _, target := range []string{"/", "/wapindex.aspx?siteid=1000&classid=0"} {
			calls := 0
			f := homepagePreviewGuardFlow(func(instance legacy.Text) (*repository.WAPBLLConnection, error) {
				calls++
				if instance.String() != "kelinkWAP_Check" {
					t.Fatal("preview resolved an invented connection", instance)
				}
				return nil, failure
			})
			r := homepagePreviewRequest(http.MethodGet, target, remote)
			result, err := f.ServeHomepagePreview(r.Context(), r)
			if err != failure || calls != 1 || result.Status != 0 || len(result.Body) != 0 || len(result.Header.Values("Set-Cookie")) != 0 {
				t.Fatal("failed real provider became successful substitute HTML", result, err, calls)
			}
		}
	}
}

func TestHomepagePreviewMissingSiteUsesReadOnlyQueryAndStaysPending(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	f := homepagePreviewGuardFlow(func(legacy.Text) (*repository.WAPBLLConnection, error) {
		return &repository.WAPBLLConnection{Users: repository.Users{DB: db, Timeout: time.Second}}, nil
	})
	f.WAPBLL.Now = func() time.Time { return time.Date(2026, 10, 31, 12, 0, 0, 0, legacy.Shanghai()) }
	// No Exec/transaction expectation is installed: only the original site read.
	mock.ExpectQuery("(?i)^select ").WithArgs("2026-10-31", int64(1000)).WillReturnRows(sqlmock.NewRows([]string{"missing_site"}))
	r := homepagePreviewRequest(http.MethodGet, "/wapindex.aspx?siteid=1000&sid=opaque&userid=8", "127.0.0.1:4000")
	r.Header.Set("Cookie", "sid=opaque")
	result, err := f.ServeHomepagePreview(r.Context(), r)
	if !errors.Is(err, ErrCompatibilityPending) || result.Status != 0 || len(result.Body) != 0 || len(result.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("missing source site was replaced or authenticated", result, err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

type fakeHomepagePreviewFlow struct {
	serve func(context.Context, *http.Request) (Response, error)
}

func (fakeHomepagePreviewFlow) ServeLogin(context.Context, *http.Request, LoginKind) (Response, error) {
	return Response{}, ErrCompatibilityPending
}

func (f fakeHomepagePreviewFlow) ServeHomepagePreview(ctx context.Context, r *http.Request) (Response, error) {
	return f.serve(ctx, r)
}

func TestHomepagePreviewRouterAliasesPreserveRawRequestAndHeaders(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, path := range []string{"/", "/index.aspx", "/Index.aspx", "/INDEX.ASPX", "/wapindex.aspx", "/WapIndex.aspx", "/WAPINDEX.ASPX", "/web/index.aspx", "/WEB/Index.aspx", "/%77apindex.aspx"} {
		t.Run(path, func(t *testing.T) {
			r := homepagePreviewRequest(http.MethodGet, path+"?SITEID=1000&a=1&a=2&sid=%2bopaque", "127.0.0.1:4000")
			r.Header.Add("X-Request-Proof", "first")
			r.Header.Add("X-Request-Proof", "second")
			uri, rawPath, rawQuery := r.RequestURI, r.URL.RawPath, r.URL.RawQuery
			calls := 0
			body := []byte{0x70, 0x72, 0x65, 0x76, 0x69, 0x65, 0x77, 0, 0xff}
			flow := fakeHomepagePreviewFlow{serve: func(ctx context.Context, got *http.Request) (Response, error) {
				calls++
				if got != r || ctx != r.Context() || got.RequestURI != uri || got.URL.RawPath != rawPath || got.URL.RawQuery != rawQuery || !reflect.DeepEqual(got.Header.Values("X-Request-Proof"), []string{"first", "second"}) {
					t.Fatal("router rewrote the preview request")
				}
				// Dispatch evidence only, not a substitute homepage rendering.
				return Response{Status: http.StatusAccepted, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}, "Cache-Control": {"no-store"}, "X-Kelin-Preview": {"read-only"}, "X-Proof": {"one", "two"}, "Set-Cookie": {"a=1; path=/", "b=2; path=/"}}, Body: body}, nil
			}}
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, r)
			if calls != 1 || w.Code != http.StatusAccepted || !bytes.Equal(w.Body.Bytes(), body) || w.Header().Get("Location") != "" || w.Header().Get("X-Kelin-Preview") != "read-only" || w.Header().Get("Cache-Control") != "no-store" || !reflect.DeepEqual(w.Header().Values("X-Proof"), []string{"one", "two"}) || len(w.Header().Values("Set-Cookie")) != 2 {
				t.Fatal("router changed the preview response", calls, w.Code, w.Header(), w.Body.Bytes())
			}
		})
	}
}

func TestHomepagePreviewRouterRejectsOtherMethodsAndUnavailableFlow(t *testing.T) {
	flow := fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
		t.Fatal("non-GET preview reached flow")
		return Response{}, nil
	}}
	for _, path := range []string{"/", "/index.aspx", "/WapIndex.aspx", "/WEB/Index.aspx"} {
		for _, method := range []string{http.MethodPost, http.MethodHead, http.MethodPut, http.MethodDelete} {
			w := httptest.NewRecorder()
			Router(flow, PendingAuthenticator{}).ServeHTTP(w, homepagePreviewRequest(method, path, "127.0.0.1:4000"))
			if w.Code < 400 || len(w.Header().Values("Set-Cookie")) != 0 || w.Header().Get("X-Kelin-Preview") != "" {
				t.Fatal("unsupported method became preview/identity", method, path, w.Code, w.Header())
			}
		}
	}
	for _, candidate := range []LoginFlow{PendingLoginFlow{}, fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
		return Response{Status: 0, Body: []byte("invented success")}, nil
	}}, fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
		return Response{Status: 600, Body: []byte("invented success")}, nil
	}}, fakeHomepagePreviewFlow{serve: func(context.Context, *http.Request) (Response, error) {
		return Response{Status: http.StatusOK, Body: []byte("invented success")}, ErrCompatibilityPending
	}}} {
		w := httptest.NewRecorder()
		Router(candidate, PendingAuthenticator{}).ServeHTTP(w, homepagePreviewRequest(http.MethodGet, "/index.aspx", "127.0.0.1:4000"))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "LEGACY_COMPATIBILITY_PENDING") || strings.Contains(w.Body.String(), "invented success") || len(w.Header().Values("Set-Cookie")) != 0 {
			t.Fatal("missing/failed preview flow fabricated success", w.Code, w.Body.String())
		}
	}
}

func TestHomepagePreviewMessageEscapesDiagnosticAndLabelsReadOnly(t *testing.T) {
	r := homepagePreviewMessage(http.StatusServiceUnavailable, "<script>&\"failure\"")
	if r.Status != http.StatusServiceUnavailable || r.Header.Get("X-Kelin-Preview") != "read-only" || r.Header.Get("Cache-Control") != "no-store" || bytes.Contains(r.Body, []byte("<script>")) || !bytes.Contains(r.Body, []byte("&lt;script&gt;&amp;")) || len(r.Header.Values("Set-Cookie")) != 0 {
		t.Fatal("diagnostic page exposed markup or omitted preview boundary", r)
	}
}
