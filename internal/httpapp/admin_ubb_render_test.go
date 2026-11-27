package httpapp

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func readAdminPreviewOriginal(t *testing.T, name string) []byte {
	t.Helper()
	hashes := map[string]string{"ubb": "934A6CA3CB08B0E5E8D1A5198A747A3070581799C139AE8BB35F6DE2C67B181E", "SitePreview": "46DBE42103C636586557ABBBA590D316E82A2C2D0EFC30B59B3C5959EEA0BF2E"}
	raw, err := os.ReadFile(filepath.Join("..", "..", "reference", "legacy", "Admin", name+".aspx"))
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hashes[name] {
		t.Fatal("original admin preview ASPX changed", name, err)
	}
	compiled, err := originalAdminPreviewBytes(name)
	if err != nil || !bytes.Equal(raw, compiled) {
		t.Fatal("compiled admin preview bytes differ", name, err)
	}
	return raw
}

// Select fixed spans of original bytes independently of the production parser.
func expectedAdminUBB(t *testing.T, values [2]legacy.Text, host legacy.Text) legacy.Text {
	t.Helper()
	raw := readAdminPreviewOriginal(t, "ubb")
	blocks := regexp.MustCompile(`(?s)<%.*?%>`).FindAllIndex(raw, -1)
	if len(blocks) != 8 {
		t.Fatal("original UBB server block count changed")
	}
	out := legacy.Text{}
	appendBytes := func(start, end int) {
		text, err := legacy.DecodeBytes(raw[start:end], "cp936")
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, text...)
	}
	appendBytes(blocks[0][1], blocks[1][0])
	if values[0].String() == "WEB" {
		appendBytes(blocks[2][1], blocks[3][0])
	} else {
		appendBytes(blocks[1][1], blocks[2][0])
	}
	appendBytes(blocks[3][1], blocks[4][0])
	out = append(out, host...)
	appendBytes(blocks[4][1], blocks[5][0])
	if values[1].String() == "WEB" {
		appendBytes(blocks[6][1], blocks[7][0])
	} else {
		appendBytes(blocks[5][1], blocks[6][0])
	}
	appendBytes(blocks[7][1], len(raw))
	return out
}

func TestAdminUBBOriginalTemplateAndIndependentBranches(t *testing.T) {
	readAdminPreviewOriginal(t, "SitePreview")
	page, err := originalAdminUBBTemplate()
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range [][2]legacy.Text{
		{nil, nil}, {legacy.TextFromString("WEB"), legacy.TextFromString("WEB")},
		{legacy.TextFromString("WEB"), legacy.TextFromString("web")},
		{legacy.TextFromString("web"), legacy.TextFromString("WEB")},
		{{0xd800}, legacy.TextFromString("WEB ")},
	} {
		out := legacy.Text{}
		reads := 0
		host := append(legacy.TextFromString("http://raw/'<%x%>/"), 0xd800)
		err := page.Render(AdminUBBRenderSteps{
			GetRequestValue: func(name legacy.Text) (legacy.Text, error) {
				if name.String() != "types" || reads >= 2 {
					t.Fatal("unexpected UBB render request read")
				}
				value := values[reads]
				reads++
				return value, nil
			},
			HTTPStart: func() (legacy.Text, error) { return host, nil },
			Write:     func(value legacy.Text) error { out = append(out, value...); return nil },
		})
		if err != nil || reads != 2 || !reflect.DeepEqual(out, expectedAdminUBB(t, values, host)) {
			t.Fatal("original UBB static bytes/independent branches/raw host differ", err)
		}
	}
}

func TestAdminUBBRenderErrorStopsAtActualPrefix(t *testing.T) {
	page, err := originalAdminUBBTemplate()
	if err != nil {
		t.Fatal(err)
	}
	stop := errors.New("second render read stopped")
	reads := 0
	out := legacy.Text{}
	err = page.Render(AdminUBBRenderSteps{
		GetRequestValue: func(legacy.Text) (legacy.Text, error) {
			reads++
			if reads == 2 {
				return nil, stop
			}
			return legacy.TextFromString("WEB"), nil
		},
		HTTPStart: func() (legacy.Text, error) { return legacy.TextFromString("http://localhost/"), nil },
		Write:     func(value legacy.Text) error { out = append(out, value...); return nil },
	})
	if !errors.Is(err, stop) || reads != 2 || !strings.Contains(out.String(), "window.parent.opener.DaoRuMyFuncTohtml") || strings.Contains(out.String(), "selectFont") {
		t.Fatal("UBB render exception lost prefix or continued")
	}
}

func TestAdminUBBHTTPRunsBasePageThenRenderWithoutManagerOrSQL(t *testing.T) {
	runtime, mock := basePageRuntimeFixture(t)
	for _, input := range []struct{ method, query, body, want string }{
		{http.MethodGet, "types=WEB", "", "WEB"},
		{http.MethodGet, "types=web", "", "web"},
		{http.MethodPost, "types=WEB", "types=wap", "wap"},
		{http.MethodPost, "types=wap", "types=WEB", "WEB"},
	} {
		request := httptest.NewRequest(input.method, "http://127.0.0.1:8080/Admin/ubb.aspx?"+input.query, strings.NewReader(input.body))
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		h, recorder := homepageHTTPForTest(request, WAPHomepageHTTPOptions{})
		err := runtime.ServeAdminUBB(h.context)
		value := legacy.TextFromString(input.want)
		if err != nil || !bytes.Equal(recorder.Body.Bytes(), []byte(expectedAdminUBB(t, [2]legacy.Text{value, value}, legacy.TextFromString("http://127.0.0.1:8080/")).String())) {
			t.Fatal("UBB HTTP original BasePage/input/render mismatch", err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
