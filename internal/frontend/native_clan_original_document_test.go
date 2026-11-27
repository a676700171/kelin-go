package frontend

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// AUTHORED_NOTRUN. This fixture exercises the real complete-source codec and
// frontend Claim contract, not SQL, culture equivalence or live installation.
func clanOriginalPasswordFixture(t *testing.T, mode ClanTerminalMode, doctype string) (ClanTerminalView, *ClanTerminalDocument) {
	t.Helper()
	v := clanTerminalFixture(t, ClanTerminalPassword, "3", mode)
	body, err := clanTerminalBody(v)
	if err != nil {
		t.Fatal(err)
	}
	source := doctype + `<html><head><title>actual source title</title><meta http-equiv="refresh" content="4;url=/clan/setclan.html?siteid=1"><style>.original-shell{color:#123}</style><script>window.originalTerminal=true;</script></head><body onload="window.originalLoaded=true"><section class="original-shell"><header>actual custom header</header>` + ClanOriginalBodyStart + body + ClanOriginalBodyEnd + `<footer>actual custom footer</footer></section></body></html>`
	v.Source.RawInput = source
	v.Source.ExpectedDocument, err = PrepareClanOriginalTerminalExpectation(v, source, "4;url=/clan/setclan.html?siteid=1")
	if err != nil {
		t.Fatal(err)
	}
	actual, err := MigrateClanOriginalTerminalDocument(v, source, "4;url=/clan/setclan.html?siteid=1")
	if err != nil {
		t.Fatal(err)
	}
	if actual == v.Source.ExpectedDocument || actual.Original == v.Source.ExpectedDocument.Original || !reflect.DeepEqual(actual, v.Source.ExpectedDocument) {
		t.Fatal("source/actual preparation was not independent")
	}
	return v, actual
}

type clanOriginalPreparedService struct {
	view     ClanTerminalView
	document *ClanTerminalDocument
	request  *http.Request
	claims   int
}

func (s *clanOriginalPreparedService) ResolveClanPage(context.Context, *http.Request, ClanPageKind) (ClanPageResult, error) {
	return ClanPageResult{}, errors.New("prepared terminal does not repeat Resolve")
}
func (s *clanOriginalPreparedService) ConvertClanBody(context.Context, *http.Request, ClanBodyInput) (*HomepageContent, error) {
	return nil, errors.New("prepared terminal does not repeat source conversion")
}
func (s *clanOriginalPreparedService) ClaimClanTerminalDocument(ctx context.Context, r *http.Request, v ClanTerminalView) (*ClanTerminalDocument, error) {
	s.claims++
	if r != s.request || ctx != r.Context() || s.claims != 1 || !reflect.DeepEqual(v, s.view) {
		return nil, errors.New("changed/reused source claim")
	}
	return CloneClanTerminalDocument(s.document), nil
}

func TestClanOriginalPasswordRetainsCompleteShellDirectAndWEB(t *testing.T) {
	for _, mode := range []ClanTerminalMode{ClanPasswordDirect, ClanPasswordWebView} {
		v, actual := clanOriginalPasswordFixture(t, mode, "<!DOCTYPE html>")
		request := httptest.NewRequest(http.MethodPost, "/clan/setclan.html", nil)
		service := &clanOriginalPreparedService{view: v, document: actual, request: request}
		var out bytes.Buffer
		if err := RenderClanTerminal(&out, request, service, v); err != nil {
			t.Fatal(mode, err)
		}
		for _, want := range []string{`<!DOCTYPE html>`, `<title>actual source title</title>`, `<style>.original-shell{color:#123}</style>`, `<script>window.originalTerminal=true;</script>`, `onload="window.originalLoaded=true"`, `<section class="original-shell">`, `actual custom header`, `actual custom footer`, `content="4;url=/clan/setclan.html?siteid=1"`} {
			if !strings.Contains(out.String(), want) {
				t.Fatal("original shell lost", want)
			}
		}
		if service.claims != 1 || strings.Contains(out.String(), "kl-native-main") || strings.Contains(out.String(), `data-native-slot="header"`) {
			t.Fatal("source replaced by generic wrapper")
		}
		if err := RenderClanTerminal(&bytes.Buffer{}, request, service, v); err == nil {
			t.Fatal("claim reused")
		}
	}
}

func TestClanOriginalNoInventedDoctypeOrMetaPosition(t *testing.T) {
	v, actual := clanOriginalPasswordFixture(t, ClanPasswordDirect, "")
	if strings.Contains(actual.Original.Source, "<!DOCTYPE") || strings.Contains(actual.Original.Source, "<!doctype") {
		t.Fatal("doctype invented")
	}
	baseline, _, err := renderClanOriginalSourceExpectation(v, v.Source.ExpectedDocument)
	if err != nil {
		t.Fatal(err)
	}
	if err = validateClanOriginalExpected(baseline, v, actual.RefreshContent); err != nil {
		t.Fatal("actual refresh need not be final head element", err)
	}
}

func TestClanOriginalClaimRejectsChangedFullShell(t *testing.T) {
	v, actual := clanOriginalPasswordFixture(t, ClanPasswordWebView, "<!DOCTYPE html>")
	baseline, _, err := renderClanOriginalSourceExpectation(v, v.Source.ExpectedDocument)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct{ old, new string }{{"actual source title", "different title"}, {"color:#123", "color:#999"}, {"window.originalTerminal=true", "window.originalTerminal=false"}, {"actual custom footer", "changed footer"}, {"4;url=", "8;url="}, {"original-shell", "replacement-shell"}} {
		changed := strings.Replace(string(baseline), change.old, change.new, 1)
		if err := validateClanOriginalClaim([]byte(changed), baseline, v, actual.RefreshContent); err == nil {
			t.Fatal("changed full shell accepted", change.old)
		}
	}
	clone := CloneClanTerminalDocument(actual)
	clone.Original.Body = "changed"
	if actual.Original.Body == clone.Original.Body || validateClanOriginalTerminalDocument(clone) == nil {
		t.Fatal("program clone shared or unvalidated")
	}
}

func TestClanOriginalSourceCannotLoseMoveOrRepeatBodyBoundary(t *testing.T) {
	v, actual := clanOriginalPasswordFixture(t, ClanPasswordDirect, "")
	for _, source := range []string{strings.Replace(actual.Original.Source, ClanOriginalBodyStart, "", 1), strings.Replace(actual.Original.Source, ClanOriginalBodyStart, ClanOriginalBodyStart+ClanOriginalBodyStart, 1), `<html><body>` + ClanOriginalBodyStart + `<section>` + actual.Original.Body + ClanOriginalBodyEnd + `</section></body></html>`} {
		if _, err := PrepareClanOriginalTerminalExpectation(v, source, actual.RefreshContent); err == nil {
			t.Fatal("uncertain boundary accepted")
		}
	}
	changed := strings.Replace(actual.Original.Source, `name="needpassword" class="txt" value=""`, `name="needpassword" class="txt" value="fixture-secret"`, 1)
	if _, err := PrepareClanOriginalTerminalExpectation(v, changed, actual.RefreshContent); err == nil {
		t.Fatal("prefilled password reflected")
	}
}
