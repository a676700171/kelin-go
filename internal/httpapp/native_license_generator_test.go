package httpapp

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeLicenseHTTPTestProvider struct {
	configured    bool
	signError     bool
	checks, signs int
}

func (p *nativeLicenseHTTPTestProvider) LicenseGenerationConfigured(context.Context) error {
	if !p.configured {
		return auth.ErrNativeLicenseGenerationDependency
	}
	return nil
}
func (p *nativeLicenseHTTPTestProvider) CheckLicensePassword(_ context.Context, _ bool, password legacy.Text) (bool, error) {
	p.checks++
	return password.String() == "TEST-PASSWORD", nil
}
func (p *nativeLicenseHTTPTestProvider) SignLicenseMachine(context.Context, legacy.Text) ([]byte, error) {
	p.signs++
	if p.signError {
		return nil, errors.New("actual test signing error")
	}
	return []byte{1, 2, 3, 4}, nil
}
func (p *nativeLicenseHTTPTestProvider) EncryptLicenseContent(context.Context, legacy.Text) ([]byte, error) {
	return []byte{1, 2, 3, 4, 5, 6, 7, 8}, nil
}

type nativeLicenseHTTPTestJournal struct {
	count int32
	logs  int
}

func (j *nativeLicenseHTTPTestJournal) ReadLicenseGenerationCount(context.Context) int32 {
	return j.count
}
func (j *nativeLicenseHTTPTestJournal) AppendLicenseGenerationLog(context.Context, string) error {
	j.logs++
	return nil
}
func (j *nativeLicenseHTTPTestJournal) IncrementLicenseGenerationCount(context.Context) (int32, error) {
	j.count++
	return j.count, nil
}

func nativeLicenseHTTPFixture(t *testing.T) (NativeLicenseGeneratorService, *nativeLicenseHTTPTestProvider, *nativeLicenseHTTPTestJournal) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 11, 19, 2, 0, 0, 0, time.FixedZone("test", 8*3600)) }
	sessions, err := NewASPNETSessionStore(20*time.Minute, now, func() (string, error) { return "abcdefghijklmnopqrstuvwx", nil })
	if err != nil {
		t.Fatal(err)
	}
	p, j := &nativeLicenseHTTPTestProvider{configured: true}, &nativeLicenseHTTPTestJournal{}
	return NativeLicenseGeneratorService{Generation: auth.NativeLicenseGenerationService{Provider: p, Journal: j, Now: now}, Sessions: sessions}, p, j
}

