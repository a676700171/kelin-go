package frontend

import (
	"bytes"
	"strings"
	"testing"
	"unicode/utf16"

	"golang.org/x/net/html"
)

func fixtureLicenseGeneratorView() LicenseGeneratorView {
	return LicenseGeneratorView{
		Outcome: LicenseGeneratorForm,
		Stats:   LicenseGeneratorStats{GenerationCount: "12", CurrentIP: "127.0.0.1"},
		Form:    LicenseGeneratorFormDisplay{ActionURL: LicenseGeneratorPath, Version: "3"},
	}
}

func licenseGeneratorTestNodes(t *testing.T, output []byte, tag string) []*html.Node {
	t.Helper()
	document, err := html.Parse(bytes.NewReader(output))
	if err != nil {
		t.Fatal(err)
	}
	var found []*html.Node
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.ElementNode && n.Data == tag {
			found = append(found, n)
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	return found
}

func licenseGeneratorTestAttribute(n *html.Node, key string) string {
	for _, attribute := range n.Attr {
		if attribute.Key == key {
			return attribute.Val
		}
	}
	return ""
}

func TestLicenseGeneratorStandaloneOriginalControlsAndVersionOrder(t *testing.T) {
	view := fixtureLicenseGeneratorView()
	var output bytes.Buffer
	if err := RenderLicenseGenerator(&output, view); err != nil {
		t.Fatal(err)
	}
	forms := licenseGeneratorTestNodes(t, output.Bytes(), "form")
	if len(forms) != 1 || licenseGeneratorTestAttribute(forms[0], "id") != "form1" ||
		licenseGeneratorTestAttribute(forms[0], "method") != "post" || licenseGeneratorTestAttribute(forms[0], "action") != "/sms.html" {
		t.Fatal("standalone original form protocol changed")
	}
	inputs := licenseGeneratorTestNodes(t, output.Bytes(), "input")
	wanted := []string{"txtDomain", "txtMachineCode", "txtLicenseId", "txtAuthPassword", "btnGenerate", "hfGeneratedLicense"}
	if len(inputs) != len(wanted) {
		t.Fatal("original input count changed")
	}
	for index, input := range inputs {
		if licenseGeneratorTestAttribute(input, "id") != wanted[index] || licenseGeneratorTestAttribute(input, "name") != wanted[index] {
			t.Fatal("original input IDs/names/order changed")
		}
		for _, attribute := range input.Attr {
			if attribute.Key == "required" || attribute.Key == "maxlength" || attribute.Key == "pattern" {
				t.Fatal("frontend invented original input validation limits")
			}
		}
	}
	if licenseGeneratorTestAttribute(inputs[3], "type") != "password" || licenseGeneratorTestAttribute(inputs[3], "value") != "" {
		t.Fatal("authorization password is not a non-echoed password input")
	}
	options := licenseGeneratorTestNodes(t, output.Bytes(), "option")
	if len(options) != 4 {
		t.Fatal("original version options changed")
	}
	for index, version := range []string{"0", "1", "3", "5"} {
		if licenseGeneratorTestAttribute(options[index], "value") != version {
			t.Fatal("original version option order changed")
		}
	}
	if !strings.Contains(output.String(), `<option value="3" selected>`) {
		t.Fatal("original default DIV version is missing")
	}
	for _, marker := range []string{`class="container"`, `class="stats"`, `class="section"`, `class="form-row"`,
		`id="passwordGroup"`, `id="passwordHint"`, `id="divResult"`, `id="lblUserCount">12`, `id="lblCurrentIP">127.0.0.1`, `24`} {
		if !strings.Contains(output.String(), marker) {
			t.Fatalf("original standalone display lost %s", marker)
		}
	}
	if strings.Contains(output.String(), "data-native-slot") || strings.Contains(output.String(), "kelin-frontend.css") ||
		strings.Contains(output.String(), "generatedLicense\" readonly") || strings.Contains(output.String(), "copyLicense()") ||
		strings.Contains(output.String(), "download=") {
		t.Fatal("initial standalone form imported a shell, invented a receipt or added a download control")
	}
}

func TestLicenseGeneratorTypedSuccessAllVersionsAndEscapedCopySources(t *testing.T) {
	for _, version := range []string{"0", "1", "3", "5"} {
		t.Run(version, func(t *testing.T) {
			view := fixtureLicenseGeneratorView()
			view.Outcome, view.Form.Version = LicenseGeneratorGenerated, version
			license := "MOCK_ONLY_</textarea><script>alert(1)</script>\U0001f642"
			view.Form.GeneratedLicense = license
			view.Receipt = &LicenseGeneratorReceipt{Domain: "<domain>", MachineCode: "<machine>", Version: version,
				LicenseID: "123", License: license, Length: len(utf16.Encode([]rune(license)))}
			var output bytes.Buffer
			if err := RenderLicenseGenerator(&output, view); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), `class="result success"`) || !strings.Contains(output.String(), `id="generatedLicense" readonly`) ||
				!strings.Contains(output.String(), `onclick="copyLicense()"`) || strings.Contains(output.String(), `<script>alert(1)</script>`) ||
				strings.Contains(output.String(), `<domain>`) || strings.Contains(output.String(), `<machine>`) {
				t.Fatal("real typed success shape or escaped output changed")
			}
			inputs := licenseGeneratorTestNodes(t, output.Bytes(), "input")
			if licenseGeneratorTestAttribute(inputs[len(inputs)-1], "value") != license {
				t.Fatal("original hidden copy source lost exact decoded bytes")
			}
			if view.Receipt.License != license || view.Form.GeneratedLicense != license {
				t.Fatal("renderer mutated caller data")
			}
		})
	}
	t.Run("original-outer-success-does-not-classify-license-text", func(t *testing.T) {
		view := fixtureLicenseGeneratorView()
		license := "\u751f\u6210\u5931\u8d25: MOCK_ONLY_inner crypto error string"
		view.Outcome, view.Form.GeneratedLicense = LicenseGeneratorGenerated, license
		view.Receipt = &LicenseGeneratorReceipt{Domain: "mock", MachineCode: "mock", Version: "3",
			LicenseID: "123", License: license, Length: len(utf16.Encode([]rune(license)))}
		var output bytes.Buffer
		if err := RenderLicenseGenerator(&output, view); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), `class="result success"`) ||
			strings.Contains(output.String(), `class="result error"`) ||
			!strings.Contains(output.String(), `id="generatedLicense" readonly`) {
			t.Fatal("renderer reclassified the original typed outer-handler outcome from license text")
		}
	})
}

