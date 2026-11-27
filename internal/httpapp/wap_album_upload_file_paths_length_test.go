package httpapp

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPAlbumUploadFilePathsLengthCapturedErrors(t *testing.T) {
	fixture := albumFilePathsNative(t)
	count := 0
	for _, profile := range fixture.Profiles {
		options := WAPAlbumUploadFilePathOptions{WorkingDirectory: profile.CWD}
		for _, row := range profile.Results {
			if !strings.HasSuffix(row.Name, "/long-name") || row.Operation == "Path.GetFileName" {
				continue
			}
			count++
			t.Run(profile.Profile+"/"+row.Name+"/"+row.Operation, func(t *testing.T) {
				if row.Returned || row.Type != "System.IO.PathTooLongException" {
					t.Fatal("saved long component observation changed")
				}
				before := slices.Clone(row.Input)
				got, err := albumUploadPathFullName(options, row.Input)
				switch row.Operation {
				case "Path.GetFullPath", "FileInfo.FullName":
				case "FileInfo.Extension":
					if err == nil {
						got = albumUploadPathExtension(got)
					}
				default:
					t.Fatal("unknown captured long component operation")
				}
				albumFilePathsAssert(t, got, row.Output, err, row.Type)
				if !slices.Equal(row.Input, before) {
					t.Fatal("captured UTF16 argument changed")
				}
			})
		}
	}
	if count != 12 {
		t.Fatal("incremental captured-error coverage differs", count)
	}
}

