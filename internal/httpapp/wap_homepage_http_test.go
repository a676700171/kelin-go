package httpapp

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func homepageHTTPForTest(r *http.Request, options WAPHomepageHTTPOptions) (*WAPHomepageHTTP, *httptest.ResponseRecorder) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = r
	return NewWAPHomepageHTTP(c, options), w
}

func TestWAPHomepageHTTPWMLResponsePrepare(t *testing.T) {
	h, w := homepageHTTPForTest(httptest.NewRequest(http.MethodGet,
		"http://wap.test/BBS/ShArEsItE.AsPx?sid=-1-0-0-0-320", nil), WAPHomepageHTTPOptions{})
	s := &auth.WAPResponsePrepareState{SIDReadState: &auth.SIDReadState{}}
	s.Ver, s.CS, s.Lang = legacy.TextFromString("1"), legacy.TextFromString("0"), legacy.TextFromString("0")
	s.MyUA, s.Width, s.TJ = legacy.TextFromString("0"), legacy.TextFromString("320"), legacy.Text{}
	s.SID1 = legacy.Text{}
	p := auth.WAPResponsePrepare{
		Acquire: h.Response,
		Clock: func() (time.Time, error) {
			return time.Date(2024, 10, 28, 12, 34, 56, 123456700, legacy.Shanghai()), nil
		},
		LookupCSS: func(legacy.Text, legacy.Text) (*auth.WAPCSSBuffer, error) {
			t.Fatal("WML response preparation must not look up CSS")
			return nil, nil
		},
	}
	if err := p.Prepare(s); err != nil {
		t.Fatal("original WML ContentType must pass the real HTTP adapter", err)
	}
	if h.contentType != "text/vnd.wap.wml; charset=utf-8" || h.cachePhase != 5 || h.committed || s.SID.String() != "-1-0-0-0-320" {
		t.Fatal("WML response preparation changed header/cache/SID order", h.contentType, h.cachePhase, s.SID.String())
	}
	body := "<wml><card><p>\u63a8\u8350\u5956\u52b1</p></card></wml>"
	if err := h.Write(legacy.TextFromString(body)); err != nil {
		t.Fatal(err)
	}
	if err := h.Complete(); err != nil {
		t.Fatal(err)
	}
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/vnd.wap.wml; charset=utf-8" || w.Body.String() != body {
		t.Fatal("WML response header/body emission differs", w.Code, w.Header(), w.Body.String())
	}
	if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("Pragma") != "no-cache" || w.Header().Get("Expires") != "-1" {
		t.Fatal("original response cache sequence changed", w.Header())
	}
}

func TestWAPHomepageHTTPWMLContentTypeProfileIsNarrow(t *testing.T) {
	for _, value := range []string{"text/vnd.wap.wml", "text/vnd.wap.wml; charset=gb2312", "TEXT/VND.WAP.WML; charset=utf-8", "application/xml"} {
		t.Run(value, func(t *testing.T) {
			h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://wap.test/", nil), WAPHomepageHTTPOptions{})
			before := h.contentType
			err := h.setResponse(auth.WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString(value)})
			if !errors.Is(err, ErrWAPHomepageHTTPPending) || h.contentType != before || h.committed {
				t.Fatal("uncaptured ContentType profile must remain pending without mutation", err)
			}
		})
	}
	h, _ := homepageHTTPForTest(httptest.NewRequest(http.MethodGet, "http://wap.test/", nil), WAPHomepageHTTPOptions{})
	if err := h.Write(legacy.TextFromString("already sent")); err != nil {
		t.Fatal(err)
	}
	if err := h.Flush(); err != nil {
		t.Fatal(err)
	}
	err := h.setResponse(auth.WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString("text/vnd.wap.wml; charset=utf-8")})
	var original *WAPHomepageHTTPOriginalError
	if !errors.As(err, &original) || original.Type != "System.Web.HttpException" {
		t.Fatal("WML setter after Flush must retain original failure", err)
	}
}

func readHomepageHTTPEvidence(t *testing.T, path, hash string, out any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(raw)) != hash {
		t.Fatal("original homepage HTTP input evidence missing or changed", path, err)
	}
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
}

