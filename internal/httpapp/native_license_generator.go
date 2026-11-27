package httpapp

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type NativeLicenseGeneratorService struct {
	Generation auth.NativeLicenseGenerationService
	Sessions   *ASPNETSessionStore
}

var _ frontend.LicenseGeneratorPageService = NativeLicenseGeneratorService{}

func nativeLicenseRequestIP(r *http.Request) string {
	ip := r.Header.Get("X-Forwarded-For")
	if ip != "" {
		ip = legacy.TextFromString(strings.Split(ip, ",")[0]).Trim().String()
	} else {
		ip = r.RemoteAddr
		if host, _, err := net.SplitHostPort(ip); err == nil {
			ip = host
		}
	}
	if ip == "" {
		return "\u672a\u77e5IP"
	}
	return ip
}

func nativeLicenseVersionOption(version string) bool {
	return version == "0" || version == "1" || version == "3" || version == "5"
}

func (s NativeLicenseGeneratorService) LoadLicenseGeneratorPage(ctx context.Context, r *http.Request) (result frontend.LicenseGeneratorResult, err error) {
	if ctx == nil || r == nil || r.URL == nil || r.URL.Path != frontend.LicenseGeneratorPath ||
		r.Method != http.MethodGet && r.Method != http.MethodPost || s.Sessions == nil || s.Generation.Journal == nil || s.Generation.Now == nil {
		return result, auth.ErrNativeLicenseGenerationDependency
	}
	if r.Method == http.MethodGet {
		if cookie, e := r.Cookie(ASPNETSessionCookieName); e == nil {
			session, _, e := s.Sessions.Open(&cookie.Value)
			if e != nil {
				return result, e
			}
			unlock := session.LockRequest()
			defer unlock()
		}
	}
	view := frontend.LicenseGeneratorView{
		Outcome: frontend.LicenseGeneratorForm,
		Stats:   frontend.LicenseGeneratorStats{GenerationCount: strconv.FormatInt(int64(s.Generation.Journal.ReadLicenseGenerationCount(ctx)), 10), CurrentIP: nativeLicenseRequestIP(r)},
		Form:    frontend.LicenseGeneratorFormDisplay{ActionURL: frontend.LicenseGeneratorPath, Version: "3"},
	}
	result.Status = http.StatusOK
	if r.Method == http.MethodGet {
		result.View = view
		return result, nil
	}
	var body []byte
	if r.Body != nil {
		body, err = io.ReadAll(io.LimitReader(r.Body, maxLegacyFormSize+1))
		if err != nil || len(body) > maxLegacyFormSize {
			return result, errors.Join(err, auth.ErrNativeLicenseGenerationDependency)
		}
	}
	// Original standalone HTML controls read only Form, never Query/SID.
	values, err := legacy.ParseRequestValues("", body, "utf-8")
	if err != nil {
		return result, err
	}
	raw := func(name string) legacy.Text { return nativeRelationsText(values.Form.Get(name)) }
	view.Form.Domain, view.Form.MachineCode = raw("txtDomain").String(), raw("txtMachineCode").String()
	view.Form.LicenseID, view.Form.GeneratedLicense = raw("txtLicenseId").String(), raw("hfGeneratedLicense").String()
	if version := raw("ddlVersion").String(); version != "" {
		if !nativeLicenseVersionOption(version) {
			return result, auth.ErrNativeLicenseGenerationDependency
		}
		view.Form.Version = version
	}
	clicked := values.Form.Get("btnGenerate") != nil
	if !clicked {
		result.View = view
		return result, nil
	}
	var cookie *string
	if c, e := r.Cookie(ASPNETSessionCookieName); e == nil {
		cookie = &c.Value
	}
	session, emit, err := s.Sessions.Open(cookie)
	if err != nil {
		return result, err
	}
	unlock := session.LockRequest()
	defer unlock()
	agents := r.Header.Values("User-Agent")
	generated, err := s.Generation.Generate(ctx, auth.NativeLicenseGenerationInput{
		Domain: raw("txtDomain"), MachineCode: raw("txtMachineCode"), LicenseID: raw("txtLicenseId"),
		VersionID: view.Form.Version, Password: raw("txtAuthPassword"),
	}, auth.NativeLicenseGenerationMetadata{
		IP: view.Stats.CurrentIP, UserAgent: strings.Join(agents, ","), UserAgentMissing: len(agents) == 0,
		Session: auth.NativeLicenseGenerationSession{
			Generated: func() (bool, error) {
				value, present := session.GetText("Generated")
				return present && value != nil, nil
			},
			MarkGenerated: func() error {
				if !session.SetString("Generated", "true") {
					return auth.ErrNativeLicenseGenerationDependency
				}
				return nil
			},
		},
	})
	if err != nil {
		result.View = view
		return result, err
	}
	view.Outcome = frontend.LicenseGeneratorOutcome(generated.Outcome)
	view.Message = generated.Message
	view.Stats.GenerationCount = strconv.FormatInt(int64(generated.Count), 10)
	if generated.Outcome == "GENERATED" {
		view.Form.GeneratedLicense = generated.License
		view.Receipt = &frontend.LicenseGeneratorReceipt{Domain: generated.Domain, MachineCode: generated.MachineCode, Version: generated.VersionID, LicenseID: generated.LicenseID, License: generated.License, Length: len(legacy.TextFromString(generated.License))}
	}
	if emit && generated.SessionAccessed {
		header, e := ASPNETSessionCookieHeader(session.ID())
		if e != nil {
			return result, e
		}
		result.SetCookies = []string{header}
	}
	result.View = view
	return result, nil
}