func TestWAPAlbumUploadFilePathsLengthBoundaries(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows UTF16 length intersection")
	}
	x := legacy.TextFromString
	abs := func(units legacy.Text) legacy.Text { return append(x(`D:\`), units...) }
	pair255 := append(x(strings.Repeat("a", 253)), 0xD83D, 0xDE00)
	pair256 := append(x(strings.Repeat("a", 254)), 0xD83D, 0xDE00)
	isolated255 := append(x(strings.Repeat("a", 254)), 0xD800)
	total259 := x(`D:\` + strings.Repeat("a", 127) + `\` + strings.Repeat("b", 128))
	total260 := x(`D:\` + strings.Repeat("a", 128) + `\` + strings.Repeat("b", 128))
	options := WAPAlbumUploadFilePathOptions{WorkingDirectory: `D:\kelin-go`}
	for _, item := range []struct {
		name     string
		input    legacy.Text
		want     legacy.Text
		kind     string
		pending  bool
		basename bool
	}{
		{name: "absolute255", input: abs(x(strings.Repeat("a", 255))), want: abs(x(strings.Repeat("a", 255)))},
		{name: "absolute256", input: abs(x(strings.Repeat("a", 256))), kind: "System.IO.PathTooLongException"},
		{name: "pair255", input: abs(pair255), want: abs(pair255)},
		{name: "pair256", input: abs(pair256), kind: "System.IO.PathTooLongException"},
		{name: "isolated255", input: abs(isolated255), want: abs(isolated255)},
		{name: "total259", input: total259, want: total259},
		{name: "total260", input: total260, pending: true},
		{name: "total600", input: x(`D:\` + strings.Repeat("a", 200) + `\` + strings.Repeat("b", 200) + `\` + strings.Repeat("c", 195)), pending: true},
		{name: "component-before-total", input: x(`D:\` + strings.Repeat("a", 256) + `\b`), kind: "System.IO.PathTooLongException"},
		{name: "long-parent", input: x(`D:\` + strings.Repeat("a", 256) + `\..\photo.jpg`), pending: true},
		{name: "long-space", input: abs(x(strings.Repeat("a", 255) + " ")), pending: true},
		{name: "long-dot", input: abs(x(strings.Repeat("a", 255) + ".")), pending: true},
		{name: "long-nbsp", input: abs(append(x(strings.Repeat("a", 255)), 160)), pending: true},
		{name: "long-device", input: abs(x("NUL." + strings.Repeat("a", 260))), pending: true},
		{name: "filename-no-length-bound", input: abs(x(strings.Repeat("a", 600))), want: x(strings.Repeat("a", 600)), basename: true},
		{name: "short-parent", input: x(`D:\folder\..\photo.jpg`), want: x(`D:\photo.jpg`)},
		{name: "short-nbsp", input: append(x(`D:\photo.jpg`), 160), want: x(`D:\photo.jpg`)},
		{name: "total-parent-cancellation", input: append(slices.Clone(total260), x(`\..\photo.jpg`)...), pending: true},
		{name: "mixed-dot-nbsp", input: append(x(`D:\photo.`), 160), pending: true},
		{name: "mixed-dot133", input: append(x(`D:\photo.`), 133), pending: true},
		{name: "mixed-parent-nbsp", input: append(x(`D:\folder\..`), 160), pending: true},
		{name: "mixed-tail-sequence", input: append(x(`D:\photo.`), 160, 32, 133), pending: true},
		{name: "trailing-control", input: append(x(`D:\photo.jpg`), 9, 13), pending: true},
		{name: "embedded-control", input: append(append(x(`D:\ph`), 9), x("oto.jpg")...), kind: "System.ArgumentException"},
		{name: "all-whitespace-control", input: x("\t"), kind: "System.ArgumentException"},
		{name: "invalid-trailing-control", input: append(x(`D:\bad|photo`), 9), kind: "System.ArgumentException"},
		{name: "filename-trailing-control", input: append(x(`D:\photo`), 9), kind: "System.ArgumentException", basename: true},
		{name: "reverse-dot-nbsp", input: append(x(`D:\photo.`), 160, '.'), pending: true},
		{name: "reverse-dot133", input: append(x(`D:\photo.`), 133, '.'), pending: true},
		{name: "wide-whitespace", input: legacy.Text{0x2003, 0x3000}, pending: true},
		{name: "wide-whitespace-control", input: legacy.Text{0x2003, 0x3000, 9}, pending: true},
		{name: "wide-whitespace256", input: slices.Repeat(legacy.Text{0x2003}, 256), pending: true},
	} {
		t.Run(item.name, func(t *testing.T) {
			before := slices.Clone(item.input)
			var got legacy.Text
			var err error
			if item.basename {
				got, err = albumUploadPathFileName(item.input)
			} else {
				got, err = albumUploadPathFullName(options, item.input)
			}
			if item.pending {
				if got != nil || !errors.Is(err, auth.ErrWAPAlbumUploadPending) {
					t.Fatal("unknown normalization profile admitted", got, err)
				}
			} else {
				albumFilePathsAssert(t, got, item.want, err, item.kind)
			}
			if !slices.Equal(before, item.input) {
				t.Fatal("length resolution mutated UTF16 input")
			}
		})
	}
}

func TestWAPAlbumUploadFilePathsLengthNativeBuffer(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows UTF16 buffer expansion")
	}
	for _, unit := range []uint16{9, 10, 11, 12, 13, 32, 133, 160} {
		if !albumUploadPathTrailingTrimUnit(unit) {
			t.Fatal("missing Framework path trim unit", unit)
		}
	}
	for _, unit := range []uint16{0, 8, 14, 31, 0x2003, 0x3000, 0xD800} {
		if albumUploadPathTrailingTrimUnit(unit) {
			t.Fatal("path trim incorrectly uses general Unicode whitespace", unit)
		}
	}
	x := legacy.TextFromString
	pair260 := append(x(`D:\`+strings.Repeat("a", 128)+`\`+strings.Repeat("b", 126)), 0xD83D, 0xDE00)
	for _, item := range []struct {
		name        string
		input, want legacy.Text
	}{
		{"capacity260", x(`D:\` + strings.Repeat("a", 128) + `\` + strings.Repeat("b", 128)), x(`D:\` + strings.Repeat("a", 128) + `\` + strings.Repeat("b", 128))},
		{"capacity600", x(`D:\` + strings.Repeat("a", 200) + `\` + strings.Repeat("b", 200) + `\` + strings.Repeat("c", 195)), x(`D:\` + strings.Repeat("a", 200) + `\` + strings.Repeat("b", 200) + `\` + strings.Repeat("c", 195))},
		{"capacity3017", x(`D:\` + strings.Join(slices.Repeat([]string{strings.Repeat("a", 200)}, 15), `\`)), x(`D:\` + strings.Join(slices.Repeat([]string{strings.Repeat("a", 200)}, 15), `\`))},
		{"pair260", pair260, slices.Clone(pair260)},
		{"trim133", append(x(`D:\photo`), 133), x(`D:\photo`)},
		{"trim160", append(x(`D:\photo`), 160), x(`D:\photo`)},
	} {
		t.Run(item.name, func(t *testing.T) {
			before := slices.Clone(item.input)
			got, err := albumUploadNativeFullPath(item.input)
			albumFilePathsAssert(t, got, item.want, err, "")
			if !slices.Equal(before, item.input) {
				t.Fatal("buffer expansion changed original UTF16 input")
			}
		})
	}
}

func TestWAPAlbumUploadFilePathsLengthSubmitCtor(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows UTF16 Submit constructor prefix")
	}
	x := legacy.TextFromString
	for _, reference := range []bool{false, true} {
		for _, pending := range []bool{false, true} {
			t.Run(fmt.Sprintf("reference-%t/pending-%t", reference, pending), func(t *testing.T) {
				root := albumUploadSpoolDirectory(t)
				h, _ := albumUploadHTTPTransport(t, strings.NewReader(""), nil)
				t.Cleanup(func() {
					if err := h.CloseAlbumUpload(); err != nil {
						t.Error(err)
					}
				})
				h.options.AlbumUploadFilePaths = &WAPAlbumUploadFilePathOptions{WorkingDirectory: root}
				p := h.bindAlbumUploadFilePaths(auth.WAPAlbumUploadPageSteps{ReferenceTemplate: reference})
				s := auth.NewWAPAlbumUploadState(x("saved"), nil)
				s.SiteID, s.Num = x("1000"), 1
				calls := []string{}
				p.RequestValue = func(legacy.Text) (legacy.Text, error) { return x(""), nil }
				p.DatePath = func() (legacy.Text, error) { return x("2026/11/11/"), nil }
				p.MapPath = func(legacy.Text) (legacy.Text, error) { return x(root + "\\new"), nil }
				p.DirectoryExists = func(legacy.Text) (bool, error) { calls = append(calls, "exists"); return false, nil }
				p.CreateDirectory = func(path legacy.Text) error { calls = append(calls, "create"); return os.Mkdir(path.String(), 0700) }
				p.Files = func() (any, error) { calls = append(calls, "files"); return true, nil }
				p.FileCount = func(any) (int32, error) { return 1, nil }
				p.FileAt = func(any, int32) (any, error) { return true, nil }
				p.FileName = func(any) (legacy.Text, error) {
					calls = append(calls, "filename")
					name := `D:\` + strings.Repeat("a", 256)
					if pending {
						name += `\..\photo.jpg`
					}
					return x(name), nil
				}
				p.Lower = legacy.CLRLowerZhCN
				p.StreamLength = func(any) (int64, error) { t.Fatal("stream length after failed constructor"); return 0, nil }
				p.ContentLength = func(any) (int64, error) { t.Fatal("content length after failed constructor"); return 0, nil }
				p.ModelText = func(any, string) (legacy.Text, error) {
					t.Fatal("model after failed constructor/empty title")
					return nil, nil
				}
				p.ExceptionText = func(err error) (legacy.Text, error) {
					var original interface{ CLRType() string }
					if pending || errors.Is(err, auth.ErrWAPAlbumUploadPending) || !errors.As(err, &original) || original.CLRType() != "System.IO.PathTooLongException" {
						t.Fatal("formatter did not receive actual CLR constructor failure", err)
					}
					calls = append(calls, "format")
					return x("controlled PathTooLong constructor text"), nil
				}
				err := auth.SubmitWAPAlbumUpload(s, p)
				wantCalls := []string{"exists", "create", "files", "filename"}
				if reference {
					wantCalls = append(wantCalls, "filename")
				}
				if pending {
					if !errors.Is(err, auth.ErrWAPAlbumUploadPending) || s.INFO.String() != "" || s.ERROR.String() != "" {
						t.Fatal("Pending swallowed in constructor catch", err, s.INFO, s.ERROR)
					}
				} else if reference {
					if err != nil || s.INFO.String() != "NULL" || s.ERROR.String() != "" {
						t.Fatal("S long constructor catch/empty title differs", err, s.INFO, s.ERROR)
					}
				} else {
					wantCalls = append(wantCalls, "format")
					if err != nil || s.INFO.String() != "" || s.ERROR.String() != "controlled PathTooLong constructor text" {
						t.Fatal("F long constructor outer exception differs", err, s.INFO, s.ERROR)
					}
				}
				if !slices.Equal(calls, wantCalls) {
					t.Fatal("constructor effect prefix differs", calls, wantCalls)
				}
				if info, err := os.Stat(root + "\\new"); err != nil || !info.IsDir() {
					t.Fatal("failed constructor compensated prior directory creation", err)
				}
			})
		}
	}
}
