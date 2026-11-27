package httpapp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func nativeMessageReadHTMLRoot(t *testing.T, files map[string]string) *os.Root {
	t.Helper()
	directory := t.TempDir()
	for name, text := range files {
		if e := os.WriteFile(filepath.Join(directory, name), []byte(text), 0600); e != nil {
			t.Fatal(e)
		}
	}
	root, e := os.OpenRoot(directory)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { root.Close() })
	return root
}

func TestNativeMessageReadHTMLUsesOriginalFirstDotExtensionRule(t *testing.T) {
	got, e := nativeMessageReadHTML(context.Background(), "[readhtm]/a.b.html[/readhtm]", nil)
	if e != nil || got != "{\u6269\u5c55\u540d\u8981.htm\u6216.html}" {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageReadHTML(context.Background(), "[readhtm]a.html[/readhtm] + [readhtm]b.htm[/readhtm]", nil)
	if e != nil || got != "{\u5730\u5740\u9700\u8981\u4ece/\u5f00\u5934} + {\u5730\u5740\u9700\u8981\u4ece/\u5f00\u5934}" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageReadHTMLKeepsOriginalMatchNextMatchInput(t *testing.T) {
	root := nativeMessageReadHTMLRoot(t, map[string]string{"a.html": "A[readhtm]/third.html[/readhtm]", "b.html": "B"})
	got, e := nativeMessageReadHTML(context.Background(), "pre[readhtm]/a.html[/readhtm]|[readhtm]/b.html[/readhtm]post", root)
	if e != nil || got != "preAB|[readhtm]/b.html[/readhtm]post" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageReadHTMLAppliesActualCLRReplacementAndOnlyEscapesDollarZero(t *testing.T) {
	root := nativeMessageReadHTMLRoot(t, map[string]string{"a.html": "$1|$2|$0"})
	got, e := nativeMessageReadHTML(context.Background(), "[readhtm]/a.html[/readhtm]", root)
	if e != nil || got != "[readhtm]|/a.html|$0" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageReadHTMLMissingFileUsesRealCatchButMissingRootIsCapability(t *testing.T) {
	root := nativeMessageReadHTMLRoot(t, nil)
	got, e := nativeMessageReadHTML(context.Background(), "[readhtm]/missing.html[/readhtm]", root)
	if e != nil || !strings.Contains(got, "missing.html") || strings.Contains(got, "[readhtm]") || !strings.HasPrefix(got, "{") || !strings.HasSuffix(got, "}") {
		t.Fatalf("%q %v", got, e)
	}
	if got, e := nativeMessageReadHTML(context.Background(), "[readhtm]/a.html[/readhtm]", nil); got != "" || !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatalf("%q %v", got, e)
	}
	if got, e := nativeMessageReadHTML(context.Background(), "[readhtm]/../a.html[/readhtm]", root); got != "" || !errors.Is(e, ErrNativeMemberMessageContentCapability) {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageReadHTMLBOMAndMalformedMacroStayDistinct(t *testing.T) {
	got, e := nativeMessageReadHTMLText([]byte{0xef, 0xbb, 0xbf, 'a'})
	if e != nil || got != "a" {
		t.Fatalf("%q %v", got, e)
	}
	if got, e := nativeMessageReadHTMLText([]byte{0xff, 0xfe, 'a', 0}); got != "a" || e != nil {
		t.Fatalf("%q %v", got, e)
	}
	got, e = nativeMessageReadHTML(context.Background(), "literal [readhtm]unfinished", nil)
	if e != nil || got != "literal [readhtm]unfinished" {
		t.Fatalf("%q %v", got, e)
	}
}

func TestNativeMessageCLRReplaceAllUsesOriginalPrefixSuffixPerMatch(t *testing.T) {
	pattern := regexp.MustCompile(`(x)`)
	got, e := nativeMessageContentReplaceAll("axbxc", pattern, "$`|$1|$'")
	if e != nil || got != "aa|x|bxcbaxb|x|cc" {
		t.Fatalf("%q %v", got, e)
	}
}