func homepageUTF16Base64(t *testing.T, value legacy.Text) string {
	t.Helper()
	bytes := make([]byte, len(value)*2)
	for i, unit := range value {
		binary.LittleEndian.PutUint16(bytes[2*i:], unit)
	}
	return base64.StdEncoding.EncodeToString(bytes)
}

func homepageUTF16Hex(t *testing.T, value *string) legacy.Text {
	t.Helper()
	if value == nil {
		return nil
	}
	if len(*value)%4 != 0 {
		t.Fatal("invalid original UTF-16 hex")
	}
	result := make(legacy.Text, len(*value)/4)
	for i := range result {
		n, err := strconv.ParseUint((*value)[4*i:4*i+4], 16, 16)
		if err != nil {
			t.Fatal(err)
		}
		result[i] = uint16(n)
	}
	return result
}

// These consume unchanged original corpora through the new Gin-request edge.
// Controlled Request objects are not original IIS/full-page HTTP acceptance.
func TestWAPHomepageHTTPOriginalRequestValues(t *testing.T) {
	var evidence struct {
		Requests []struct {
			Admin                      bool
			Query, Body, Name, Charset string
			Expected                   string `json:"expected_utf16"`
		}
	}
	readHomepageHTTPEvidence(t, "../legacy/testdata/csharp_input_vectors.json", "52F5B01828678D252D91FE0778C258F9B97759EC84CD4AF9DB23B184BBE25DA1", &evidence)
	if len(evidence.Requests) != 60 {
		t.Fatal("original 60-state request corpus reduced")
	}
	for i, c := range evidence.Requests {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://wap.test/Probe.aspx?"+c.Query, strings.NewReader(c.Body))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset="+c.Charset)
			h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
				return values.GetRequestValue(name.String(), legacy.InputFilter{}, c.Admin)
			}})
			value, err := h.RequestValue(legacy.TextFromString(c.Name))
			if err != nil || value == nil || homepageUTF16Base64(t, value) != c.Expected {
				t.Fatal("original request value differs at Gin adapter", err)
			}
		})
	}
}

func TestWAPHomepageHTTPOriginalPageURL(t *testing.T) {
	var evidence struct {
		Cases []struct{ Path, Query, Form, Result string }
	}
	readHomepageHTTPEvidence(t, "../legacy/testdata/csharp_wap_page_url.json", "33601CA2343BF1FB92E5883733D02ABBA3AF3DEBF155BCC1C6B87EDF804B880B", &evidence)
	if len(evidence.Cases) != 198 {
		t.Fatal("original 198-state page URL corpus reduced")
	}
	for i, c := range evidence.Cases {
		r := httptest.NewRequest(http.MethodPost, "http://wap.test/Probe.aspx", strings.NewReader(c.Form))
		r.URL = &url.URL{Path: c.Path, RawQuery: c.Query}
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		got, err := h.PageURL(legacy.TextFromString("1000"))
		if err != nil || got == nil || got.String() != c.Result {
			t.Fatal("original page URL differs at adapter", i, err)
		}
	}
}

