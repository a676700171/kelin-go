package httpapp

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
	"kelin-go/internal/staticassets"
)

func TestUnifiedPageEventsPreserveOriginalTokens(t *testing.T) {
	for _, event := range []string{
		`onkeydown="if(event.keyCode==13){window.location='/old?page='+this.value;doane(event);}"`,
		`ONKEYDOWN='doane (event, 0, 1)'`,
		`onclick="window.doane(event)"`,
		`onclick="doane&#40;event)"`,
	} {
		source := []byte(`<html><head><title>Old</title></head><body><input name="custompage" value="1001" ` + event + `><a href="/original?sid=token">Back</a></body></html>`)
		before := bytes.Clone(source)
		got := decorateUnifiedHTTPBody(source, 200, nil)
		withoutEvents := bytes.Replace(got, []byte(unifiedPageEventsTag), nil, 1)
		if !bytes.Equal(removeUnifiedStyle(withoutEvents), source) || !bytes.Equal(source, before) || bytes.Count(got, []byte(unifiedPageEventsTag)) != 1 {
			t.Fatal("event dependency changed original fields/tokens or duplicated", string(got))
		}
		if bytes.Index(got, []byte(unifiedPageEventsTag)) > bytes.Index(got, []byte("</head>")) {
			t.Fatal("event dependency loaded after head")
		}
		if twice := decorateUnifiedHTTPBody(got, 200, nil); !bytes.Equal(got, twice) {
			t.Fatal("event decoration is not idempotent")
		}
	}
}

func TestUnifiedPageEventsSkipUnrelatedAndNonHTML(t *testing.T) {
	for _, content := range []string{
		`<p>doane(event)</p>`, `<!-- <input onclick="doane(event)"> -->`,
		`<script>var example='doane(event)';</script>`, `<input data-example="doane(event)">`,
		`<input onclick="undoane(event)">`, `<input onclick="_doane(event)">`,
	} {
		body := []byte(`<html><head></head><body>` + content + `</body></html>`)
		if got := decorateUnifiedHTTPBody(body, 200, nil); bytes.Contains(got, []byte(unifiedPageEventsTag)) {
			t.Fatal("unrelated content loaded event shim", string(got))
		}
	}
	page := []byte(`<html><head></head><body><input onclick="doane(event)"></body></html>`)
	for _, header := range []http.Header{{"Content-Type": {"text/plain"}}, {"Location": {"/old"}}, {"Content-Disposition": {"attachment"}}} {
		if got := decorateUnifiedHTTPBody(page, 200, header); !bytes.Equal(got, page) {
			t.Fatal("non-page response changed")
		}
	}
	if got := decorateUnifiedHTTPBody(page, 302, nil); !bytes.Equal(got, page) {
		t.Fatal("redirect gained event code")
	}
}

func TestUnifiedPageEventsKeepExistingDependency(t *testing.T) {
	for _, script := range []string{
		`<script src="` + unifiedPageEvents + `"></script>`,
		`<SCRIPT SRC="/template/UNIFIED/KELIN-EVENTS.js?v=old"></SCRIPT>`,
	} {
		body := []byte(`<html><head>` + script + `</head><body onload="doane(event)"></body></html>`)
		got := decorateUnifiedHTTPBody(body, 200, nil)
		if !bytes.Equal(removeUnifiedStyle(got), body) {
			t.Fatal("existing event script replaced/duplicated", string(got))
		}
	}
}

func TestUnifiedPageEventsBufferedHTTP(t *testing.T) {
	page := `<html><head></head><body><input onkeydown="doane(event)"></body></html>`
	for _, enabled := range []bool{false, true} {
		h, w := homepageHTTPForTest(httptest.NewRequest("GET", "/albumlist-886-1.html", nil), WAPHomepageHTTPOptions{UnifiedPageStyle: enabled})
		if err := h.Write(legacy.TextFromString(page)); err != nil {
			t.Fatal(err)
		}
		if err := h.Complete(); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(w.Body.String(), unifiedPageEventsTag) != enabled {
			t.Fatal("buffered HTTP lost event decoration", w.Body.String())
		}
	}
}

func TestUnifiedPageEventsEmbeddedAsset(t *testing.T) {
	for _, path := range []string{"/Template/unified/kelin-events.js", "/template/UNIFIED/KELIN-EVENTS.JS"} {
		data, contentType, found := staticassets.Read(path)
		if !found || len(data) == 0 || !strings.HasPrefix(contentType, "text/javascript") || !bytes.Contains(data, []byte("doane")) {
			t.Fatalf("event asset absent: %s %s %t", path, contentType, found)
		}
	}
}

func TestUnifiedPageEventsRouterAsset(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		enabled    bool
	}{
		{"enabled", unifiedPageEvents, true},
		{"disabled", unifiedPageEvents, false},
		{"case-enabled", "/template/UNIFIED/KELIN-EVENTS.JS?v=old", true},
		{"case-disabled", "/template/UNIFIED/KELIN-EVENTS.JS?v=old", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			flow := unifiedRouterFlow{enabled: tc.enabled}
			w := httptest.NewRecorder()
			Router(flow, nil, flow).ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			want, _, found := staticassets.Read("/Template/unified/kelin-events.js")
			if !found || w.Code != 200 || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/javascript") || !bytes.Equal(w.Body.Bytes(), want) {
				t.Fatal("public event dependency not served verbatim", tc.path, w.Code)
			}
		})
	}
}
