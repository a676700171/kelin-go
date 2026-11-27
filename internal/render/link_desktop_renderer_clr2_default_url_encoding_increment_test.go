package render

import (
	"errors"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func linkDesktopRendererCLR2DefaultEncodingAssertBytes(t *testing.T, input legacy.Text, want []byte) {
	t.Helper()
	got, err := LinkDesktopRendererCLR2UTF8DefaultGetBytes(input)
	if err != nil || got == nil || !slices.Equal(got, want) || cap(got) != len(want) {
		t.Fatalf("default UTF8(%#v)=%x/%v cap=%d want=%x", input, got, err, cap(got), want)
	}
}

func TestLinkDesktopRendererCLR2DefaultUTF8NullStringArgument(t *testing.T) {
	got, err := LinkDesktopRendererCLR2UTF8DefaultGetBytes(nil)
	var e *LinkDesktopHtmlTextWriterException
	if got != nil || !errors.As(err, &e) || e.Kind != "ArgumentNullException" || e.Parameter != "s" || e.Resource != "ArgumentNull_String" {
		t.Fatalf("null string=%#v/%#v", got, err)
	}
}

func TestLinkDesktopRendererCLR2DefaultASCIINullArrayArgument(t *testing.T) {
	got, err := LinkDesktopRendererCLR2ASCIIDefaultGetString(nil)
	var e *LinkDesktopHtmlTextWriterException
	if got != nil || !errors.As(err, &e) || e.Kind != "ArgumentNullException" || e.Parameter != "bytes" || e.Resource != "ArgumentNull_Array" {
		t.Fatalf("null bytes=%#v/%#v", got, err)
	}
}

func TestLinkDesktopRendererCLR2DefaultEmptyResultsRemainNonNull(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t, legacy.Text{}, []byte{})
	got, err := LinkDesktopRendererCLR2ASCIIDefaultGetString([]byte{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty ASCII=%#v/%v", got, err)
	}
}

func TestLinkDesktopRendererCLR2DefaultUTF8BMPWidthBoundaries(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0, 0x1f, 0x20, 0x7f, 0x80, 0x7ff, 0x800, 0xd7ff, 0xe000, 0xffff},
		[]byte{0, 0x1f, 0x20, 0x7f, 0xc2, 0x80, 0xdf, 0xbf, 0xe0, 0xa0, 0x80, 0xed, 0x9f, 0xbf, 0xee, 0x80, 0x80, 0xef, 0xbf, 0xbf})
}

func TestLinkDesktopRendererCLR2DefaultUTF8SupplementaryExtremes(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0xd800, 0xdc00, 0xdbff, 0xdfff, 0xd83d, 0xde00},
		[]byte{0xf0, 0x90, 0x80, 0x80, 0xf4, 0x8f, 0xbf, 0xbf, 0xf0, 0x9f, 0x98, 0x80})
}

func TestLinkDesktopRendererCLR2DefaultUTF8OneFallbackPerIsolatedUnit(t *testing.T) {
	for _, value := range []legacy.Text{{0xd800}, {0xdbff}, {0xdc00}, {0xdfff}} {
		linkDesktopRendererCLR2DefaultEncodingAssertBytes(t, value, []byte{0xef, 0xbf, 0xbd})
	}
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0xdc00, 0xdfff, 0xd800, 0xdbff},
		[]byte{0xef, 0xbf, 0xbd, 0xef, 0xbf, 0xbd, 0xef, 0xbf, 0xbd, 0xef, 0xbf, 0xbd})
}

func TestLinkDesktopRendererCLR2DefaultUTF8BadHighDoesNotConsumeNextHigh(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0xd800, 0xd801, 0xdc00},
		[]byte{0xef, 0xbf, 0xbd, 0xf0, 0x90, 0x90, 0x80})
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0xd800, 'x', 0xdc00},
		[]byte{0xef, 0xbf, 0xbd, 'x', 0xef, 0xbf, 0xbd})
}

func TestLinkDesktopRendererCLR2DefaultUTF8PairThenDanglingLowAndNUL(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t,
		legacy.Text{0xd800, 0xdc00, 0xdc00, 0, 0xd800},
		[]byte{0xf0, 0x90, 0x80, 0x80, 0xef, 0xbf, 0xbd, 0, 0xef, 0xbf, 0xbd})
}

func TestLinkDesktopRendererCLR2DefaultUTF8NoBOMPreamble(t *testing.T) {
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t, legacy.Text{'a'}, []byte{'a'})
	linkDesktopRendererCLR2DefaultEncodingAssertBytes(t, legacy.Text{0xfeff, 0xfffd}, []byte{0xef, 0xbb, 0xbf, 0xef, 0xbf, 0xbd})
}

func TestLinkDesktopRendererCLR2DefaultUTF8EverySingleUnitWidth(t *testing.T) {
	// Mathematical source vectors, not a CLR replay or a native acceptance.
	for c := 0; c <= 0xffff; c++ {
		got, err := LinkDesktopRendererCLR2UTF8DefaultGetBytes(legacy.Text{uint16(c)})
		want := 3
		if c <= 0x7f {
			want = 1
		} else if c <= 0x7ff {
			want = 2
		}
		if err != nil || len(got) != want || cap(got) != want {
			t.Fatalf("unit=%04x got=%x/%v", c, got, err)
		}
		if c >= 0xd800 && c <= 0xdfff && !slices.Equal(got, []byte{0xef, 0xbf, 0xbd}) {
			t.Fatalf("surrogate=%04x got=%x", c, got)
		}
	}
}

