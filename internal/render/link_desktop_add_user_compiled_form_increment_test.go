package render

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

// Synthetic writer/collection callbacks qualify only the newly ported program;
// they are not a native writer, complete Page, or HTTP/database oracle.
type desktopCompiledFormFixture struct {
	p      LinkDesktopAddUserCompiledFormSteps
	trace  []string
	texts  []legacy.Text
	live   int
	time   legacy.Text
	hook   func(string) error
	mutate bool
}

func (f *desktopCompiledFormFixture) step(s string) error {
	f.trace = append(f.trace, s)
	if f.hook != nil {
		return f.hook(s)
	}
	return nil
}

func desktopCompiledFormNew(t *testing.T) *desktopCompiledFormFixture {
	t.Helper()
	f := &desktopCompiledFormFixture{time: legacy.TextFromString("initial")}
	f.p.Writer, f.p.Container = "writer", "form"
	f.p.WriteUTF8ResourceString = func(w any, data []byte, offset, length int32, ascii bool) error {
		if w != "writer" || len(data) != 6753 || fmt.Sprintf("%X", sha256.Sum256(data)) != "D2E7716B4A5581B4F1BA144158660E2A81087EC53C242AC5EC0261ACC5476459" {
			t.Fatal("resource/writer differs")
		}
		if offset < 0 || length < 0 || int(offset+length) > len(data) {
			t.Fatal(offset, length)
		}
		if f.mutate {
			data[0] ^= 255
		}
		return f.step(fmt.Sprintf("R:%d:%d:%t", offset, length, ascii))
	}
	f.p.GetControls = func(c any) (any, error) {
		if c != "form" {
			t.Fatal(c)
		}
		return f.live, f.step("G")
	}
	f.p.ControlAt = func(c any, index int32) (any, error) {
		if c != f.live || int(index) != f.live {
			t.Fatal("stale collection", c, index, f.live)
		}
		return index, f.step(fmt.Sprintf("A:%d", index))
	}
	f.p.RenderControl = func(c, w any) error {
		if w != "writer" || c != int32(f.live) {
			t.Fatal(c, w, f.live)
		}
		f.live++
		f.time = legacy.TextFromString(fmt.Sprintf("after-%d", f.live))
		return f.step(fmt.Sprintf("C:%v", c))
	}
	f.p.WriteText = func(w any, value legacy.Text) error {
		if w != "writer" {
			t.Fatal(w)
		}
		f.texts = append(f.texts, value)
		return f.step("T")
	}
	f.p.LoadPageTimeField = func() (legacy.Text, error) { return f.time, f.step("F") }
	return f
}

func TestDesktopAddUserCompiledFormOriginalProgramAndLiveCollection(t *testing.T) {
	f := desktopCompiledFormNew(t)
	if err := RenderLinkDesktopAddUserCompiledForm(f.p); err != nil {
		t.Fatal(err)
	}
	want := []string{}
	for i, r := range []string{"R:1116:2734:false", "R:3850:427:false", "R:4277:499:false", "R:4776:802:false", "R:5578:291:true"} {
		want = append(want, r, "G", fmt.Sprintf("A:%d", i), fmt.Sprintf("C:%d", i))
	}
	want = append(want, "T", "G", "A:5", "C:5", "R:5869:884:false", "F", "T", "T")
	if !reflect.DeepEqual(f.trace, want) || f.live != 6 || len(f.texts) != 3 || !reflect.DeepEqual(f.texts[1], legacy.TextFromString("after-6")) {
		t.Fatal(f.trace, f.texts)
	}
}

func TestDesktopAddUserCompiledFormFailureRetainsNativePrefix(t *testing.T) {
	f := desktopCompiledFormNew(t)
	failure := errors.New("synthetic collection failure")
	f.hook = func(s string) error {
		if s == "A:2" {
			return failure
		}
		return nil
	}
	err := RenderLinkDesktopAddUserCompiledForm(f.p)
	want := []string{"R:1116:2734:false", "G", "A:0", "C:0", "R:3850:427:false", "G", "A:1", "C:1", "R:4277:499:false", "G", "A:2"}
	if err != failure || !reflect.DeepEqual(f.trace, want) || f.live != 2 || len(f.texts) != 0 {
		t.Fatal(err, f.trace, f.texts)
	}
}

func TestDesktopAddUserCompiledFormResourceCopiesAndUTF16Writes(t *testing.T) {
	f := desktopCompiledFormNew(t)
	f.mutate = true
	data, err := LinkDesktopAddUserCompiledStringResource()
	if err != nil {
		t.Fatal(err)
	}
	data[0] ^= 255
	f.p.LoadPageTimeField = func() (legacy.Text, error) { return legacy.Text{0xd800, 0, 0xdc00}, nil }
	if err := RenderLinkDesktopAddUserCompiledForm(f.p); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(f.texts[1], legacy.Text{0xd800, 0, 0xdc00}) || !reflect.DeepEqual(f.texts[2], legacy.TextFromString("&nbsp;\u6beb\u79d2\uff01\r\n                                </td>\r\n                            </tr>\r\n            </tbody>\r\n        </table>\r\n    ")) {
		t.Fatal(f.texts)
	}
}

func TestDesktopAddUserCompiledFormMissingSlotsAndTimeReadOrder(t *testing.T) {
	f := desktopCompiledFormNew(t)
	f.p.GetControls = nil
	if err := RenderLinkDesktopAddUserCompiledForm(f.p); !errors.Is(err, ErrLinkDesktopAddUserRenderPending) || !reflect.DeepEqual(f.trace, []string{"R:1116:2734:false"}) {
		t.Fatal(err, f.trace)
	}
	f = desktopCompiledFormNew(t)
	failure := errors.New("synthetic field failure")
	f.p.LoadPageTimeField = func() (legacy.Text, error) { return nil, f.step("field-failure") }
	f.hook = func(s string) error {
		if s == "field-failure" {
			return failure
		}
		return nil
	}
	if err := RenderLinkDesktopAddUserCompiledForm(f.p); err != failure || len(f.texts) != 1 || f.trace[len(f.trace)-2] != "R:5869:884:false" || f.trace[len(f.trace)-1] != "field-failure" {
		t.Fatal(err, f.trace, f.texts)
	}
}
