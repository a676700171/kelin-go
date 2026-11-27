// Check the pinned reference resource root through the real native loader,
// using only in-memory httptest requests and no listener or business handler.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"kelin-go/internal/restoredassets"
)

const (
	referenceManifest    = "D:/kelin-go-runtime/layout-games-index-assets-d659b0ccb808423aa3276100c27a2f7c/manifest.json"
	referenceRoot        = "D:/kelin-go/reference/kelin-cyou-resources-20261108"
	referenceCapture     = "D:/kelin-go/output/playwright/reference-site-20261116-pages/capture.json"
	referenceManifestSHA = "F40D6866639E7F0AF3D482A4B55CFC5890FE58DFE65D28F0C5F867034CB3E8D7"
	referenceCaptureSHA  = "90DBB994C4EF35FC162D5C758B95A4F8DEC35F6462386FE37E7374D8D56D4E99"
	referenceOrigin      = "http://site.example.invalid"
	fallbackMarker       = "reference-resource-checker-fallback"
)

type cssExpectation struct {
	Path, CaptureURL, SHA256 string
	Bytes                    int
}

var referenceCSS = []cssExpectation{
	{"/Template/default/default.css", referenceOrigin + "/Template/default/default.css?v=20261116", "973B4328EE57F2AA0F2C1DEC6ECFF82571E368BCCAFB9741069A454B8514D43C", 134052},
	{"/css/orange.css", referenceOrigin + "/css/orange.css", "EBD5CA6FDF1EF6715634F46B7C5B23734B67794E05B7072E274C22F361BF4D41", 25523},
	{"/Template/starry_sky/static/css/starry-sky.css", referenceOrigin + "/Template/starry_sky/static/css/starry-sky.css", "3019A791DC714FF50812AB2E7DC29BC2B163FEB3294DF727CBADFB7D20F58ADF", 43260},
}

type captureStylesheet struct {
	URL    string `json:"url"`
	Status int    `json:"status"`
	Bytes  int    `json:"bytes"`
	SHA256 string `json:"sha256"`
}

type referenceCaptureRecord struct {
	Origin          string              `json:"origin"`
	Stylesheets     []captureStylesheet `json:"stylesheets"`
	CredentialsUsed *bool               `json:"credentials_used"`
	Submitted       *bool               `json:"submitted"`
	BrowserClosed   *bool               `json:"browser_closed"`
}

type cssEvidence struct {
	Path                  string `json:"path"`
	Bytes                 int    `json:"bytes"`
	SHA256                string `json:"sha256"`
	ReferenceMatches      bool   `json:"reference_matches"`
	ReferenceObservations int    `json:"reference_observations"`
}

type checkResult struct {
	NativeLoaderPassed        bool          `json:"native_loader_passed"`
	CSSBytes                  int           `json:"css_bytes"`
	CSSSHA256                 string        `json:"css_sha256"`
	CSS                       []cssEvidence `json:"css"`
	PathMethodAdmissionPassed bool          `json:"path_method_admission_passed"`
	LiveHTTP                  bool          `json:"live_http"`
	ListenerStarted           bool          `json:"listener_started"`
	Published                 bool          `json:"published"`
}

func main() {
	manifest := flag.String("manifest", "", "pinned existing manifest")
	root := flag.String("root", "", "pinned existing reference resource root")
	capture := flag.String("capture", "", "pinned reference capture.json receipt")
	flag.Parse()
	if flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "unexpected positional arguments")
		os.Exit(1)
	}
	if err := check(*manifest, *root, *capture, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func exactInputPath(value, expected string) bool {
	return filepath.IsAbs(value) && strings.EqualFold(filepath.Clean(value), filepath.Clean(expected))
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func pinnedFile(name, expectedSHA string) ([]byte, error) {
	info, err := os.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, fmt.Errorf("pinned input is missing, nonregular or oversized")
	}
	data, err := os.ReadFile(name)
	if err != nil || digest(data) != expectedSHA {
		return nil, fmt.Errorf("pinned input digest differs")
	}
	return data, nil
}

func validateCapture(data []byte) (map[string]int, error) {
	var capture referenceCaptureRecord
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})))
	if err := decoder.Decode(&capture); err != nil || decoder.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("reference capture JSON is malformed")
	}
	if capture.Origin != referenceOrigin || capture.CredentialsUsed == nil || *capture.CredentialsUsed ||
		capture.Submitted == nil || *capture.Submitted || capture.BrowserClosed == nil || !*capture.BrowserClosed {
		return nil, fmt.Errorf("reference capture provenance differs")
	}
	observations := make(map[string]int, len(referenceCSS))
	for _, item := range capture.Stylesheets {
		u, err := url.Parse(item.URL)
		if err != nil {
			return nil, fmt.Errorf("reference stylesheet URL is malformed")
		}
		for _, expected := range referenceCSS {
			if u.Path != expected.Path {
				continue
			}
			if item.URL != expected.CaptureURL || item.Status != http.StatusOK ||
				item.Bytes != expected.Bytes || !strings.EqualFold(item.SHA256, expected.SHA256) {
				return nil, fmt.Errorf("reference stylesheet evidence differs: %s", expected.Path)
			}
			observations[expected.Path]++
		}
	}
	for _, expected := range referenceCSS {
		if observations[expected.Path] == 0 {
			return nil, fmt.Errorf("reference stylesheet evidence missing: %s", expected.Path)
		}
	}
	return observations, nil
}