func TestWAPHomepageHTTPOriginalRequestCookies(t *testing.T) {
	var evidence struct {
		Cases []struct {
			Header  string `json:"cookie_header"`
			Cookies []struct{ Name, Value *string }
		}
	}
	readHomepageHTTPEvidence(t, "../auth/testdata/csharp_sid_source.json", "B5D06C1A77E3042A52C3A058F2BE8909208445F4072B5CCD06A70B981BE7BB04", &evidence)
	if len(evidence.Cases) != 508 {
		t.Fatal("original 508-state cookie corpus reduced")
	}
	table, err := os.ReadFile("../auth/testdata/ordinal_cookie_names.bin")
	if err != nil || fmt.Sprintf("%X", sha256.Sum256(table)) != "7412B7E12542F13034BBE27BD7468A6AA5ADCE4641F8D5F1D73D5C3275EC44A0" {
		t.Fatal("original cookie comparer table changed", err)
	}
	match := func(left, right legacy.Text) bool {
		if (left == nil) != (right == nil) || len(left) != len(right) {
			return false
		}
		for i, unit := range left {
			if binary.LittleEndian.Uint16(table[2*int(unit):]) != binary.LittleEndian.Uint16(table[2*int(right[i]):]) {
				return false
			}
		}
		return true
	}
	for i, c := range evidence.Cases {
		r := httptest.NewRequest(http.MethodGet, "http://wap.test/Probe.aspx", nil)
		r.Header.Set("Cookie", c.Header)
		h, _ := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
		for _, cookie := range c.Cookies {
			name := homepageUTF16Hex(t, cookie.Name)
			got, err := h.RequestCookie(name)
			ascii := true
			for _, unit := range []byte(c.Header) {
				if unit > 127 || unit < 32 && unit != '\t' {
					ascii = false
				}
			}
			if !ascii {
				if got != nil || !errors.Is(err, ErrWAPHomepageHTTPPending) {
					t.Fatal("unverified header decoder passed", i, err)
				}
				continue
			}
			if err != nil || got == nil {
				t.Fatal("original request cookie absent", i, err)
			}
			var expected legacy.Text
			for _, original := range c.Cookies {
				if match(homepageUTF16Hex(t, original.Name), name) {
					expected = homepageUTF16Hex(t, original.Value)
					break
				}
			}
			value, err := got.Value()
			if err != nil || !reflect.DeepEqual(value, expected) {
				t.Fatal("original cookie value differs", i, err)
			}
			again, err := h.RequestCookie(name)
			if err != nil || again != got {
				t.Fatal("request cookie reference was replaced", i, err)
			}
		}
	}
}

type originalHomepageHTTPCase struct {
	Input struct {
		Group, Action, Encoding, Method, Query, ContentType string
		Host, UserAgent, Cookie, Forwarded, Remote, Target  *string
		Body                                                []byte
	}
	Snapshot   json.RawMessage
	Status     int
	Headers    []struct{ Name, Value string }
	Body       string  `json:"body_base64"`
	Terminal   *string `json:"terminal_exception"`
	Finally    bool    `json:"finally_reached"`
	Operations []string
	Transport  []string
}

func readOriginalHomepageHTTP(t *testing.T) []originalHomepageHTTPCase {
	t.Helper()
	var evidence struct {
		WebHash    string `json:"system_web_sha256"`
		CoreHash   string `json:"corelib_sha256"`
		ConfigHash string `json:"config_sha256"`
		Cases      []originalHomepageHTTPCase
	}
	readHomepageHTTPEvidence(t, "testdata/csharp_wap_http.json", "C299FEA9F781FD7F5CD16FD69685B978E8704E13675C53C13C951760FD99E85E", &evidence)
	if len(evidence.Cases) != 66 || evidence.WebHash != "A38E14A5989AA0AF8024FD0B44D36E12266DD83B72426D9881568E0DABF0439A" || evidence.CoreHash != "CBBA0B14D43901FF3D92CC44EFE6A79149BFCAA3006C08CA05E186B2A75B54B5" || evidence.ConfigHash != "A92DD8CABA317AC9D10170F99C72BA37CA5829D846ECA92EA22490A1927E2690" {
		t.Fatal("actual hosted HTTP corpus reduced or runtime profile changed")
	}
	return evidence.Cases
}

func homepageHTTPOriginalRequest(c originalHomepageHTTPCase) *http.Request {
	r := httptest.NewRequest(c.Input.Method, "http://wap.test/Probe.aspx", bytes.NewReader(c.Input.Body))
	r.URL.RawQuery = c.Input.Query
	r.RequestURI = "/Probe.aspx"
	if c.Input.Query != "" {
		r.RequestURI += "?" + c.Input.Query
	}
	r.Header.Set("Content-Type", c.Input.ContentType)
	r.Host = ""
	if c.Input.Host != nil {
		r.Host = *c.Input.Host
	}
	for _, header := range []struct {
		name  string
		value *string
	}{{"User-Agent", c.Input.UserAgent}, {"Cookie", c.Input.Cookie}, {"X-Forwarded-For", c.Input.Forwarded}} {
		if header.value != nil {
			r.Header.Set(header.name, *header.value)
		}
	}
	r.RemoteAddr = ""
	if c.Input.Remote != nil {
		r.RemoteAddr = *c.Input.Remote
	}
	return r
}

