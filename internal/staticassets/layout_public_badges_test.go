package staticassets_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/staticassets"
)

type layoutPublicBadge struct {
	path                string
	size, width, height int
	hash                string
}

func layoutPublicBadges() []layoutPublicBadge {
	return []layoutPublicBadge{
		{"/XinZhang/Images/20.gif", 731, 20, 20, "0C00651906EBCA2D9110959A0F7870F3FDEBB0E45A4FAC76E16B390CD9B25B7E"},
		{"/XinZhang/Images/18.gif", 6360, 20, 35, "D960403B781E1B4E32221BC51A782BE950F3075EFB6BFAB34BD7060821120FC3"},
		{"/XinZhang/Images/19.gif", 8314, 24, 41, "2B1A618863174BEAAE0813E5B342DB78719D18B6514D06C6A0CFE2CCB351EF21"},
		{"/XinZhang/Images/16.gif", 5995, 24, 42, "B3F1F125C1A83A2C90019B613C8D141530E42B1A3EB20782C4C8C5689B1C0EF7"},
		{"/bbs/medal/44.gif", 2560, 20, 35, "9110BD67512C0B53DDAFE4BB51623BB5CA79A66F561E69CC1706A0CF83D9BBFA"},
		{"/bbs/medal/43.gif", 146, 20, 20, "E4B43B5A6D757FB8541BF500C013105F21C0B1A0244D413622FFB2DE161E60F8"},
	}
}

func TestLayoutPublicBadgesPreserveOriginalBytesMIMEAndDimensions(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, asset := range layoutPublicBadges() {
		t.Run(asset.path, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", filepath.FromSlash(strings.TrimPrefix(asset.path, "/"))))
			if err != nil {
				t.Fatal("verified original badge source is required", err)
			}
			if len(original) != asset.size || fmt.Sprintf("%X", sha256.Sum256(original)) != asset.hash {
				t.Fatal("original badge differs from the fixed source evidence", asset.path)
			}
			decoded, err := gif.DecodeAll(bytes.NewReader(original))
			if err != nil || len(decoded.Image) == 0 || decoded.Config.Width != asset.width || decoded.Config.Height != asset.height {
				t.Fatal("original badge has changed GIF dimensions or payload", asset.path, err)
			}
			for _, public := range []string{asset.path, strings.ToUpper(asset.path), strings.ToLower(asset.path)} {
				data, contentType, ok := staticassets.Read(public)
				if !ok || contentType != "image/gif" || !bytes.Equal(data, original) {
					t.Fatal("embedded badge changed bytes, MIME or case lookup", public, contentType, ok)
				}
				request := httptest.NewRequest(http.MethodGet, public+"?v=original&v=2&sid=%2bopaque", nil)
				request.Header.Set("Cookie", "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
				uri, url := request.RequestURI, *request.URL
				response := httptest.NewRecorder()
				router.ServeHTTP(response, request)
				if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/gif" || response.Header().Get("Cache-Control") != "no-cache" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 || !bytes.Equal(response.Body.Bytes(), original) {
					t.Fatal("badge GET changed original bytes or response boundaries", public, response.Code, response.Header())
				}
				if request.RequestURI != uri || !reflect.DeepEqual(*request.URL, url) || request.Header.Get("Cookie") != "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
					t.Fatal("badge GET changed the original URL/query/Cookie", public)
				}
			}
		})
	}
}

func TestLayoutPublicBadgesDoNotPublishPrivateOrMissingResources(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, public := range []string{
		"/bbs/medal/44.gif.aspx", "/bbs/medal/layout-private.gif", "/bbs/medal/Web.config",
		"/reference/legacy/bbs/medal/44.gif", "/internal/staticassets/files/bbs/medal/44.gif", "/.tools/layout-badge-receipt.json",
		"/css/img/gf.png", "/css/img/hot.png", "/css/img/new.png", "/css/img/vip.png",
		"/Template/starry_sky/Static/img/arw_l.gif", "/Template/starry_sky/Static/img/px.png.aspx",
		"/reference/legacy/Template/starry_sky/Static/img/px.png", "/internal/staticassets/files/Template/starry_sky/Static/img/px.png",
	} {
		t.Run(public, func(t *testing.T) {
			if data, contentType, ok := staticassets.Read(public); ok || data != nil || contentType != "" {
				t.Fatal("unselected or missing resource became public", public)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, public+"?v=original", nil))
			if response.Code != http.StatusNotFound || response.Body.String() != "404 page not found" || response.Header().Get("Content-Type") != "text/plain" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("missing/private resource changed the existing fallback", public, response.Code, response.Header())
			}
		})
	}
}

func TestLayoutPublicBadgesRetainUnsupportedMethodFallback(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			for _, asset := range layoutPublicBadges() {
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(method, asset.path+"?v=original", nil))
				// Static routing is GET-only; HEAD retains the existing 404 reply.
				if response.Code != http.StatusNotFound || response.Body.String() != "404 page not found" || response.Header().Get("Content-Type") != "text/plain" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 {
					t.Fatal("unsupported method exposed badge bytes or changed fallback", method, asset.path, response.Code, response.Header())
				}
			}
		})
	}
}

func TestLayoutPublicInputStripePreservesAuditedRelatedSkinBytes(t *testing.T) {
	const public = "/Template/starry_sky/Static/img/px.png"
	const hash = "E11970020EDEA5BE0994CF33D189346011DC92C901E946303BA6422B028BC231"
	data, contentType, ok := staticassets.Read(public)
	// The requested ZIP path is absent; this is the audited related-skin stripe, not a claimed original at that path.
	if !ok || contentType != "image/png" || len(data) != 210 || fmt.Sprintf("%X", sha256.Sum256(data)) != hash {
		t.Fatal("input stripe differs from the fixed related-skin source", contentType, ok)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil || decoded.Bounds().Dx() != 50 || decoded.Bounds().Dy() != 1 {
		t.Fatal("related-skin stripe is not the audited 50x1 PNG", err)
	}
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, path := range []string{public, strings.ToUpper(public), strings.ToLower(public)} {
		t.Run(path, func(t *testing.T) {
			actual, kind, found := staticassets.Read(path)
			if !found || kind != "image/png" || !bytes.Equal(actual, data) {
				t.Fatal("input stripe case lookup changed fixed bytes or MIME", path, kind, found)
			}
			request := httptest.NewRequest(http.MethodGet, path+"?v=original&v=2&sid=%2bopaque", nil)
			request.Header.Set("Cookie", "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx")
			uri, url := request.RequestURI, *request.URL
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" || response.Header().Get("Cache-Control") != "no-cache" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 || !bytes.Equal(response.Body.Bytes(), data) {
				t.Fatal("input stripe GET changed audited bytes or response boundaries", path, response.Code, response.Header())
			}
			if request.RequestURI != uri || !reflect.DeepEqual(*request.URL, url) || request.Header.Get("Cookie") != "ASP.NET_SessionId=abcdefghijklmnopqrstuvwx" {
				t.Fatal("input stripe GET changed the original URL/query/Cookie", path)
			}
		})
	}
}

func TestLayoutPublicInputStripeRetainsUnsupportedMethodFallback(t *testing.T) {
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut} {
		t.Run(method, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, "/Template/starry_sky/Static/img/px.png?v=original", nil))
			if response.Code != http.StatusNotFound || response.Body.String() != "404 page not found" || response.Header().Get("Content-Type") != "text/plain" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("unsupported method exposed stripe bytes or changed fallback", method, response.Code, response.Header())
			}
		})
	}
}
