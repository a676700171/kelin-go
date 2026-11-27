package frontend

import (
	"bytes"
	"errors"
	"html/template"
	"io"

	"golang.org/x/net/html"
)

// Keep the shared custom-shell compiler and full protected-slot comparison.
// Its generic URL policy has no payment body capability. Only exact complete
// outbound anchors from this already validated baseline are normalized in
// validation copies; the emitted document retains the original approved URLs.
func renderNativeAlipayWAPEntryLayout(w io.Writer, base *template.Template, name string, custom *NativePageLayout, data nativeLayoutData) error {
	ordinary, err := base.Clone()
	if err != nil {
		return err
	}
	var baseline layoutBuffer
	if err := ordinary.ExecuteTemplate(&baseline, name, data.Page); err != nil {
		return err
	}
	if custom == nil {
		_, err := w.Write(baseline.Bytes())
		return err
	}
	compiled, err := compileNativeLayout(base, custom.Template)
	if err != nil {
		return err
	}
	var actual layoutBuffer
	if err := compiled.ExecuteTemplate(&actual, customTemplateName, data); err != nil {
		return err
	}
	approved, err := alipayWAPLayoutOutboundAnchors(baseline.Bytes())
	if err != nil {
		return err
	}
	want, err := alipayWAPLayoutValidationCopy(baseline.Bytes(), approved.copy())
	if err != nil {
		return err
	}
	got, err := alipayWAPLayoutValidationCopy(actual.Bytes(), approved.copy())
	if err != nil {
		return err
	}
	if err := validateLayoutDocument(got, want, data); err != nil {
		return err
	}
	_, err = w.Write(actual.Bytes())
	return err
}

func alipayWAPLayoutOutboundAnchors(value []byte) (nativeLayoutDownloadLedger, error) {
	root, err := html.Parse(bytes.NewReader(value))
	if err != nil {
		return nil, err
	}
	approved := make(nativeLayoutDownloadLedger)
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if key, ok := nativeLayoutDownloadNodeKey(n); ok {
			target := nodeAttr(n, "href")
			if _, err := NativePageURL(target); err != nil {
				if !homepageExternalURL(target) {
					return errors.New("native alipay body has an unapproved outbound anchor")
				}
				approved[key]++
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	return approved, nil
}

func alipayWAPLayoutValidationCopy(value []byte, approved nativeLayoutDownloadLedger) ([]byte, error) {
	root, err := html.Parse(bytes.NewReader(value))
	if err != nil {
		return nil, err
	}
	var walk func(*html.Node) error
	walk = func(n *html.Node) error {
		if key, ok := nativeLayoutDownloadNodeKey(n); ok {
			target := nodeAttr(n, "href")
			if _, err := NativePageURL(target); err != nil {
				if approved[key] < 1 {
					return errors.New("native alipay custom layout changed an approved payment/remark anchor")
				}
				approved[key]--
				for i := range n.Attr {
					if n.Attr[i].Key == "href" {
						n.Attr[i].Val = NativeAlipayWAPEntryPath
					}
				}
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := walk(child); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk(root); err != nil {
		return nil, err
	}
	if !approved.complete() {
		return nil, errors.New("native alipay custom layout omitted an approved outbound anchor")
	}
	var body bytes.Buffer
	if err := html.Render(&body, root); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}
