package render

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	"kelin-go/internal/legacy"
)

//go:embed assets/link-desktop-add-user-runtime-string-resource.b64
var linkDesktopAddUserCompiledResourceBase64 string

var linkDesktopAddUserCompiledResource, linkDesktopAddUserCompiledResourceError = loadLinkDesktopAddUserCompiledResource()

func loadLinkDesktopAddUserCompiledResource() ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(linkDesktopAddUserCompiledResourceBase64))
	if err != nil || len(data) != 6753 || fmt.Sprintf("%X", sha256.Sum256(data)) != "D2E7716B4A5581B4F1BA144158660E2A81087EC53C242AC5EC0261ACC5476459" {
		return nil, linkDesktopAddUserTemplateError("actual runtime Win32 string resource")
	}
	return data, nil
}

// The resource is the compiled page's immutable type3771/name101/language0
// payload. Offsets below are UTF8 byte offsets, not UTF16 character indexes.
func LinkDesktopAddUserCompiledStringResource() ([]byte, error) {
	if linkDesktopAddUserCompiledResourceError != nil {
		return nil, linkDesktopAddUserCompiledResourceError
	}
	return append([]byte(nil), linkDesktopAddUserCompiledResource...), nil
}

type LinkDesktopAddUserCompiledFormSteps struct {
	Writer, Container       any
	WriteUTF8ResourceString func(writer any, resource []byte, offset, length int32, asciiOnly bool) error
	WriteText               func(writer any, value legacy.Text) error
	GetControls             func(container any) (any, error)
	ControlAt               func(controls any, index int32) (any, error)
	RenderControl           func(control, writer any) error
	LoadPageTimeField       func() (legacy.Text, error)
}

func (p LinkDesktopAddUserCompiledFormSteps) resource(offset, length int32, asciiOnly bool) error {
	if linkDesktopAddUserCompiledResourceError != nil {
		return linkDesktopAddUserCompiledResourceError
	}
	if p.WriteUTF8ResourceString == nil {
		return linkDesktopStandardControlPending("TemplateControl.WriteUTF8ResourceString")
	}
	return p.WriteUTF8ResourceString(p.Writer, append([]byte(nil), linkDesktopAddUserCompiledResource...), offset, length, asciiOnly)
}

func (p LinkDesktopAddUserCompiledFormSteps) child(index int32) error {
	if p.GetControls == nil {
		return linkDesktopStandardControlPending("compiled form Control.get_Controls")
	}
	controls, err := p.GetControls(p.Container)
	if err != nil {
		return err
	}
	if p.ControlAt == nil {
		return linkDesktopStandardControlPending("compiled form ControlCollection.get_Item")
	}
	control, err := p.ControlAt(controls, index)
	if err != nil {
		return err
	}
	if p.RenderControl == nil {
		return linkDesktopStandardControlPending("compiled form Control.RenderControl")
	}
	return p.RenderControl(control, p.Writer)
}

func (p LinkDesktopAddUserCompiledFormSteps) text(value legacy.Text) error {
	if p.WriteText == nil {
		return linkDesktopStandardControlPending("compiled form TextWriter.Write(string)")
	}
	if value != nil {
		value = append(legacy.Text{}, value...)
	}
	return p.WriteText(p.Writer, value)
}

// Actual __Renderform1 (0600000E) from the original compiled runtime page.
// Each child lookup rereads the live collection; partial writes are not rolled
// back on errors. This does not replace the Form wrapper or Page state hooks.
func RenderLinkDesktopAddUserCompiledForm(p LinkDesktopAddUserCompiledFormSteps) error {
	for index, span := range []struct {
		offset, length int32
		asciiOnly      bool
	}{{1116, 2734, false}, {3850, 427, false}, {4277, 499, false}, {4776, 802, false}, {5578, 291, true}} {
		if err := p.resource(span.offset, span.length, span.asciiOnly); err != nil {
			return err
		}
		if err := p.child(int32(index)); err != nil {
			return err
		}
	}
	if err := p.text(legacy.TextFromString("\r\n                                        &nbsp;&nbsp;&nbsp;&nbsp; &nbsp; &nbsp;&nbsp;&nbsp;&nbsp;&nbsp; &nbsp;&nbsp;\r\n                                        ")); err != nil {
		return err
	}
	if err := p.child(5); err != nil {
		return err
	}
	if err := p.resource(5869, 884, false); err != nil {
		return err
	}
	if p.LoadPageTimeField == nil {
		return linkDesktopStandardControlPending("addUser.loadpagetime instance field")
	}
	value, err := p.LoadPageTimeField()
	if err != nil {
		return err
	}
	if err := p.text(value); err != nil {
		return err
	}
	return p.text(legacy.TextFromString("&nbsp;\u6beb\u79d2\uff01\r\n                                </td>\r\n                            </tr>\r\n            </tbody>\r\n        </table>\r\n    "))
}
