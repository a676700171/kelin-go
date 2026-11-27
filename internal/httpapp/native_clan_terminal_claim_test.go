package httpapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"kelin-go/internal/frontend"
)

// This fixture tests only the backend source lease. It is deliberately not
// presented as a valid original terminal shell or frontend rendering proof.
func nativeClanTerminalClaimTestInput() (frontend.ClanTerminalView, *frontend.ClanTerminalDocument) {
	expected := &frontend.ClanTerminalDocument{Template: "unit-fixture: complete document supplied by source", Values: map[string]string{"tip": "original tip"}, Lists: map[string][]frontend.HomepageItem{}, RefreshContent: "source-owned-refresh"}
	terminal := frontend.ClanTerminalView{PageContext: frontend.PageContext{SiteID: "1000", ClassID: "0"}, Page: frontend.ClanQuit, Kind: frontend.ClanTerminalTip, SourceVersion: "2", Title: "original title", Content: &frontend.HomepageContent{Template: "unit-fixture: ledger", Values: map[string]string{}, Lists: map[string][]frontend.HomepageItem{}}, Source: &frontend.ClanTerminalSource{Mode: frontend.ClanTipDirect, SourceConfirmed: true, RawInput: "unit-fixture: source assembly", ExpectedDocument: expected}, TerminalConfirmed: true, OriginalPresentationConfirmed: true}
	return terminal, nativeClanCloneTerminalDocument(expected)
}

func TestNativeClanTerminalClaimExactlyOnceAndClonesPreparedProvider(t *testing.T) {
	s := &NativeClanService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/user_out.html?id=3", nil)
	terminal, actual := nativeClanTerminalClaimTestInput()
	if err := s.bindClanTerminalDocument(r, terminal, actual); err != nil {
		t.Fatal(err)
	}
	actual.Values["tip"] = "mutated provider"
	actual.RefreshContent = "invented later timer"
	claimed, err := s.ClaimClanTerminalDocument(r.Context(), r, terminal)
	if err != nil || claimed.Values["tip"] != "original tip" || claimed.RefreshContent != "source-owned-refresh" {
		t.Fatal(claimed, err)
	}
	if repeated, err := s.ClaimClanTerminalDocument(r.Context(), r, terminal); err == nil || repeated != nil {
		t.Fatal("repeated claim admitted")
	}
}

func TestNativeClanTerminalClaimRejectsCrossRequestContextAndSource(t *testing.T) {
	for _, mismatch := range []string{"request", "context", "raw-input", "url", "timer"} {
		s := &NativeClanService{}
		r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/user_out.html?id=3", nil)
		terminal, actual := nativeClanTerminalClaimTestInput()
		if err := s.bindClanTerminalDocument(r, terminal, actual); err != nil {
			t.Fatal(err)
		}
		request, ctx := r, r.Context()
		view := nativeClanCloneTerminalView(terminal)
		switch mismatch {
		case "request":
			request = r.Clone(r.Context())
		case "context":
			ctx = context.Background()
		case "raw-input":
			view.Source.RawInput = "other source"
		case "url":
			request.URL.RawQuery = "id=4"
		case "timer":
			view.Source.ExpectedDocument.RefreshContent = "invented timer"
		}
		if document, err := s.ClaimClanTerminalDocument(ctx, request, view); err == nil || document != nil {
			t.Fatal(mismatch, "mismatched claim admitted")
		}
	}
}

func TestNativeClanTerminalSourceExpectationCannotAliasActualProjection(t *testing.T) {
	s := &NativeClanService{}
	r := httptest.NewRequest(http.MethodGet, "http://fixture.test/clan/user_out.html", nil)
	terminal, actual := nativeClanTerminalClaimTestInput()
	if err := s.bindClanTerminalDocument(r, terminal, terminal.Source.ExpectedDocument); err == nil {
		t.Fatal("actual pointer became source expectation")
	}
	actual.Values = terminal.Source.ExpectedDocument.Values
	if err := s.bindClanTerminalDocument(r, terminal, actual); err == nil {
		t.Fatal("actual map became source expectation")
	}
}

func TestNativeClanPasswordTerminalExcludesNAndCredentialsButKeepsQueryGoAndSID(t *testing.T) {
	for _, name := range []string{"n", "N", "needpassword", "PASSWORD", "passwd", "logpass", "changePW"} {
		terminal, _ := nativeClanTerminalClaimTestInput()
		terminal.Kind = frontend.ClanTerminalPassword
		terminal.Source.Mode = frontend.ClanPasswordDirect
		terminal.Password = &frontend.ClanPasswordForm{Outcome: frontend.ClanPasswordRequired, ActionURL: "/clan/user_out.html", SID: terminal.SID, QueryFields: []frontend.NativeHiddenField{{Name: name, Value: "excluded"}}}
		if nativeClanTerminalClaimShape(terminal) {
			t.Fatal("credential query field admitted", name)
		}
	}
	terminal, _ := nativeClanTerminalClaimTestInput()
	terminal.Kind = frontend.ClanTerminalPassword
	terminal.Source.Mode = frontend.ClanPasswordDirect
	terminal.Password = &frontend.ClanPasswordForm{Outcome: frontend.ClanPasswordRequired, ActionURL: "/clan/user_out.html", SID: terminal.SID, QueryFields: []frontend.NativeHiddenField{{Name: "go", Value: "original-query-go"}, {Name: "sid", Value: "query-owned-SID"}}}
	if !nativeClanTerminalClaimShape(terminal) {
		t.Fatal("genuine query go/separate SID rejected")
	}
}
