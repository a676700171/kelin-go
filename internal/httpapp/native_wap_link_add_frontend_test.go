package httpapp

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkFrontendDispatchesAddOnlyToLatestMultipartOwner(t *testing.T) {
	instance, delay := "saved", "7"
	settings, err := legacy.NewAppSettings(map[string]*string{"InstanceName": &instance, "KL_CheckIPTime": &delay})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	sessions, err := NewASPNETSessionStore(time.Minute, time.Now, func() (string, error) {
		calls++
		return "", errors.New("stop before real lifecycle storage")
	})
	if err != nil {
		t.Fatal(err)
	}
	// No session store exists on the old runtime. Only the new Add owner can
	// reach this factory; no SQL, listener or business mutation is involved.
	front := &NativeWAPLinkFrontend{addLatest: &WAPLinkAddLatestRuntime{
		configured: true, options: linkLatestHTTPTestOptions(t),
		LegacySiteRuntime: &LegacySiteRuntime{WAPHomepageRuntime: WAPHomepageRuntime{
			LegacyFlow: LegacyFlow{WAPSettings: settings, Sessions: sessions},
		}},
	}}
	router := gin.New()
	if err := front.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	for i, method := range []string{http.MethodGet, http.MethodPost} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, NativeWAPLinkAddPath+"?classid=891", nil))
		if response.Code != http.StatusServiceUnavailable || calls != i+1 {
			t.Fatalf("%s did not select latest Add: status=%d calls=%d", method, response.Code, calls)
		}
	}
}

func TestNativeWAPLinkFrontendUnconfiguredAddDoesNotFallBackToOldForm(t *testing.T) {
	front := &NativeWAPLinkFrontend{}
	router := gin.New()
	if err := front.RegisterNativeRoutes(router); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(method, NativeWAPLinkAddPath, nil))
		if response.Code != http.StatusServiceUnavailable || response.Body.Len() != 0 {
			t.Fatal("missing storage silently selected an older form", method, response.Code, response.Body.String())
		}
	}
}

func TestWAPLinkAddLatestFilenameExtensionSupportsPortableClientNames(t *testing.T) {
	options := WAPAlbumUploadFilePathOptions{WorkingDirectory: t.TempDir()}
	for _, name := range []string{`C:\fakepath\logo.PNG`, "\u4e2d\u6587\u56fe\u6807.PNG", "my logo.PNG"} {
		ext, err := linkLatestFileInfoExtension(options, legacy.TextFromString(name))
		if err != nil || ext.String() != ".PNG" {
			t.Fatal("ordinary client name rejected", name, ext, err)
		}
	}
}
