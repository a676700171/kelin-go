package httpapp

import (
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

func TestNativeWAPLinkChromeOwnerReadsFinalEngineAcrossFlowCopies(t *testing.T) {
	x := legacy.TextFromString
	owner := &nativeWAPLinkChromeOwner{}
	flow := LegacyFlow{WAPReferenceNativePageURL: nativeWAPLinkHomepageURL, WAPLinkChromeOwner: owner}
	copy := flow
	input := x(`<A CLASS="keep&amp;raw" HREF="/waplogin.aspx?siteid=1000">login</A><form id="search-form" method="get" action="/bbs/book_search.aspx?siteid=1000"><input name="key"></form>`)
	base := auth.WAPHomepageSteps{}
	base.Page.Top = func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return input, nil }
	bound := copy.bindNativeWAPLinkChrome(base)
	w := &auth.WAPWMLContext{HTTPStart: x("http://example.test/")}
	before, err := bound.Page.Top(x("title"), w)
	if err != nil || before.String() != input.String() {
		t.Fatal("unbound owner changed source", err)
	}
	engine := gin.New()
	owner.engine = engine
	// Owners registered after the flow was copied must be visible at request time.
	engine.GET(frontend.LoginPath, func(*gin.Context) {})
	engine.GET(frontend.SearchPath, func(*gin.Context) {})
	after, err := bound.Page.Top(x("title"), w)
	if err != nil || !strings.Contains(after.String(), `HREF="/waplogin.html?siteid=1000"`) ||
		!strings.Contains(after.String(), `action="/bbs/book_search.html?siteid=1000"`) ||
		!strings.Contains(after.String(), `CLASS="keep&amp;raw"`) {
		t.Fatal("final owners or raw markup lost", after.String(), err)
	}
}