func cssResponse(handler http.Handler, expected cssExpectation, target string) (cssEvidence, error) {
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, target, nil))
	media, _, err := mime.ParseMediaType(response.Header().Get("Content-Type"))
	sha := digest(response.Body.Bytes())
	if response.Code != http.StatusOK || err != nil || media != "text/css" ||
		response.Body.Len() != expected.Bytes || sha != expected.SHA256 ||
		response.Header().Get("Content-Length") != strconv.Itoa(expected.Bytes) ||
		response.Header().Get("X-Content-Type-Options") != "nosniff" ||
		response.Header().Get("Cache-Control") != "no-cache" ||
		response.Header().Get("Set-Cookie") != "" || response.Header().Get("X-Resource-Check") != "" ||
		response.Header().Get("ETag") != "\""+strings.ToLower(expected.SHA256)+"\"" {
		return cssEvidence{}, fmt.Errorf("native CSS status/type/bytes/digest/headers differ: %s", expected.Path)
	}
	head := httptest.NewRecorder()
	handler.ServeHTTP(head, httptest.NewRequest(http.MethodHead, target, nil))
	if head.Code != http.StatusOK || head.Body.Len() != 0 ||
		head.Header().Get("Content-Length") != strconv.Itoa(expected.Bytes) ||
		head.Header().Get("Content-Type") != response.Header().Get("Content-Type") ||
		head.Header().Get("ETag") != response.Header().Get("ETag") ||
		head.Header().Get("Set-Cookie") != "" || head.Header().Get("X-Resource-Check") != "" {
		return cssEvidence{}, fmt.Errorf("native CSS HEAD admission differs: %s", expected.Path)
	}
	return cssEvidence{Path: expected.Path, Bytes: expected.Bytes, SHA256: sha}, nil
}

func check(manifest, root, capture string, output io.Writer) error {
	if !exactInputPath(manifest, referenceManifest) || !exactInputPath(root, referenceRoot) ||
		!exactInputPath(capture, referenceCapture) || output == nil {
		return fmt.Errorf("only the pinned existing manifest/root/capture are accepted")
	}
	if _, err := pinnedFile(manifest, referenceManifestSHA); err != nil {
		return fmt.Errorf("existing manifest rejected: %w", err)
	}
	rawCapture, err := pinnedFile(capture, referenceCaptureSHA)
	if err != nil {
		return fmt.Errorf("reference capture rejected: %w", err)
	}
	observations, err := validateCapture(rawCapture)
	if err != nil {
		return err
	}
	fallback := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Resource-Check", fallbackMarker)
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, fallbackMarker)
	})
	handler, err := restoredassets.NewHandler(manifest, root, fallback)
	if err != nil {
		return fmt.Errorf("native asset loader rejected existing root: %w", err)
	}
	result := checkResult{}
	for _, expected := range referenceCSS {
		evidence, err := cssResponse(handler, expected, expected.Path)
		if err != nil {
			return err
		}
		// Preserve the observed version-query request, without contacting its URL.
		captured, _ := url.Parse(expected.CaptureURL)
		if _, err := cssResponse(handler, expected, captured.RequestURI()); err != nil {
			return err
		}
		evidence.ReferenceMatches = true
		evidence.ReferenceObservations = observations[expected.Path]
		if expected.Path == referenceCSS[0].Path {
			result.CSSBytes, result.CSSSHA256 = evidence.Bytes, evidence.SHA256
		}
		result.CSS = append(result.CSS, evidence)
	}
	rejected := []struct{ method, target string }{
		{http.MethodGet, "/unlisted.css"}, {http.MethodGet, "/old.aspx"},
		{http.MethodGet, "/Template/default/"}, {http.MethodGet, "//Template/default/default.css"},
		{http.MethodGet, "/Template/default/../default/default.css"},
		{http.MethodGet, "/Template%5cdefault%5cdefault.css"},
		{http.MethodGet, "/Template/default/default.css:stream"},
		{http.MethodGet, "/Template/default/default.css."},
		{http.MethodGet, "/Template/default/default.css%20"},
		{http.MethodGet, "/Template/default/default.css%00"},
		{http.MethodPut, referenceCSS[0].Path}, {http.MethodOptions, referenceCSS[0].Path},
	}
	for _, expected := range referenceCSS {
		rejected = append(rejected, struct{ method, target string }{http.MethodPost, expected.Path})
	}
	for _, item := range rejected {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(item.method, item.target, nil))
		if response.Code != http.StatusNotFound || response.Header().Get("X-Resource-Check") != fallbackMarker ||
			response.Body.String() != fallbackMarker || response.Header().Get("ETag") != "" ||
			response.Header().Get("Cache-Control") != "" || response.Header().Get("Set-Cookie") != "" {
			return fmt.Errorf("native loader broadened path/method admission")
		}
	}
	// Parent runs under its unified mutex. Still reject changed source receipts.
	if _, err := pinnedFile(manifest, referenceManifestSHA); err != nil {
		return fmt.Errorf("existing manifest changed during check: %w", err)
	}
	if _, err := pinnedFile(capture, referenceCaptureSHA); err != nil {
		return fmt.Errorf("reference capture changed during check: %w", err)
	}
	result.NativeLoaderPassed = true
	result.PathMethodAdmissionPassed = true
	return json.NewEncoder(output).Encode(result)
}