func homepageHTTPGroupedValues(values legacy.Values) []legacy.Parameter {
	result := []legacy.Parameter{}
	for _, item := range values {
		found := -1
		for i, previous := range result {
			if (item.Name == nil) == (previous.Name == nil) && strings.EqualFold(item.Name.String(), previous.Name.String()) {
				found = i
				break
			}
		}
		if found < 0 {
			result = append(result, legacy.Parameter{Name: item.Name, Value: item.Value})
		} else {
			joined := append(append(legacy.Text{}, result[found].Value...), ',')
			result[found].Value = append(joined, item.Value...)
		}
	}
	return result
}

func TestWAPHomepageHTTPActualHostedRequestCorpus(t *testing.T) {
	count := 0
	for i, c := range readOriginalHomepageHTTP(t) {
		if c.Input.Group != "request" {
			continue
		}
		count++
		var snapshot struct {
			ContentEncoding   string `json:"content_encoding"`
			Path, Query, Form json.RawMessage
			RawURL            legacy.Text `json:"raw_url"`
			Address           legacy.Text `json:"user_host_address"`
			Variables         map[string]legacy.Text
			Cookies           []legacy.Parameter
		}
		if err := json.Unmarshal(c.Snapshot, &snapshot); err != nil {
			t.Fatal(err)
		}
		var path legacy.Text
		var query, form []legacy.Parameter
		if err := json.Unmarshal(snapshot.Path, &path); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(snapshot.Query, &query); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(snapshot.Form, &form); err != nil {
			t.Fatal(err)
		}
		h, _ := homepageHTTPForTest(homepageHTTPOriginalRequest(c), WAPHomepageHTTPOptions{})
		values, err := h.Values()
		if err != nil || !reflect.DeepEqual(homepageHTTPGroupedValues(values.Query), query) || !reflect.DeepEqual(homepageHTTPGroupedValues(values.Form), form) {
			t.Fatal("actual System.Web collections differ", i, err)
		}
		encoding, err := h.ContentEncoding()
		if err != nil || encoding != snapshot.ContentEncoding {
			t.Fatal("actual ContentEncoding differs", i, err)
		}
		gotPath, err := h.Path()
		if err != nil || !reflect.DeepEqual(gotPath, path) {
			t.Fatal("actual Path differs", i, err)
		}
		gotURL, err := h.RawURL()
		if err != nil || !reflect.DeepEqual(gotURL, snapshot.RawURL) {
			t.Fatal("actual RawUrl differs", i, err)
		}
		address, err := h.UserHostAddress()
		if err != nil || !reflect.DeepEqual(address, snapshot.Address) {
			t.Fatal("actual UserHostAddress differs", i, err)
		}
		for name, expected := range snapshot.Variables {
			value, err := h.ServerVariable(legacy.TextFromString(name))
			if err != nil || !reflect.DeepEqual(value, expected) {
				t.Fatal("actual server variable differs", i, name, err)
			}
		}
		for _, cookie := range snapshot.Cookies {
			var expected legacy.Text
			exists := false
			for _, first := range snapshot.Cookies {
				if (first.Name == nil) == (cookie.Name == nil) && strings.EqualFold(first.Name.String(), cookie.Name.String()) {
					expected, exists = first.Value, true
					break
				}
			}
			got, err := h.RequestCookie(cookie.Name)
			if !exists || got == nil || err != nil {
				t.Fatal("actual cookie absent", i, err)
			}
			value, err := got.Value()
			if err != nil || !reflect.DeepEqual(value, expected) {
				t.Fatal("actual cookie value differs", i, err)
			}
		}
	}
	if count != 50 {
		t.Fatal("actual hosted request scope changed", count)
	}
}

