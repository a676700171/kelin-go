package auth

import (
	"errors"
	"fmt"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

const albumHelperDangerSource = "|.asa|.asp|.aspx|.ashx|.asmx|.axd|.cer|.cdx|.config|.cs|.cshtml|.dll|.exe|.hta|.htaccess|.jsp|.php|.phtml|.pl|.py|.rb|.shtml|.soap|.svc|.vb|.vbs|.wsf|"

func albumHelperASCIIlower(value legacy.Text) (legacy.Text, error) {
	value = slices.Clone(value)
	for index, unit := range value {
		if unit >= 'A' && unit <= 'Z' {
			value[index] += 'a' - 'A'
		}
	}
	return value, nil
}

func albumHelperLiteralIndex(source, needle legacy.Text) (int, error) {
	for index := 0; index+len(needle) <= len(source); index++ {
		if slices.Equal(source[index:index+len(needle)], needle) {
			return index, nil
		}
	}
	return -1, nil
}

func TestWAPAlbumUploadHelperListedVectors(t *testing.T) {
	x := legacy.TextFromString
	for _, item := range []struct {
		name      string
		ext, list legacy.Text
		want      bool
	}{
		{"null", nil, x("jpg"), false}, {"empty", x(""), x("jpg"), false},
		{"whitespace-null-list", x(" \t"), nil, true}, {"dots-empty-list", x("..."), x(""), true},
		{"dots-plain-list", x("..."), x("jpg"), false}, {"dots-empty-token", x("..."), x("jpg||png"), true},
		{"trim-leading-dots", x(" .JPG "), x("..jpg"), true}, {"no-retrim", x(".. jpg"), x("jpg"), false},
		{"list-space-split", x(".. jpg"), x(".. jpg"), false}, {"dot-tab-kept", x("..\tjpg"), x("..\tJPG"), true},
		{"tab-not-separator", x("png"), x("jpg\tpng"), false}, {"token-tab-trim", x("jpg"), x("\t.JPG\t"), true},
		{"surrogate-equal", legacy.Text{'.', 0xD800}, legacy.Text{'.', 0xD800}, true},
		{"surrogate-not-repaired", legacy.Text{'.', 0xD800}, legacy.Text{'.', 0xFFFD}, false},
		{"pipe", x("jpg"), x("png|jpg|gif"), true}, {"comma", x("jpg"), x("png,jpg,gif"), true},
		{"semicolon", x("jpg"), x("png;jpg;gif"), true}, {"space", x("jpg"), x("png jpg gif"), true},
		{"empty-pipe", x("..."), x("png||gif"), true}, {"empty-comma", x("..."), x("png,,gif"), true},
		{"empty-semicolon", x("..."), x("png;;gif"), true}, {"empty-space", x("..."), x("png  gif"), true},
		{"dot-token-empty", x("..."), x("."), true}, {"different-surrogates", legacy.Text{'.', 0xD800}, legacy.Text{'.', 0xDC00}, false},
		{"leading-empty-token", x("..."), x("|jpg"), true}, {"trailing-empty-token", x("..."), x("jpg|"), true},
	} {
		t.Run(item.name, func(t *testing.T) {
			extBefore, listBefore := slices.Clone(item.ext), slices.Clone(item.list)
			got, err := WAPAlbumUploadExtensionListed(item.list, item.ext, albumHelperASCIIlower)
			if err != nil || got != item.want || !slices.Equal(item.ext, extBefore) || !slices.Equal(item.list, listBefore) || (item.ext == nil) != (extBefore == nil) || (item.list == nil) != (listBefore == nil) {
				t.Fatal("source Listed vector differs/input mutated", got, item.want, err)
			}
		})
	}
}

func TestWAPAlbumUploadHelperDangerousVectors(t *testing.T) {
	x := legacy.TextFromString
	for _, item := range []struct {
		name string
		ext  legacy.Text
		want bool
	}{
		{"null", nil, true}, {"empty", x(""), true}, {"whitespace", x(" \t\u3000"), true},
		{"upper-trim", x(" ASPX "), true}, {"dot", x("."), false}, {"two-dots", x("..aspx"), false},
		{"continuous-fragment", x("asp|.aspx"), true}, {"not-a-set", x("asp|aspx"), false},
		{"js-not-in-list", x(".js"), false}, {"html-not-in-list", x(".html"), false},
		{"surrogate", append(x(".php"), 0xD800), false}, {"already-dotted", x(".aspx"), true},
		{"upper-fragment", x("ASA|.ASP"), true},
	} {
		t.Run(item.name, func(t *testing.T) {
			before, calls := slices.Clone(item.ext), []string{}
			wantLower := slices.Clone(item.ext)
			if item.name == "empty" || item.name == "whitespace" {
				wantLower = x("")
			}
			if item.name == "upper-trim" {
				wantLower = x("ASPX")
			}
			lower := func(value legacy.Text) (legacy.Text, error) {
				if !slices.Equal(value, wantLower) || (value == nil) != (wantLower == nil) {
					t.Fatal("Lower did not receive already-Trimmed input", value, wantLower)
				}
				calls = append(calls, "lower")
				return albumHelperASCIIlower(value)
			}
			starts := func(value, prefix legacy.Text) (bool, error) {
				calls = append(calls, "starts")
				if !slices.Equal(prefix, x(".")) {
					t.Fatal("StartsWith needle differs")
				}
				return len(value) >= len(prefix) && slices.Equal(value[:len(prefix)], prefix), nil
			}
			index := func(source, needle legacy.Text) (int, error) {
				calls = append(calls, "index")
				if !slices.Equal(source, x(albumHelperDangerSource)) {
					t.Fatal("dangerous source string differs")
				}
				return albumHelperLiteralIndex(source, needle)
			}
			got, err := WAPAlbumUploadDangerousExtension(item.ext, lower, starts, index)
			wantCalls := []string{"lower", "starts", "index"}
			if item.name == "null" {
				wantCalls = []string{}
			}
			if item.name == "empty" || item.name == "whitespace" {
				wantCalls = []string{"lower"}
			}
			if err != nil || got != item.want || !slices.Equal(before, item.ext) || (before == nil) != (item.ext == nil) || !slices.Equal(calls, wantCalls) {
				t.Fatal("dangerous UTF16/body order differs", got, item.want, err, calls)
			}
		})
	}
}

func TestWAPAlbumUploadHelperExtensionErrors(t *testing.T) {
	for _, kind := range []string{"ordinary", "pending"} {
		for _, stage := range []string{"danger-lower", "starts", "index", "listed-first-lower", "listed-second-lower"} {
			t.Run(kind+"/"+stage, func(t *testing.T) {
				marker := errors.New("culture failure marker")
				if kind == "pending" {
					marker = ErrWAPAlbumUploadPending
				}
				calls, lowers := []string{}, 0
				lower := func(value legacy.Text) (legacy.Text, error) {
					lowers++
					calls = append(calls, fmt.Sprintf("lower%d", lowers))
					if stage == "danger-lower" || stage == "listed-first-lower" && lowers == 1 || stage == "listed-second-lower" && lowers == 2 {
						return nil, marker
					}
					return slices.Clone(value), nil
				}
				starts := func(legacy.Text, legacy.Text) (bool, error) {
					calls = append(calls, "starts")
					if stage == "starts" {
						return false, marker
					}
					return false, nil
				}
				index := func(legacy.Text, legacy.Text) (int, error) {
					calls = append(calls, "index")
					if stage == "index" {
						return -1, marker
					}
					return -1, nil
				}
				var err error
				wantCalls := []string{"lower1"}
				if stage == "listed-first-lower" || stage == "listed-second-lower" {
					_, err = WAPAlbumUploadExtensionListed(legacy.TextFromString("jpg"), legacy.TextFromString("jpg"), lower)
					if stage == "listed-second-lower" {
						wantCalls = append(wantCalls, "lower2")
					}
				} else {
					_, err = WAPAlbumUploadDangerousExtension(legacy.TextFromString("jpg"), lower, starts, index)
					if stage != "danger-lower" {
						wantCalls = append(wantCalls, "starts")
					}
					if stage == "index" {
						wantCalls = append(wantCalls, "index")
					}
				}
				if err != marker || !slices.Equal(calls, wantCalls) {
					t.Fatal("culture error/order was swallowed or moved", err, calls, wantCalls)
				}
			})
		}
	}
}

func TestWAPAlbumUploadHelperExtensionCallbackSemantics(t *testing.T) {
	x := legacy.TextFromString
	for _, position := range []int{-1, 0, 7} {
		calls := 0
		got, err := WAPAlbumUploadDangerousExtension(x("asp"), albumHelperASCIIlower,
			func(legacy.Text, legacy.Text) (bool, error) { return true, nil },
			func(source, needle legacy.Text) (int, error) {
				calls++
				if !slices.Equal(needle, x("|asp|")) {
					t.Fatal("StartsWith replaced with direct first-unit check")
				}
				return position, nil
			})
		if err != nil || got != (position >= 0) || calls != 1 {
			t.Fatal("IndexOf result not observed", got, err)
		}
	}
	var lowerArgs []legacy.Text
	lower := func(value legacy.Text) (legacy.Text, error) {
		lowerArgs = append(lowerArgs, slices.Clone(value))
		return albumHelperASCIIlower(value)
	}
	if got, err := WAPAlbumUploadExtensionListed(x(" JPG|PNG "), x(" ..JPG "), lower); !got || err != nil || len(lowerArgs) != 2 || !slices.Equal(lowerArgs[0], x("JPG")) || !slices.Equal(lowerArgs[1], x(" JPG|PNG ")) {
		t.Fatal("Listed extension/list Lower order or token lowering differs", got, err, lowerArgs)
	}
	if got, err := WAPAlbumUploadDangerousExtension(nil, nil, nil, nil); !got || err != nil {
		t.Fatal("pure null body requires callbacks", got, err)
	}
	if got, err := WAPAlbumUploadExtensionListed(nil, nil, nil); got || err != nil {
		t.Fatal("pure null Listed body requires Lower", got, err)
	}
	if _, err := WAPAlbumUploadDangerousExtension(x("x"), nil, nil, nil); !errors.Is(err, ErrWAPAlbumUploadPending) {
		t.Fatal("missing Lower silently admitted", err)
	}
	if _, err := WAPAlbumUploadExtensionListed(nil, x("x"), nil); !errors.Is(err, ErrWAPAlbumUploadPending) {
		t.Fatal("missing Listed Lower silently admitted", err)
	}
}
