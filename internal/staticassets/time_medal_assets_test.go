package staticassets_test

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image/gif"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"kelin-go/internal/httpapp"
	"kelin-go/internal/staticassets"
)

func TestOriginalTimeMedalAssetsPreserveBytesAndBoundaries(t *testing.T) {
	assets := []struct {
		name                string
		size, width, height int
		hash                string
	}{
		{"t1.gif", 155, 13, 12, "558E3BC1DBDC2E986027BD888CBEBD349CDED09BD3B8EC480B408221F7DC26F7"},
		{"t2.gif", 224, 26, 12, "DF0C42CBBFAA6EC9725BDB6E9A23FEC3A4FC0957B308262C195BB3BAC2772D18"},
		{"t3.gif", 333, 38, 12, "E8372F3A4EB8AA76BA9B7FEA340B981C208F3C1671DB9E8490CE2753EC32DC88"},
		{"t4.gif", 173, 15, 15, "081A7DB76E4BCA3E335DC23F1F4CDC5E6C6F1A5F916C1DBF5B4847D22BD4AD8A"},
		{"t5.gif", 313, 28, 15, "D0A9C77F35C7BFFE0850A35C8479F74EC395850335BB63AED2B9E51C6787108F"},
		{"t6.gif", 377, 41, 15, "324619C13579EB559C95AAAC264F351583F4B15C612540E434FAB14B06CC4502"},
		{"t7.gif", 594, 54, 15, "22AD5C0118511960BF1E28586CA20E1BC443F7DF8572B691E0B2128CBB0FF43E"},
		{"t8.gif", 325, 30, 15, "56629725FCF99090E7357C71C375A67AD397179B626D9BC2C832F3BB2B26B9E8"},
		{"t9.gif", 513, 43, 15, "11BE2074A43C5D23B6522643BE5404FC1DA011E8A2F841E1807D01B0E1AA2C1F"},
		{"t10.gif", 576, 56, 15, "EEC53C8064C6FDDB1F1F5A371206DF0FE79F6973B0864F6DFE565D77E3AFE130"},
		{"t11.gif", 399, 45, 15, "9DE005AD3A4B320CD462A882F60ADC5B89B66663E5A815CB1C5DB7FB21CF08EC"},
		{"t12.gif", 200, 16, 16, "4EFDA426FDD503FBEA7B6B16B482B90BC5A4E6E8E0CB52DD29B6271B2EF52376"},
		{"t13.gif", 446, 33, 16, "D0DE7029934A61809D797C9C35CAF8A22962355B633B900A4198CE2ECE491F5B"},
		{"t14.gif", 514, 43, 16, "2AA3504FBB0658B60056AEA796FB6C8E9C48B21294608F536D4C2B36090846C3"},
		{"t15.gif", 524, 45, 16, "5E73D52E1A56C75EEE895AFFD59DBE6D5ECD7E5B25AFE0F56A8C5279D3B122A7"},
		{"t16.gif", 588, 60, 15, "0468B7981D21E7AD17DDAB60E15B352B8E764D2A0ABB626BA16DB202C140488A"},
		{"t17.gif", 288, 32, 16, "BD882B2344270B6B6E648680575BC7A92D5A0D7D855F2BD844113BF907902733"},
		{"t18.gif", 381, 48, 16, "1CC5E947501CB474F1F994596924E660FDC3ADA4503D604E9B8DC9DAB5F69006"},
		{"t19.gif", 462, 64, 16, "CDCD8D7E8B9E5407A62A828B44A0A6FCC223165D4AFBEFA96D651FBD3767C06F"},
		{"t20.gif", 532, 80, 16, "969A083B17CBD4A5AD5F0B725E254EBC68448EBD0225E0A8B6FBAD3EADDCC954"},
	}
	router := httpapp.Router(httpapp.PendingLoginFlow{}, httpapp.PendingAuthenticator{})
	for _, asset := range assets {
		t.Run(asset.name, func(t *testing.T) {
			original, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "bbs", "medal", asset.name))
			if err != nil {
				t.Fatal("original time medal source is required", err)
			}
			if len(original) != asset.size || fmt.Sprintf("%X", sha256.Sum256(original)) != asset.hash {
				t.Fatal("original time medal changed")
			}
			decoded, err := gif.DecodeAll(bytes.NewReader(original))
			if err != nil || len(decoded.Image) == 0 || decoded.Config.Width != asset.width || decoded.Config.Height != asset.height {
				t.Fatal("original time medal does not decode to its recorded dimensions", err)
			}
			for _, public := range []string{"/bbs/medal/" + asset.name, "/BBS/MEDAL/" + strings.ToUpper(asset.name), "/bBs/MeDaL/" + asset.name} {
				data, contentType, ok := staticassets.Read(public)
				if !ok || contentType != "image/gif" || !bytes.Equal(original, data) {
					t.Fatal("embedded copy changed source bytes, MIME or case lookup", public, contentType, ok)
				}
				response := httptest.NewRecorder()
				router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, public+"?v=original", nil))
				if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/gif" || response.Header().Get("Cache-Control") != "no-cache" || response.Header().Get("Location") != "" || len(response.Header().Values("Set-Cookie")) != 0 || !bytes.Equal(response.Body.Bytes(), original) {
					t.Fatal("in-memory static GET changed source bytes/headers", public, response.Code, response.Header())
				}
			}
		})
	}
	for _, public := range []string{
		"/bbs/medal/", "/bbs/medal/t0.gif", "/bbs/medal/t21.gif", "/bbs/medal/1.gif", "/bbs/medal/t1.gif.aspx",
		"/reference/legacy/bbs/medal/t1.gif", "/internal/staticassets/files/bbs/medal/t1.gif",
		"/bbs/medal/../../../reference/legacy/Web.config", "/bbs/medal/Web.config", "/.tools/receipt.json",
	} {
		t.Run("not-public:"+public, func(t *testing.T) {
			if data, contentType, ok := staticassets.Read(public); ok || data != nil || contentType != "" {
				t.Fatal("unselected/reference/private path exposed as static", public)
			}
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, public, nil))
			if response.Code != http.StatusNotFound || response.Body.String() != "404 page not found" || response.Header().Get("Content-Type") != "text/plain" || len(response.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("static boundary changed", public, response.Code, response.Header())
			}
		})
	}
	for _, method := range []string{http.MethodHead, http.MethodPost, http.MethodPut, http.MethodDelete} {
		t.Run("unsupported-method:"+method, func(t *testing.T) {
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(method, "/bbs/medal/t1.gif", nil))
			if response.Code != http.StatusNotFound || response.Body.String() != "404 page not found" || response.Header().Get("Content-Type") != "text/plain" || len(response.Header().Values("Set-Cookie")) != 0 {
				t.Fatal("unsupported method exposes static body or identity", method, response.Code, response.Header())
			}
		})
	}
}