func runHomepageHTTPResponseCase(h *WAPHomepageHTTP, c originalHomepageHTTPCase) error {
	if err := h.setResponse(auth.WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString("text/html; charset=utf-8")}); err != nil {
		return err
	}
	if c.Input.Action == "prepare" || c.Input.Action == "prepare-end" || c.Input.Action == "prepare-clear" {
		// Match the actual oracle's 2026-10-29 10:00:00 DateTime wall fields.
		ticks := (time.Date(2026, 10, 29, 10, 0, 0, 0, time.UTC).Unix() + 62135596800) * 10000000
		for _, property := range []auth.WAPResponseProperty{{Name: "Buffer", Number: 1}, {Name: "Expires", Number: -1}, {Name: "ExpiresAbsolute", Number: ticks}, {Name: "Expires", Number: 0}, {Name: "CacheControl", Text: legacy.TextFromString("no-cache")}} {
			if err := h.setResponse(property); err != nil {
				return err
			}
		}
	}
	if strings.HasPrefix(c.Input.Action, "cookie") {
		if c.Input.Action == "cookie-existing" {
			if err := h.AddResponseCookie(&WAPHomepageHTTPResponseCookie{Name: legacy.TextFromString("sidwap"), Value: legacy.TextFromString("response-old"), Path: legacy.TextFromString("/scope"), HttpOnly: true, Secure: true}); err != nil {
				return err
			}
		}
		cookie, err := h.responseCookie(legacy.TextFromString("sidwap"))
		if err != nil {
			return err
		}
		if err := cookie.SetValue(legacy.Text{}); err != nil {
			return err
		}
	}
	if c.Input.Action == "redirect" {
		if err := h.Write(legacy.TextFromString("before")); err != nil {
			return err
		}
		var target legacy.Text
		if c.Input.Target != nil {
			target = legacy.TextFromString(*c.Input.Target)
		}
		return h.Redirect(target)
	}
	text := append(legacy.TextFromString("a<&>\u4e2d"), 0xd800, 'b')
	if c.Input.Action == "null-write" {
		text = nil
	}
	if err := h.Write(text); err != nil {
		return err
	}
	if strings.Contains(c.Input.Action, "clear") {
		h.context.Writer.Header().Add("X-Probe", "preserved")
		if strings.HasPrefix(c.Input.Action, "flush") {
			if err := h.Flush(); err != nil {
				return err
			}
			if err := h.Write(legacy.TextFromString("discard-after-flush")); err != nil {
				return err
			}
		}
		if err := h.Clear(); err != nil {
			return err
		}
		if c.Input.Action != "clear-empty" {
			if err := h.Write(legacy.TextFromString("kept\u4e2d")); err != nil {
				return err
			}
		}
		if strings.HasSuffix(c.Input.Action, "-end") {
			return h.End()
		}
		return h.Complete()
	}
	if strings.HasPrefix(c.Input.Action, "flush") {
		if err := h.Flush(); err != nil {
			return err
		}
		if c.Input.Action == "flush-content-type" {
			return h.setResponse(auth.WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString("text/plain")})
		}
		if err := h.Write(legacy.TextFromString("after")); err != nil {
			return err
		}
	}
	if c.Input.Action == "end" || c.Input.Action == "prepare-end" {
		return h.End()
	}
	return h.Complete()
}

