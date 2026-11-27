package auth

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
	"kelin-go/internal/licensing"
)

func TestWAPSelfFunctionFollowsActualSignedAuthorization(t *testing.T) {
	text := legacy.TextFromString
	now := time.Date(2026, 11, 1, 12, 0, 0, 0, legacy.Shanghai())
	for _, condition := range []string{"valid", "website-only", "other-host", "other-site", "expired", "revoked", "deactivated"} {
		t.Run(condition, func(t *testing.T) {
			a, err := licensing.OpenAuthority(filepath.Join(t.TempDir(), "self.json"), "", true)
			if err != nil {
				t.Fatal(err)
			}
			features := []string{"bbs"}
			if condition == "website-only" {
				features = []string{"website"}
			}
			claims, code, err := a.Issue(licensing.IssueInput{
				Domain: "wap.site.test", SiteID: 1000, Version: "3", Features: features,
				ExpiresAt: now.Add(time.Hour).Unix(), RequestID: strings.Repeat("b", 32),
			}, now)
			if err != nil {
				t.Fatal(err)
			}
			if err := a.Activate(code, "wap.site.test", 1000, now); err != nil {
				t.Fatal(err)
			}
			deployment, err := ReadWAPSelfDeployment(a, "wap.site.test:8080", now)
			if err != nil {
				t.Fatal(err)
			}
			s := NewWAPHomepageState()
			s.SiteID = text("1000")
			s.Site = &bodyTestModel{Text: map[string]legacy.Text{"sitename": text("site")}}
			s.Class.Name, s.Class.ParentID = text("forum"), 19
			host, clock := "wap.site.test:8080", now
			steps := WAPSelfAuthorizationSteps{
				Request: func() (*WAPLoadInputRequest, error) {
					return &WAPLoadInputRequest{ServerVariables: func() (*WAPLoadInputVariables, error) {
						return &WAPLoadInputVariables{Get: func(name legacy.Text) (legacy.Text, error) {
							if name.String() != "HTTP_HOST" {
								t.Fatal("authorization read unrelated request data", name)
							}
							return text(host), nil
						}}, nil
					}}, nil
				},
				Clock: func() (time.Time, error) { return clock, nil }, Model: defaultsModelSteps(),
			}
			if err := ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || !s.SelfAuthorization.Active {
				t.Fatal("actual signed grant did not activate", err)
			}
			var wantReason error
			switch condition {
			case "other-host":
				host, wantReason = "other.site.test:8080", licensing.ErrSelfBinding
			case "other-site":
				s.SiteID, wantReason = text("2000"), licensing.ErrSelfBinding
			case "expired":
				clock, wantReason = now.Add(time.Hour), licensing.ErrSelfExpired
			case "revoked":
				if err := a.Revoke(claims.ID, now); err != nil {
					t.Fatal(err)
				}
				wantReason = licensing.ErrSelfRevoked
			case "deactivated":
				if err := a.Deactivate(); err != nil {
					t.Fatal(err)
				}
				wantReason = licensing.ErrSelfUnknown
			}
			// Reuse the previously active frame to detect stale feature grants.
			if err := ApplyWAPSelfAuthorization(s, deployment, steps); err != nil || !errors.Is(s.SelfAuthorization.Reason, wantReason) {
				t.Fatal("live signed grant was not rechecked", err, s.SelfAuthorization.Reason)
			}
			stop := errors.New("Response.End")
			tips := 0
			gate := WAPCheckFunctionSteps{
				IndexOf: func(source, value legacy.Text) (int, error) {
					return strings.Index(source.String(), value.String()), nil
				},
				Registration: func() (legacy.Text, error) {
					t.Fatal("page two read trial registration")
					return nil, nil
				},
				GetLang: func(message legacy.Text) (legacy.Text, error) { return GetWAPLang(message, text("2")) },
				ShowTip: func(message, back legacy.Text) error {
					tips++
					if message.String() != "No such function" || back.String() != "wapindex.aspx?siteid="+s.SiteID.String()+"&amp;classid=19" {
						t.Fatal("original function denial changed", message, back)
					}
					return stop
				},
			}
			err = CheckWAPSelfFunction(s, text("bbs"), 2, gate)
			if condition == "valid" {
				if err != nil || tips != 0 || s.SelfAuthorization.Claims.ID != claims.ID {
					t.Fatal("verified bbs grant did not reach forum", err, tips)
				}
			} else if err != stop || tips != 1 {
				t.Fatal("non-bbs or invalid signed grant reached forum", condition, err, tips)
			}
			if wantReason != nil && len(s.SelfAuthorization.Claims.Features) != 0 {
				t.Fatal("invalid signed grant retained old features")
			}
		})
	}
}
