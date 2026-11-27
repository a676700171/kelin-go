package httpapp

import (
	"errors"
	"testing"
)

func TestNativeMessageContentJSUsesOriginalMessagePageDisabledText(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	got, e := nativeMessageContentSourceControls("[js]/NetCSS/file.js[/js]", in)
	if e != nil || got != "{\u6b64\u5904UBB\u53ea\u6709\u6392\u7248\u9875\u9762\u6709\u6548\u5176\u5b83\u9875\u9762\u65e0\u6548}" {
		t.Fatalf("%q %v", got, e)
	}
	in.Path = "/wapindex.html"
	if _, e := nativeMessageContentSourceControls("[js]/file.js[/js]", in); !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatal(e)
	}
	in.Ver = "1"
	got, e = nativeMessageContentSourceControls("a[js]/file.js[/js][css]/file.css[/css]b", in)
	if e != nil || got != "ab" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageContentNamedAnchorProducesOriginalControlsWithoutStripping(t *testing.T) {
	in := nativeMessageExtendUnitInput()
	got, e := nativeMessageContentSourceControls("[a]top[/a][a=top]jump[/a]", in)
	if e != nil || got != `<a name="top"></a><a href="#top">jump</a>` {
		t.Fatalf("%q %v", got, e)
	}
	in.Ver = "1"
	got, e = nativeMessageContentSourceControls("x[a]top[/a][a=top]jump[/a]y", in)
	if e != nil || got != "xy" {
		t.Fatalf("%q %v", got, e)
	}
}