func TestWAPHomepageHTTPActualHostedResponseCorpus(t *testing.T) {
	exact, pending := 0, 0
	for i, c := range readOriginalHomepageHTTP(t) {
		if c.Input.Group != "response" {
			continue
		}
		h, w := homepageHTTPForTest(homepageHTTPOriginalRequest(c), WAPHomepageHTTPOptions{})
		err := runHomepageHTTPResponseCase(h, c)
		body, decodeErr := base64.StdEncoding.DecodeString(c.Body)
		if decodeErr != nil {
			t.Fatal(decodeErr)
		}
		if c.Terminal != nil && *c.Terminal != "System.Threading.ThreadAbortException" {
			pending++
			var original *WAPHomepageHTTPOriginalError
			if !errors.As(err, &original) || !errors.Is(err, ErrWAPHomepageHTTPPending) || original.Type != *c.Terminal {
				t.Fatal("original exception/error-page domain was hidden", i, err)
			}
			if c.Input.Action == "flush-content-type" {
				if !h.committed || h.ended || !bytes.HasPrefix(body, w.Body.Bytes()) || w.Body.Len() == 0 || w.Code != c.Status {
					t.Fatal("already-sent response was discarded", i, err)
				}
			} else if c.Input.Action == "redirect" && c.Input.Target == nil {
				if h.committed || h.ended || string(utf16ForHomepageTest(h.buffer)) != "before" {
					t.Fatal("Redirect(null) changed state before its original argument error", i, err)
				}
			} else {
				t.Fatal("unknown original pending domain", i)
			}
			continue
		}
		exact++
		if c.Terminal == nil && err != nil || c.Terminal != nil && !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Fatal("actual response termination differs", i, err)
		}
		wantHeaders := make(http.Header)
		for _, header := range c.Headers {
			wantHeaders.Add(header.Name, header.Value)
		}
		if w.Code != c.Status || !reflect.DeepEqual(w.Header(), wantHeaders) || !bytes.Equal(w.Body.Bytes(), body) || !w.Flushed || !h.ended {
			t.Fatalf("actual hosted response differs at %d: status=%d want=%d header=%v want=%v body=%q want=%q", i, w.Code, c.Status, w.Header(), wantHeaders, w.Body.Bytes(), body)
		}
		if strings.HasPrefix(c.Input.Action, "cookie") {
			cookie, err := h.RequestCookie(legacy.TextFromString("sidwap"))
			if err != nil || cookie == nil {
				t.Fatal("response mutation replaced request Cookie container", i, err)
			}
			value, err := cookie.Value()
			if err != nil || value.String() != "request-old" {
				t.Fatal("Response.Cookie.Value leaked into Request.Cookie.Value", i, err)
			}
		}
	}
	if exact != 14 || pending != 2 {
		t.Fatal("original response corpus reduced", exact, pending)
	}
	t.Log("14 actual hosted response bytes/header/terminal cases match; 2 original error-page domains remain explicit pending, including partial-output preservation after Flush")
}

func utf16ForHomepageTest(value legacy.Text) []byte { return []byte(string(utf16.Decode(value))) }

// Real TCP/Gin transport verifies the implemented emission/termination edge;
// the test route is not registered in Router and is not a mock homepage.
func TestWAPHomepageHTTPGinSocketEmission(t *testing.T) {
	engine := gin.New()
	engine.GET("/Probe.aspx", func(c *gin.Context) {
		h := NewWAPHomepageHTTP(c, WAPHomepageHTTPOptions{})
		if err := h.setResponse(auth.WAPResponseProperty{Name: "ContentType", Text: legacy.TextFromString("text/html; charset=utf-8")}); err != nil {
			t.Error(err)
			return
		}
		var err error
		if c.Request.URL.RawQuery == "redirect" {
			err = h.Redirect(legacy.TextFromString("next.aspx?x=\u4e2d\u6587"))
		} else {
			err = h.Write(append(legacy.TextFromString("a<&>\u4e2d"), 0xd800, 'b'))
			if err == nil {
				err = h.End()
			}
		}
		if !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Error("real Gin emission did not terminate", err)
			return
		}
		// A caller cannot add a second success body after this terminal result.
		if err := h.Write(legacy.TextFromString("must-not-appear")); !errors.Is(err, ErrWAPHomepageResponseEnded) {
			t.Error("ended response accepted extra body", err)
		}
	})
	server := httptest.NewServer(engine)
	defer server.Close()
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, c := range readOriginalHomepageHTTP(t) {
		query := ""
		if c.Input.Action == "end" {
			query = "end"
		} else if c.Input.Action == "redirect" && c.Input.Target != nil && *c.Input.Target == "next.aspx?x=\u4e2d\u6587" {
			query = "redirect"
		} else {
			continue
		}
		response, err := client.Get(server.URL + "/Probe.aspx?" + query)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		expected, decodeErr := base64.StdEncoding.DecodeString(c.Body)
		if err != nil || decodeErr != nil || !bytes.Equal(body, expected) || response.StatusCode != c.Status {
			t.Fatal("actual TCP/Gin body/status differ from hosted emission", err, decodeErr)
		}
		for _, header := range c.Headers {
			if response.Header.Get(header.Name) != header.Value {
				t.Fatal("actual TCP/Gin application header differs", header.Name, response.Header.Get(header.Name), header.Value)
			}
		}
	}
}