func TestLicenseGeneratorCanonicalSignedInt32Counts(t *testing.T) {
	for _, count := range []string{"-2147483648", "-2147483647", "-1", "0", "1", "2147483647"} {
		t.Run("valid-"+count, func(t *testing.T) {
			view := fixtureLicenseGeneratorView()
			view.Stats.GenerationCount = count
			var output bytes.Buffer
			if err := RenderLicenseGenerator(&output, view); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(output.String(), `id="lblUserCount">`+count+`</div>`) || view.Stats.GenerationCount != count {
				t.Fatal("actual signed CLR Int32 count was changed or omitted")
			}
		})
	}
	for _, count := range []string{"-2147483649", "2147483648", "4294967295", "-0", "+1", "01", "-01", " 1", "1 ", "", "1.0"} {
		t.Run("invalid-"+count, func(t *testing.T) {
			view := fixtureLicenseGeneratorView()
			view.Stats.GenerationCount = count
			var output bytes.Buffer
			if err := RenderLicenseGenerator(&output, view); err == nil || output.Len() != 0 {
				t.Fatal("out-of-range or noncanonical count rendered a partial license page")
			}
		})
	}
}

func TestLicenseGeneratorMessagesPreserveInputsAndDoNotGenerateOrExposePasswords(t *testing.T) {
	for _, outcome := range []LicenseGeneratorOutcome{LicenseGeneratorWarning, LicenseGeneratorError} {
		view := fixtureLicenseGeneratorView()
		view.Outcome, view.Message = outcome, "<backend-message>"
		view.Form.Domain, view.Form.MachineCode, view.Form.LicenseID = " original domain ", " original machine ", " original id "
		view.Form.GeneratedLicense = "MOCK_PREVIOUS_COPY_SOURCE"
		var output bytes.Buffer
		if err := RenderLicenseGenerator(&output, view); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(output.String(), "<backend-message>") || strings.Contains(output.String(), `id="generatedLicense"`) ||
			strings.Contains(output.String(), `onclick="copyLicense()"`) || !strings.Contains(output.String(), `value=" original domain "`) ||
			!strings.Contains(output.String(), `value=" original machine "`) || !strings.Contains(output.String(), `value=" original id "`) ||
			!strings.Contains(output.String(), `value="MOCK_PREVIOUS_COPY_SOURCE"`) {
			t.Fatal("warning/error lost escaped original redisplay state or invented success")
		}
	}
}