func TestLinkDesktopRendererCLR2DefaultASCIIEveryByte(t *testing.T) {
	input := make([]byte, 256)
	for i := range input {
		input[i] = byte(i)
	}
	got, err := LinkDesktopRendererCLR2ASCIIDefaultGetString(input)
	if err != nil || len(got) != 256 {
		t.Fatalf("all ASCII bytes len=%d/%v", len(got), err)
	}
	for i, c := range got {
		want := uint16(i)
		if i >= 128 {
			want = '?'
		}
		if c != want {
			t.Fatalf("byte=%02x unit=%04x want=%04x", i, c, want)
		}
	}
}

func TestLinkDesktopRendererCLR2DefaultEncodingCopiesInputsAndResults(t *testing.T) {
	input := legacy.Text{'a', 0xd800, 'b'}
	snapshot := slices.Clone(input)
	first, err := LinkDesktopRendererCLR2UTF8DefaultGetBytes(input)
	if err != nil || !slices.Equal(input, snapshot) {
		t.Fatal("UTF8 changed input", err)
	}
	second, err := LinkDesktopRendererCLR2UTF8DefaultGetBytes(input)
	if err != nil {
		t.Fatal(err)
	}
	first[0] = 'z'
	if second[0] != 'a' || input[0] != 'a' {
		t.Fatal("UTF8 results share mutable storage")
	}
	bytes := []byte{'a', 128}
	text, err := LinkDesktopRendererCLR2ASCIIDefaultGetString(bytes)
	if err != nil {
		t.Fatal(err)
	}
	bytes[0] = 'z'
	text[1] = 'x'
	if text[0] != 'a' || bytes[1] != 128 {
		t.Fatal("ASCII result aliases input")
	}
}

// Declared test identities only. B must bind real runtime default Encoding
// objects separately; these labels never claim CLR singleton/type identity.
func linkDesktopRendererCLR2DeclaredURLFixture(t *testing.T, calls *[]string) LinkDesktopHttpUtilityEncodingHost {
	t.Helper()
	utf8 := &struct{ name string }{"declared-default-UTF8"}
	ascii := &struct{ name string }{"declared-default-ASCII"}
	return LinkDesktopHttpUtilityEncodingHost{
		UTF8:  func() (any, error) { *calls = append(*calls, "UTF8"); return utf8, nil },
		ASCII: func() (any, error) { *calls = append(*calls, "ASCII"); return ascii, nil },
		EncodingGetBytes: func(encoding any, value legacy.Text) ([]byte, error) {
			if encoding != utf8 {
				t.Fatal("wrong declared UTF8 fixture")
			}
			*calls = append(*calls, "GetBytes")
			return LinkDesktopRendererCLR2UTF8DefaultGetBytes(value)
		},
		EncodingGetString: func(encoding any, value []byte) (legacy.Text, error) {
			if encoding != ascii {
				t.Fatal("wrong declared ASCII fixture")
			}
			*calls = append(*calls, "GetString")
			return LinkDesktopRendererCLR2ASCIIDefaultGetString(value)
		},
		AllocateBytes: func(n int32) ([]byte, error) {
			*calls = append(*calls, "AllocateBytes")
			return make([]byte, int(n)), nil
		},
	}
}

func TestLinkDesktopRendererCLR2DefaultURLDeclaredFixturePercentOrdering(t *testing.T) {
	var calls []string
	h := linkDesktopRendererCLR2DeclaredURLFixture(t, &calls)
	value := legacy.Text{'/', ' ', '%', '2', 'f', '#', '&', '+', 0, 0x1f, 0x7f, 0x80, 0xd800, 0xd83d, 0xde00}
	got, err := EncodeLinkDesktopHttpUrlPath(value, h)
	want := legacy.TextFromString("/%20%2f#&+%00%1f%7f%c2%80%ef%bf%bd%f0%9f%98%80")
	if err != nil || !slices.Equal(got, want) || !slices.Equal(calls, []string{"UTF8", "GetBytes", "AllocateBytes", "ASCII", "GetString"}) {
		t.Fatalf("URL=%#v/%v calls=%v", got, err, calls)
	}
}

func TestLinkDesktopRendererCLR2DefaultURLQueryPreservesRawUTF16(t *testing.T) {
	var calls []string
	h := linkDesktopRendererCLR2DeclaredURLFixture(t, &calls)
	query := legacy.Text{'?', 'q', '=', 0xd800, ' ', '?', 0xdc00, 0}
	value := append(legacy.Text{'/', 0x80}, query...)
	got, err := EncodeLinkDesktopHttpUrlPath(value, h)
	want := append(legacy.TextFromString("/%c2%80"), query...)
	if err != nil || !slices.Equal(got, want) || len(calls) != 5 || !slices.Equal(value[2:], query) {
		t.Fatalf("raw query URL=%#v/%v calls=%v", got, err, calls)
	}
}