type homepageCountingReader struct {
	calls int
	err   error
}

func (r *homepageCountingReader) Read([]byte) (int, error) {
	r.calls++
	if r.err != nil {
		return 0, r.err
	}
	return 0, io.EOF
}

func TestWAPHomepageHTTPBindIsLazyAndRetainsReceivers(t *testing.T) {
	body := &homepageCountingReader{}
	r := httptest.NewRequest(http.MethodPost, "http://wap.test:8080/Probe.aspx?siteid=1000", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h, w := homepageHTTPForTest(r, WAPHomepageHTTPOptions{RequestValue: func(values legacy.RequestValues, name legacy.Text) (legacy.Text, error) {
		return values.GetRequestValue(name.String(), legacy.InputFilter{}, false)
	}})
	state := auth.NewWAPHomepageState()
	state.SiteID = legacy.TextFromString("1000")
	steps := h.Bind(auth.WAPHomepageSteps{Page: auth.WAPLiveIndexSteps{WebTemplate: &auth.WAPLiveIndexWebSteps{}}}, state)
	first, err := steps.Input.Source.Request()
	second, secondErr := steps.Class.Request()
	response, responseErr := steps.Body.Response()
	again, againErr := steps.Body.Response()
	if err != nil || secondErr != nil || responseErr != nil || againErr != nil || first != second || response != again || body.calls != 0 || w.Flushed {
		t.Fatal("binding eagerly consumed request or replaced live receivers")
	}
	host, err := h.ServerVariable(legacy.TextFromString("HTTP_HOST"))
	if err != nil || host.String() != "wap.test:8080" || body.calls != 0 {
		t.Fatal("server variable consumed form", err)
	}
	value, err := steps.Input.Source.RequestValue(legacy.TextFromString("siteid"))
	if err != nil || value.String() != "1000" || body.calls != 1 {
		t.Fatal("lazy original input boundary differs", err)
	}
	if _, err := steps.Page.Query(); err != nil || body.calls != 1 {
		t.Fatal("form reread during page URL", err)
	}
	if steps.Completion.Deployment != nil || steps.Input.SID.Session != nil || steps.Body.CheckSite != nil || steps.Page.Charge != nil || steps.Page.Visit != nil {
		t.Fatal("transport invented deployment/session/permission/side effects")
	}
}

func TestWAPHomepageHTTPReachedPendingAndReadFailure(t *testing.T) {
	stop := errors.New("body read boundary failed")
	body := &homepageCountingReader{err: stop}
	r := httptest.NewRequest(http.MethodPost, "http://wap.test/Probe.aspx", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	h, w := homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	for i := 0; i < 2; i++ {
		if _, err := h.Values(); !errors.Is(err, stop) {
			t.Fatal("read failure changed", err)
		}
	}
	if body.calls != 1 {
		t.Fatal("failed request body read replayed")
	}
	if err := h.setResponse(auth.WAPResponseProperty{Name: "Expires", Number: -1}); !errors.Is(err, ErrWAPHomepageHTTPPending) || w.Flushed || w.Body.Len() != 0 {
		t.Fatal("unverified response cache silently committed", err)
	}
	r = httptest.NewRequest(http.MethodGet, "http://wap.test/Probe.aspx?x=1", nil)
	r.Header.Add("Cookie", "sidwap=one")
	r.Header.Add("Cookie", "sidwap=two")
	h, _ = homepageHTTPForTest(r, WAPHomepageHTTPOptions{})
	if _, err := h.RequestCookie(legacy.TextFromString("sidwap")); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("unknown multi-header merge assumed", err)
	}
	if _, err := h.RequestValue(legacy.TextFromString("x")); !errors.Is(err, ErrWAPHomepageHTTPPending) {
		t.Fatal("missing filter replaced with success", err)
	}
}
