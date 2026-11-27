package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func albumUploadNumericASCIIPrefix(source, prefix legacy.Text) (bool, error) {
	return len(source) >= len(prefix) && slices.Equal(source[:len(prefix)], prefix), nil
}

func TestWAPAlbumUploadNumericReferenceSource(t *testing.T) {
	x := legacy.TextFromString
	for _, item := range []struct {
		name  string
		input legacy.Text
		want  bool
	}{
		{"null", nil, false}, {"empty", x(""), false}, {"space", x(" "), false},
		{"zero", x("0"), true}, {"plus-zero", x("+0"), true}, {"minus-zero", x("-0"), false},
		{"negative", x("-1"), false}, {"positive", x("42"), true}, {"plus-positive", x("+42"), true},
		{"ascii-whitespace", x(" \t42\r\n"), true}, {"negative-whitespace", x(" \t-42\r\n"), false},
		{"wide-whitespace-negative", x("\u3000-42\u3000"), false}, {"wide-whitespace-positive-raw-parse", x("\u300042\u3000"), false},
		{"max", x("9223372036854775807"), true}, {"overflow", x("9223372036854775808"), false},
		{"min-negative", x("-9223372036854775808"), false}, {"decimal", x("1.0"), false},
		{"fullwidth-digits", x("\uff14\uff12"), false}, {"suffix", x("42x"), false},
		{"trailing-null-raw-parser", append(x("42"), 0), true}, {"surrogate", legacy.Text{0xd800, '4', '2'}, false},
	} {
		t.Run(item.name, func(t *testing.T) {
			before := slices.Clone(item.input)
			got, err := WAPAlbumUploadReferenceIsNumeric(item.input, albumUploadNumericASCIIPrefix)
			if err != nil || got != item.want || !slices.Equal(item.input, before) {
				t.Fatal("source numeric result/raw UTF16 input differs", got, item.want, err)
			}
		})
	}
}

func TestWAPAlbumUploadNumericCultureAndCatchBoundary(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []legacy.Text{nil, x("")} {
		if got, err := WAPAlbumUploadReferenceIsNumeric(value, nil); err != nil || got {
			t.Fatal("null/empty body reached missing culture", got, err)
		}
	}
	if got, err := WAPAlbumUploadReferenceIsNumeric(x("42"), nil); got || !errors.Is(err, ErrWAPAlbumUploadPending) {
		t.Fatal("missing reached culture silently became false", got, err)
	}
	marker := errors.New("controlled StartsWith error")
	for _, item := range []struct {
		name string
		err  error
		want bool
	}{
		{"culture-says-negative", nil, true},
		{"ordinary-error", marker, false},
		{"pending-error", ErrWAPAlbumUploadPending, false},
	} {
		t.Run(item.name, func(t *testing.T) {
			calls := 0
			got, err := WAPAlbumUploadReferenceIsNumeric(x("20"), func(source, prefix legacy.Text) (bool, error) {
				calls++
				if source.String() != "20" || prefix.String() != "-" {
					t.Fatal("culture operands differ", source, prefix)
				}
				return item.want, item.err
			})
			if got || err != item.err || calls != 1 {
				t.Fatal("prefix callback was bypassed or caught as parse failure", got, err, calls)
			}
		})
	}
	calls := 0
	if got, err := WAPAlbumUploadReferenceIsNumeric(x(" \t"), func(source, prefix legacy.Text) (bool, error) {
		calls++
		if len(source) != 0 || prefix.String() != "-" {
			t.Fatal("whitespace prefix operands differ")
		}
		return false, nil
	}); got || err != nil || calls != 1 {
		t.Fatal("trimmed empty bypassed original culture call", got, err, calls)
	}
}

func TestWAPAlbumUploadNumericOriginalImageDimensions(t *testing.T) {
	for _, reference := range []bool{false, true} {
		t.Run(map[bool]string{false: "F", true: "S"}[reference], func(t *testing.T) {
			f := newAlbumUploadFixture(t, reference)
			f.slots[8], f.slots[9] = "-1", "-1"
			if reference {
				f.p.IsNumeric = func(value legacy.Text) (bool, error) {
					return WAPAlbumUploadReferenceIsNumeric(value, albumUploadNumericASCIIPrefix)
				}
			}
			if err := SubmitWAPAlbumUpload(f.s, f.p); err != nil || f.s.INFO.String() != "OK" || len(f.inserted) != 1 || len(f.saves) != 1 || len(f.thumbs) != 1 {
				t.Fatal("synthetic original Submit failed", err, f.s.INFO, f.events)
			}
			want := "50/50/HW/"
			if reference {
				want = "130/0/W/"
			}
			if !strings.HasPrefix(f.thumbs[0], want) {
				t.Fatal("profile numeric/image fallback differs", f.thumbs[0], want)
			}
		})
	}
}