func nativeLicenseHTTPForm() url.Values {
	return url.Values{"btnGenerate": {"generate"}, "txtDomain": {"  example.test  "}, "txtMachineCode": {" MACHINE "}, "ddlVersion": {"3"}, "txtLicenseId": {""}, "txtAuthPassword": {" TEST-PASSWORD "}, "hfGeneratedLicense": {"untrusted-hidden-code"}}
}
func nativeLicenseHTTPPost(form url.Values) *http.Request {
	r := httptest.NewRequest(http.MethodPost, frontend.LicenseGeneratorPath, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return r
}

func TestNativeLicenseHTTPInitialStandaloneFormAndOriginalIP(t *testing.T) {
	s, p, j := nativeLicenseHTTPFixture(t)
	j.count = -3
	r := httptest.NewRequest(http.MethodGet, frontend.LicenseGeneratorPath+"?txtDomain=ignored&txtAuthPassword=ignored", nil)
	r.Header.Set("X-Forwarded-For", " 198.51.100.9 , 127.0.0.1")
	got, err := s.LoadLicenseGeneratorPage(context.Background(), r)
	if err != nil || got.Status != http.StatusOK || got.View.Outcome != frontend.LicenseGeneratorForm || got.View.Form.Version != "3" || got.View.Form.Domain != "" || got.View.Stats.CurrentIP != "198.51.100.9" || got.View.Stats.GenerationCount != "-3" || len(got.SetCookies) != 0 || p.checks != 0 {
		t.Fatal("initial original standalone form/IP/count changed", got, err)
	}
	if err := frontend.ValidateLicenseGeneratorView(got.View); err != nil {
		t.Fatal("real signed count did not satisfy the frontend ABI", err)
	}
	r.Header.Set("X-Forwarded-For", " ")
	if nativeLicenseRequestIP(r) != "\u672a\u77e5IP" {
		t.Fatal("empty first XFF did not preserve original unknown IP")
	}
}

func TestNativeLicenseHTTPFormOnlyGenerationAndSameSessionCount(t *testing.T) {
	s, _, j := nativeLicenseHTTPFixture(t)
	form := nativeLicenseHTTPForm()
	r := nativeLicenseHTTPPost(form)
	got, err := s.LoadLicenseGeneratorPage(context.Background(), r)
	if err != nil || got.View.Outcome != frontend.LicenseGeneratorGenerated || got.View.Receipt == nil || got.View.Receipt.Domain != "example.test" || got.View.Form.Domain != "  example.test  " || got.View.Receipt.LicenseID != "10487" || got.View.Form.GeneratedLicense == "untrusted-hidden-code" || got.View.Receipt.License != got.View.Form.GeneratedLicense || len(got.SetCookies) != 1 || j.count != 1 {
		t.Fatal("original controls/default/hidden source/session changed", got, err)
	}
	if err := frontend.ValidateLicenseGeneratorView(got.View); err != nil {
		t.Fatal(err)
	}
	response := &http.Response{Header: http.Header{"Set-Cookie": got.SetCookies}}
	cookies := response.Cookies()
	if len(cookies) != 1 {
		t.Fatal("missing actual session cookie")
	}
	r = nativeLicenseHTTPPost(form)
	r.AddCookie(cookies[0])
	got, err = s.LoadLicenseGeneratorPage(context.Background(), r)
	if err != nil || got.View.Stats.GenerationCount != "1" || j.logs != 2 || len(got.SetCookies) != 0 {
		t.Fatal("same Generated session was counted twice", got, err)
	}
}

func TestNativeLicenseHTTPRejectedPasswordAndInertSubmittedHidden(t *testing.T) {
	s, p, j := nativeLicenseHTTPFixture(t)
	form := nativeLicenseHTTPForm()
	form.Set("txtAuthPassword", "wrong")
	r := nativeLicenseHTTPPost(form)
	r.URL.RawQuery = "txtAuthPassword=TEST-PASSWORD"
	got, err := s.LoadLicenseGeneratorPage(context.Background(), r)
	if err != nil || got.View.Outcome != frontend.LicenseGeneratorError || got.View.Receipt != nil || got.View.Form.GeneratedLicense != "untrusted-hidden-code" || len(got.SetCookies) != 0 || j.count != 0 || j.logs != 0 || p.signs != 0 {
		t.Fatal("query/hidden/password rejection produced a receipt or effects", got, err)
	}
	form.Del("btnGenerate")
	form.Set("txtAuthPassword", "TEST-PASSWORD")
	got, err = s.LoadLicenseGeneratorPage(context.Background(), nativeLicenseHTTPPost(form))
	if err != nil || got.View.Outcome != frontend.LicenseGeneratorForm || j.logs != 0 {
		t.Fatal("POST without original button generated a code", got, err)
	}
}

func TestNativeLicenseHTTPConfiguredCryptoFailureVersusMissingProvider(t *testing.T) {
	s, p, j := nativeLicenseHTTPFixture(t)
	p.signError = true
	got, err := s.LoadLicenseGeneratorPage(context.Background(), nativeLicenseHTTPPost(nativeLicenseHTTPForm()))
	if err != nil || got.View.Outcome != frontend.LicenseGeneratorGenerated || got.View.Receipt == nil || got.View.Receipt.License != "RSA\u7b7e\u540d\u751f\u6210\u5931\u8d25" || j.count != 1 || j.logs != 1 {
		t.Fatal("actual configured failure did not keep original outer display/log/count", got, err)
	}
	if err := frontend.ValidateLicenseGeneratorView(got.View); err != nil {
		t.Fatal("frontend reclassified the original returned error string", err)
	}
	s, p, j = nativeLicenseHTTPFixture(t)
	p.configured = false
	got, err = s.LoadLicenseGeneratorPage(context.Background(), nativeLicenseHTTPPost(nativeLicenseHTTPForm()))
	if !errors.Is(err, auth.ErrNativeLicenseGenerationDependency) || got.View.Outcome == frontend.LicenseGeneratorGenerated || got.View.Receipt != nil || p.signs != 0 || j.logs != 0 || j.count != 0 {
		t.Fatal("missing configuration was falsely shown as executed generation", got, err)
	}
}