func TestLicenseGeneratorInvalidLateViewsAreAtomic(t *testing.T) {
	for _, mutate := range []func(*LicenseGeneratorView){
		func(v *LicenseGeneratorView) { v.Form.ActionURL = "/sms.aspx" },
		func(v *LicenseGeneratorView) { v.Form.ActionURL = "/sms.html?sid=private" },
		func(v *LicenseGeneratorView) { v.Form.Version = "2" },
		func(v *LicenseGeneratorView) { v.Stats.GenerationCount = "2147483648" },
		func(v *LicenseGeneratorView) { v.Stats.CurrentIP = "" },
		func(v *LicenseGeneratorView) { v.Outcome = LicenseGeneratorGenerated },
		func(v *LicenseGeneratorView) { v.Outcome = LicenseGeneratorWarning },
		func(v *LicenseGeneratorView) { v.Form.Domain = string([]byte{0xff}) },
	} {
		view := fixtureLicenseGeneratorView()
		mutate(&view)
		var output bytes.Buffer
		if err := RenderLicenseGenerator(&output, view); err == nil || output.Len() != 0 {
			t.Fatal("invalid display rendered a partial license page")
		}
	}
	view := fixtureLicenseGeneratorView()
	view.Outcome, view.Form.GeneratedLicense = LicenseGeneratorGenerated, "MOCK_LICENSE"
	view.Receipt = &LicenseGeneratorReceipt{Domain: "mock", MachineCode: "mock", Version: "3", LicenseID: "1", License: "MOCK_LICENSE", Length: 1}
	var output bytes.Buffer
	if err := RenderLicenseGenerator(&output, view); err == nil || output.Len() != 0 {
		t.Fatal("wrong original UTF-16 length was rendered")
	}
	view.Receipt.Length = len("MOCK_LICENSE")
	view.Form.GeneratedLicense = "MOCK_OTHER"
	if err := RenderLicenseGenerator(&output, view); err == nil || output.Len() != 0 {
		t.Fatal("hidden copy source and real receipt disagreement was rendered")
	}
}

func TestLicenseGeneratorOriginalCopyAndHintScriptCompactControls(t *testing.T) {
	js, err := licenseGeneratorAssets.ReadFile("assets/license-generator.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`selectElement.value === "3"`, `passwordInput.placeholder`, `passwordHint.innerText`,
		`window.onload`, `hiddenField && hiddenField.value`, `else if (textarea && textarea.value)`,
		`document.execCommand("copy")`, `document.body.removeChild(tempTextarea)`} {
		if !strings.Contains(string(js), marker) {
			t.Fatalf("original hint/copy flow lost %s", marker)
		}
	}
	for _, forbidden := range []string{"fetch(", "XMLHttpRequest", "localStorage", "sessionStorage", "passwordGroup.style", "passwordInput.value", "document.cookie"} {
		if strings.Contains(string(js), forbidden) {
			t.Fatal("license page invented transport, credential storage or password hiding/mutation")
		}
	}
	css, err := licenseGeneratorAssets.ReadFile("assets/license-generator.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{`max-width: 100%`, `border-left: 4px solid #0066cc`, `min-height: 80px`,
		`.license-generator select { height: 32px`, `.license-generator .btn { box-sizing: border-box; height: 32px`} {
		if !strings.Contains(string(css), marker) {
			t.Fatal("original layout or user-approved scoped compact controls changed")
		}
	}
	if strings.Contains(string(css), "opacity:") || strings.Contains(string(css), "textarea { height: 32px") ||
		strings.Contains(string(css), "100vw") {
		t.Fatal("license page added ancestor opacity, blanket textarea sizing or viewport layout hacks")
	}
}
