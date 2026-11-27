package frontend

import (
	"bytes"
	"strings"
	"testing"
)

func waBaoDenialNoFormTestView(content *HomepageContent) WaBaoManagementPasswordView {
	return WaBaoManagementPasswordView{PageContext: PageContext{SiteID: "1000", SiteName: "test-only", Lang: "0"}, Page: WaBaoRebate, SourceVersion: "2", Prompt: WaBaoManagementRoleForbidden,
		DenialHomeURL: "/wapindex.html?siteid=1000",
		DenialTitle:   "actual denial", Denial: content, OriginalPromptConfirmed: true, TerminalConfirmed: true}
}

func TestWaBaoManagementDenialRejectsFormsAndIndependentControls(t *testing.T) {
	nodes := []string{`<form action="/games/waBao/rank_list_back.html" method="post"><input type="hidden" name="action" value="gomod"></form>`,
		`<input name="action" value="gomod">`, `<button>submit</button>`, `<select></select>`, `<textarea></textarea>`, `<fieldset></fieldset>`,
		`<option>choice</option>`, `<optgroup></optgroup>`, `<datalist></datalist>`, `<output></output>`, `<label>field</label>`, `<legend>form</legend>`}
	for _, source := range nodes {
		t.Run(source, func(t *testing.T) {
			v := waBaoDenialNoFormTestView(&HomepageContent{Template: source})
			if err := ValidateWaBaoManagementPasswordView(v); err == nil {
				t.Fatal("denial validation accepted a form/control")
			}
			var out bytes.Buffer
			if err := RenderWaBaoManagementPassword(&out, v); err == nil || out.Len() != 0 {
				t.Fatal("denial emitted form/control or partial page")
			}
		})
	}
}

func TestWaBaoManagementDenialPreservesSafeTextAndReturnLink(t *testing.T) {
	v := waBaoDenialNoFormTestView(&HomepageContent{Template: `<b>actual denied</b><br/><a href="/wapindex.html?siteid=1000">actual return</a>`})
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `<b>actual denied</b><br/><a href="/wapindex.html?siteid=1000">actual return</a>`) || strings.Contains(out.String(), "<form") {
		t.Fatal("safe denial content was changed or ordinary form returned")
	}
}

func TestWaBaoManagementDenialEscapedFormIsOnlyText(t *testing.T) {
	v := waBaoDenialNoFormTestView(&HomepageContent{Template: `{{index .Values "text"}}`, Values: map[string]string{"text": "<form><input>plain text only</form>"}})
	var out bytes.Buffer
	if err := RenderWaBaoManagementPassword(&out, v); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "&lt;form&gt;&lt;input&gt;plain text only&lt;/form&gt;") || strings.Contains(out.String(), "<form") {
		t.Fatal("escaped form text was rejected or interpreted as controls")
	}
}
