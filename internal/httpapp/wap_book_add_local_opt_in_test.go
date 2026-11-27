package httpapp

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
	"kelin-go/internal/repository"
)

func TestWAPBookAddLocalOptInScopeAndBinder(t *testing.T) {
	if bookAddNormalFlowVerified {
		t.Fatal("development access was falsely promoted to compatibility proof")
	}
	for _, c := range []struct {
		name, remote  string
		enabled, want bool
	}{
		{"disabled", "127.0.0.1:45000", false, false},
		{"ipv4", "127.0.0.1:45000", true, true},
		{"ipv6", "[::1]:45000", true, true},
		{"remote", "192.0.2.9:45000", true, false},
		{"private", "192.168.1.2:45000", true, false},
		{"hostname", "localhost:45000", true, false},
		{"missing", "", true, false},
		{"no_request", "127.0.0.1:45000", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _ := bookAddTransportHTTP(http.MethodPost, "", "")
			r, err := h.incoming()
			if err != nil {
				t.Fatal(err)
			}
			r.RemoteAddr = c.remote
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			r.Header.Set("X-Real-IP", "127.0.0.1")
			if c.name == "no_request" {
				h = nil
			}
			f := LegacyFlow{AllowUnverifiedLocalBookAdd: c.enabled}
			if got := f.bookAddNormalAllowed(h); got != c.want {
				t.Fatal("development access trusted a header, hostname or wrong instance", got)
			}
			if (LegacyFlow{}).bookAddNormalAllowed(h) {
				t.Fatal("development access leaked to another flow instance")
			}
			p := f.bindBookAddSubmit(context.Background(), nil, h, auth.WAPHomepageSteps{}, nil, auth.WAPBookAddSubmitSteps{})
			id, err := p.Add(new(int), auth.NewWAPBBSModel())
			if id != 0 || c.want && !errors.Is(err, repository.ErrWAPBBSAddStoragePending) || !c.want && !errors.Is(err, auth.ErrWAPBookAddPending) {
				t.Fatal("default Add bypassed its saved owner or disagreed with development scope", id, err)
			}
		})
	}
}

func TestWAPBookAddLocalOptInKeepsAdmissionGuards(t *testing.T) {
	ctx := context.Background()
	owner := new(repository.WAPBLLConnection)
	model := auth.NewWAPBBSModel()
	if err := newBookAddAdmission(nil, false)(ctx, owner, nil, model); !errors.Is(err, auth.ErrWAPBookAddPending) {
		t.Fatal("disabled admission no longer stops before any profile work", err)
	}
	if err := newBookAddAdmission(nil, true)(ctx, nil, nil, model); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("local access bypassed the saved owner guard", err)
	}
	if err := newBookAddAdmission(nil, true)(ctx, owner, nil, nil); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("local access bypassed the model guard", err)
	}
	model.SendMoney = 1
	if err := newBookAddAdmission(nil, true)(ctx, owner, nil, model); !errors.Is(err, auth.ErrWAPBookAddPending) {
		t.Fatal("local access bypassed the missing banklog adapter", err)
	}
	model.SendMoney = 0
	if err := newBookAddAdmission(nil, true)(ctx, owner, nil, model); !errors.Is(err, legacy.ErrCLRNullString) {
		t.Fatal("local access bypassed the saved reward profile", err)
	}
}

func TestWAPBookAddLocalOptInKeepsGuestLogin(t *testing.T) {
	f := LegacyFlow{AllowUnverifiedLocalBookAdd: true, WAPSettings: bookReplySettings(t), Sessions: bookListLifecycleSession(t, nil)}
	s := bookAddTransportState(t)
	h, w := bookAddTransportHTTP(http.MethodPost, "action=class&page=9", "action=gomod&page=2&book_title=plain&book_content=plain")
	r, err := h.incoming()
	if err != nil {
		t.Fatal(err)
	}
	r.RemoteAddr = "127.0.0.1:45000"
	renders, submits := 0, 0
	err = f.loadBookAddHTTPWithHooks(h, s, &wapBookAddHTTPHooks{
		Load: func(current *auth.WAPBookAddState, _ auth.WAPHomepageSteps, page auth.WAPBookAddPageSteps) error {
			bookAddTransportModels(current, false)
			page.ArrayPart = func(v legacy.Text, delimiter uint16, index int) (legacy.Text, error) {
				return auth.BasePageArrayPart(v, delimiter, index), nil
			}
			page.Submit = func(*auth.WAPBookAddState) error { submits++; return nil }
			return auth.LoadWAPBookAddPage(current, page)
		},
		Render: func(*auth.WAPBookAddState, render.WAPBookAddRenderSteps) (bool, error) { renders++; return false, nil },
	})
	want := "http://wap.site.test/waplogin.aspx?siteid=1000&classid=42&backurl=bbs%2fbook_view_add.aspx%3fsiteid%3d1000%26classid%3d42%26page%3d2&sid=-4-0-0-0-320"
	if err != nil || submits != 0 || renders != 0 || !h.ended || w.Code != http.StatusFound || w.Header().Get("Location") != want {
		t.Fatal("development access bypassed original guest admission", err, submits, renders, w.Code, w.Header())
	}
	bookListLifecycleLocked(t, f.Sessions, false)
}

func TestWAPBookAddLocalOptInPreservesCustomAdd(t *testing.T) {
	owner, model := new(int), auth.NewWAPBBSModel()
	for _, enabled := range []bool{false, true} {
		calls := 0
		failure := errors.New("custom Add result")
		p := (LegacyFlow{AllowUnverifiedLocalBookAdd: enabled}).bindBookAddSubmit(context.Background(), nil, nil, auth.WAPHomepageSteps{}, nil, auth.WAPBookAddSubmitSteps{
			Add: func(o any, m *auth.WAPBBSModel) (int64, error) {
				calls++
				if o != owner || m != model {
					t.Fatal("custom Add owner or model replaced")
				}
				return 7, failure
			},
		})
		if id, err := p.Add(owner, model); id != 7 || err != failure || calls != 1 {
			t.Fatal("development switch rewrote a custom Add callback", id, err, calls)
		}
	}
}
