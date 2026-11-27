package frontend

import (
	"strings"
	"testing"
)

func TestFindIDOriginalStandaloneCardAndFieldOrder(t *testing.T) {
	view := findIDTemplateFixture()
	view.Lang = "0"
	source := renderFindIDTemplateFixture(t, view)
	doc := findIDTemplateDocument(t, source)
	title := findIDTemplateElement(t, doc, "id", "find-id-title")
	if title.Data != "h3" || findIDTemplateText(title) != "\u90ae\u7bb1\u67e5\u8be2ID" || !strings.Contains(source, `class="tip kl-find-id"`) {
		t.Fatal("FindID reference title or compact tip shell changed")
	}
	for _, forbidden := range []string{`data-native-slot="header"`, `data-native-slot="footer"`, "kl-native-card", `data-find-id-slot="return"`} {
		if strings.Contains(source, forbidden) {
			t.Fatal("FindID gained unrelated public chrome", forbidden)
		}
	}
	if !(strings.Index(source, `id="txtEmail"`) < strings.Index(source, `id="btnQuery"`) && strings.Index(source, `id="btnQuery"`) < strings.Index(source, "<hr>") && strings.Index(source, "<hr>") < strings.Index(source, `id="lblResult"`)) {
		t.Fatal("FindID reference email/button/divider/result order changed")
	}
	if findIDTemplateAttribute(findIDTemplateElement(t, doc, "id", "txtEmail"), "placeholder") != "\u8f93\u5165\u6ce8\u518c\u7684\u90ae\u7bb1" || findIDTemplateAttribute(findIDTemplateElement(t, doc, "id", "btnQuery"), "value") != "\u67e5\u8be2ID" {
		t.Fatal("FindID reference input or button wording changed")
	}
}

func TestFindIDOriginalFailureAndEmptyResultStates(t *testing.T) {
	for _, tc := range []struct {
		outcome         FindIDOutcome
		message, result string
	}{
		{FindIDForm, "", ""},
		{FindIDRequired, "* \u90ae\u7bb1\u5730\u5740\u4e0d\u80fd\u4e3a\u7a7a\uff01", ""},
		{FindIDNotFound, "* \u8be5\u90ae\u7bb1\u6ca1\u6709\u6ce8\u518c\u8bb0\u5f55\uff01", "\u8be5\u90ae\u7bb1\u6ca1\u6709\u6ce8\u518c\u8bb0\u5f55"},
	} {
		t.Run(string(tc.outcome), func(t *testing.T) {
			view := findIDTemplateFixture()
			view.Lang, view.Outcome, view.Message = "0", tc.outcome, tc.message
			doc := findIDTemplateDocument(t, renderFindIDTemplateFixture(t, view))
			if findIDTemplateText(findIDTemplateElement(t, doc, "id", "lblResult")) != tc.result || findIDTemplateSlotCount(doc, "result") != 0 || findIDTemplateSlotCount(doc, "receipt") != 0 {
				t.Fatal("unconfirmed lookup changed the original empty/error area or fabricated IDs")
			}
			if tc.message != "" && findIDTemplateText(findIDTemplateElement(t, doc, "data-find-id-slot", "message")) != tc.message {
				t.Fatal("FindID changed the supplied error message")
			}
		})
	}
}

func TestFindIDOriginalGeometryIsScopedAndResponsive(t *testing.T) {
	asset, err := findIDAssets.ReadFile("assets/find-id.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(asset)
	for _, marker := range []string{".kl-native #main.kl-find-id-page", "width: 346px;", "max-width: 100%;", "padding: 24px;", "width: 90%;", "height: 32px;", "background: #4CAF50;", "background: #f5f5f5;", "0 2px 10px", "word-break: break-all;"} {
		if !strings.Contains(css, marker) {
			t.Error("FindID original responsive style missing", marker)
		}
	}
	for _, forbidden := range []string{"460px", "720px", "position: absolute", "margin-left: -", "margin-top: -", "overflow: hidden"} {
		if strings.Contains(css, forbidden) {
			t.Error("FindID acquired generic or clipping geometry", forbidden)
		}
	}
}
