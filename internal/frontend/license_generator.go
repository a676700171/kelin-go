package frontend

import (
	"bytes"
	"embed"
	"errors"
	"html/template"
	"io"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

//go:embed templates/license-generator.html assets/license-generator.css assets/license-generator.js
var licenseGeneratorAssets embed.FS

var licenseGeneratorTemplate = template.Must(template.ParseFS(licenseGeneratorAssets, "templates/license-generator.html"))

type licenseGeneratorTemplateData struct {
	LicenseGeneratorView
	CSS, JS, VersionName       string
	Generated, Warning, Failed bool
}

func licenseGeneratorVersionName(version string) string {
	switch version {
	case "0":
		return "\u4f01\u4e1a\u7248"
	case "1":
		return "\u6807\u51c6\u7248"
	case "3":
		return "DIV\u7248"
	case "5":
		return "\u6e90\u7801\u7248"
	default:
		return ""
	}
}

func licenseGeneratorText(value string) bool {
	return utf8.ValidString(value) && !strings.ContainsRune(value, '\x00')
}

func ValidateLicenseGeneratorView(view LicenseGeneratorView) error {
	if view.Form.ActionURL != LicenseGeneratorPath {
		return errors.New("license generator requires its exact native form action")
	}
	if _, err := NativePageURL(view.Form.ActionURL); err != nil {
		return err
	}
	if licenseGeneratorVersionName(view.Form.Version) == "" {
		return errors.New("license generator version must match an original option")
	}
	for _, text := range []string{view.Stats.CurrentIP, view.Form.Domain, view.Form.MachineCode,
		view.Form.LicenseID, view.Form.GeneratedLicense, view.Message} {
		if !licenseGeneratorText(text) {
			return errors.New("license generator display contains invalid text")
		}
	}
	count, err := strconv.ParseInt(view.Stats.GenerationCount, 10, 32)
	if err != nil || strconv.FormatInt(count, 10) != view.Stats.GenerationCount || view.Stats.CurrentIP == "" {
		return errors.New("license generator requires actual formatted count and IP")
	}
	switch view.Outcome {
	case LicenseGeneratorForm:
		if view.Message != "" || view.Receipt != nil {
			return errors.New("license generator initial form cannot invent a result")
		}
	case LicenseGeneratorWarning, LicenseGeneratorError:
		if strings.TrimSpace(view.Message) == "" || view.Receipt != nil {
			return errors.New("license generator message must be exclusive with a receipt")
		}
	case LicenseGeneratorGenerated:
		if view.Message != "" || view.Receipt == nil {
			return errors.New("license generator success requires the real receipt")
		}
		receipt := view.Receipt
		for _, text := range []string{receipt.Domain, receipt.MachineCode, receipt.LicenseID, receipt.License} {
			if !licenseGeneratorText(text) || text == "" {
				return errors.New("license generator receipt is incomplete")
			}
		}
		if receipt.Version != view.Form.Version || receipt.License != view.Form.GeneratedLicense ||
			receipt.Length <= 0 || receipt.Length != len(utf16.Encode([]rune(receipt.License))) {
			return errors.New("license generator receipt and original copy source disagree")
		}
	default:
		return errors.New("unknown license generator display outcome")
	}
	return nil
}

func RenderLicenseGenerator(w io.Writer, view LicenseGeneratorView) error {
	if w == nil {
		return errors.New("license generator writer is required")
	}
	if err := ValidateLicenseGeneratorView(view); err != nil {
		return err
	}
	// Copy the receipt before rendering; no caller-owned display is mutated.
	if view.Receipt != nil {
		copy := *view.Receipt
		view.Receipt = &copy
	}
	data := licenseGeneratorTemplateData{
		LicenseGeneratorView: view,
		CSS:                  LicenseGeneratorStylesheetPath + "?v=" + LicenseGeneratorAssetVersion,
		JS:                   LicenseGeneratorScriptPath + "?v=" + LicenseGeneratorAssetVersion,
		VersionName:          licenseGeneratorVersionName(view.Form.Version),
		Generated:            view.Outcome == LicenseGeneratorGenerated,
		Warning:              view.Outcome == LicenseGeneratorWarning,
		Failed:               view.Outcome == LicenseGeneratorError,
	}
	var body bytes.Buffer
	if err := licenseGeneratorTemplate.ExecuteTemplate(&body, "license-generator.html", data); err != nil {
		return err
	}
	_, err := w.Write(body.Bytes())
	return err
}
