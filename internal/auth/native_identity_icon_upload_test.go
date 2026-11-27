package auth

import (
	"bytes"
	"context"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

type nativeIdentityIconFixture struct {
	trace  []string
	spaces []int64
	logs   []WAPAlbumUploadLog
	paths  []string
	fail   string
}

func (f *nativeIdentityIconFixture) UpdateAlbumSpace(_ context.Context, _ NativeAlbumScope, space int64) (NativeAlbumReceipt, error) {
	f.trace = append(f.trace, "space")
	f.spaces = append(f.spaces, space)
	r := NativeAlbumReceipt{Stage: "space", Attempted: true, Committed: true, ReadBackVerified: true}
	if f.fail == "space" {
		return r, errors.New("space readback failed")
	}
	return r, nil
}
func (f *nativeIdentityIconFixture) InsertAlbumUploadLog(_ context.Context, _ NativeAlbumScope, entry WAPAlbumUploadLog) (NativeAlbumReceipt, error) {
	f.trace = append(f.trace, "log")
	f.logs = append(f.logs, entry)
	r := NativeAlbumReceipt{Stage: "log", Attempted: true, Committed: true, ReadBackVerified: true}
	if f.fail == "log" {
		return r, errors.New("log readback failed")
	}
	return r, nil
}

func nativeIdentityIconTestSteps(f *nativeIdentityIconFixture) NativeIdentityIconUploadSteps {
	return NativeIdentityIconUploadSteps{Store: f,
		Clock: func() (legacy.CLRDateTimeValue, error) {
			f.trace = append(f.trace, "clock")
			return legacy.CLRBusinessDateTime(time.Date(2026, 11, 19, 1, 2, 3, 0, legacy.Shanghai()), 2)
		},
		DatePath: func() (legacy.Text, error) {
			f.trace = append(f.trace, "date")
			return legacy.TextFromString("202611/19/"), nil
		},
		Extension: func(name legacy.Text) (legacy.Text, error) {
			value := name.String()
			index := strings.LastIndexByte(value, '.')
			if index < 0 {
				return legacy.Text{}, nil
			}
			return legacy.TextFromString(value[index:]), nil
		},
		IndexOf: func(a, b legacy.Text) (int, error) { return strings.Index(a.String(), b.String()), nil },
		EnsureDirectory: func(_ context.Context, _ legacy.Text) error {
			f.trace = append(f.trace, "directory")
			if f.fail == "directory" {
				return errors.New("directory failed")
			}
			return nil
		},
		SaveStream: func(_ context.Context, path legacy.Text, r io.Reader, size int64) (NativeAlbumReceipt, error) {
			f.trace = append(f.trace, "save")
			f.paths = append(f.paths, path.String())
			data, err := io.ReadAll(r)
			out := NativeAlbumReceipt{Stage: "save", Path: path.String(), Bytes: int64(len(data)), Attempted: true, Committed: err == nil, ReadBackVerified: err == nil}
			if f.fail == "save" {
				return out, errors.New("save readback failed")
			}
			if int64(len(data)) != size {
				return out, io.ErrUnexpectedEOF
			}
			return out, err
		},
	}
}
func nativeIdentityIconTestFile(name string, size int) NativeAlbumUploadFile {
	data := bytes.Repeat([]byte{'x'}, size)
	return NativeAlbumUploadFile{Name: legacy.TextFromString(name), Length: int64(size), Reader: func() (io.Reader, error) { return bytes.NewReader(data), nil }}
}
func nativeIdentityIconTestInput(files ...NativeAlbumUploadFile) NativeIdentityIconUploadInput {
	return NativeIdentityIconUploadInput{Scope: NativeAlbumScope{SiteID: 1000, ActorID: 1001, ClassID: 0}, Site: &SiteInfo{UserID: 1000, MySpace: 10, SiteSpace: 100, MaxFileSize: 100}, SubjectName: legacy.TextFromString("submitted"), Files: files}
}

func TestNativeIdentityIconsOriginalPrefixAndPriority(t *testing.T) {
	f := &nativeIdentityIconFixture{}
	out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("A.JPG", 2050)), nativeIdentityIconTestSteps(f))
	want := "/UploadFiles/1000/202611/19/1001-202611190102030.jpg"
	if err != nil || out.SubjectName.String() != want || !out.Attempted || out.RetryForbidden || len(out.Receipts) != 3 ||
		!reflect.DeepEqual(f.trace, []string{"clock", "date", "space", "log", "date", "directory", "save"}) || f.spaces[0] != 12 || f.paths[0] != want {
		t.Fatal("original prefix or uploaded-name priority changed", err, out, f)
	}
	if f.logs[0].Title.String() != "\u8eab\u4efd\u56fe\u6807" || f.logs[0].ClassID.String() != "1" || f.logs[0].Size.String() != "2" || f.logs[0].Extension.String() != ".jpg" {
		t.Fatal("original log input changed", f.logs[0])
	}
}
func TestNativeIdentityIconsMultipleFilesUseOriginalSiteSnapshot(t *testing.T) {
	f := &nativeIdentityIconFixture{}
	out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.jpg", 2048), nativeIdentityIconTestFile("b.png", 3072)), nativeIdentityIconTestSteps(f))
	if err != nil || !reflect.DeepEqual(f.spaces, []int64{12, 13}) || len(out.SavedURLs) != 2 || !strings.HasSuffix(out.SubjectName.String(), "31.png") {
		t.Fatal("space was accumulated or first image won", err, out, f.spaces)
	}
}
func TestNativeIdentityIconsQuotaNoticesDoNotStopSaving(t *testing.T) {
	for _, info := range []string{"NOTSPACE", "MAXFILE"} {
		f := &nativeIdentityIconFixture{}
		in := nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.jpg", 2048))
		if info == "NOTSPACE" {
			in.Site.SiteSpace = 0
		} else {
			in.Site.MaxFileSize = 0
		}
		out, err := UploadNativeIdentityIcons(context.Background(), in, nativeIdentityIconTestSteps(f))
		if err != nil || out.INFO != info || out.Aborted || len(out.SavedURLs) != 1 || len(f.logs) != 1 {
			t.Fatal("original notice incorrectly stopped side effects", info, err, out)
		}
	}
}
func TestNativeIdentityIconsSubstringExtensionAndEmptyExtension(t *testing.T) {
	for _, name := range []string{"a.p", "extensionless"} {
		f := &nativeIdentityIconFixture{}
		out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile(name, 1)), nativeIdentityIconTestSteps(f))
		if err != nil || out.Aborted || len(out.SavedURLs) != 1 || f.logs[0].Size.String() != "0" {
			t.Fatal("source IndexOf/size-zero inputs were replaced with a new policy", name, err, out)
		}
	}
}
func TestNativeIdentityIconsInvalidExtensionReturnsBeforeDefinition(t *testing.T) {
	f := &nativeIdentityIconFixture{}
	out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.exe", 1)), nativeIdentityIconTestSteps(f))
	if err != nil || !out.Aborted || out.INFO != "NULL" || out.Attempted || len(f.spaces) != 0 || out.SubjectName.String() != "submitted" {
		t.Fatal("invalid extension mutated storage or lost source fields", err, out)
	}
}
func TestNativeIdentityIconsEmptyFilenameAndFileInfoFailureBreak(t *testing.T) {
	for _, badInfo := range []bool{false, true} {
		f := &nativeIdentityIconFixture{}
		first := nativeIdentityIconTestFile("", 1)
		steps := nativeIdentityIconTestSteps(f)
		if badInfo {
			first.Name = legacy.TextFromString("bad")
			steps.Extension = func(legacy.Text) (legacy.Text, error) { return nil, errors.New("FileInfo failed") }
		}
		out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(first, nativeIdentityIconTestFile("a.jpg", 1)), steps)
		if err != nil || out.Aborted || out.Attempted || len(f.trace) != 0 || out.SubjectName.String() != "submitted" {
			t.Fatal("empty/invalid client name skipped instead of breaking", err, out, f.trace)
		}
	}
}
func TestNativeIdentityIconsDatePathIsObservedTwice(t *testing.T) {
	f := &nativeIdentityIconFixture{}
	steps := nativeIdentityIconTestSteps(f)
	calls := 0
	steps.DatePath = func() (legacy.Text, error) {
		calls++
		return legacy.TextFromString("202611/" + strconvForIdentityFixture(calls) + "/"), nil
	}
	out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.jpg", 1)), steps)
	if err != nil || calls != 2 || !strings.Contains(out.SubjectName.String(), "/1/") || !strings.Contains(f.paths[0], "/2/") || out.SubjectName.String() == f.paths[0] {
		t.Fatal("original midnight URL/file distinction was collapsed", err, out, f.paths)
	}
}
func strconvForIdentityFixture(number int) string {
	if number == 1 {
		return "1"
	}
	return "2"
}
func TestNativeIdentityIconsLateFailuresRetainTruthfulPrefix(t *testing.T) {
	for _, stage := range []string{"space", "log", "directory", "save"} {
		f := &nativeIdentityIconFixture{fail: stage}
		out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.jpg", 1)), nativeIdentityIconTestSteps(f))
		if err == nil || !out.Attempted || !out.RetryForbidden || out.SubjectName.String() != "submitted" || len(out.Receipts) == 0 {
			t.Fatal("failure lost prefix or fabricated saved name", stage, err, out)
		}
	}
}
func TestNativeIdentityIconsRejectMissingDependenciesBeforeWrites(t *testing.T) {
	f := &nativeIdentityIconFixture{}
	steps := nativeIdentityIconTestSteps(f)
	steps.SaveStream = nil
	out, err := UploadNativeIdentityIcons(context.Background(), nativeIdentityIconTestInput(nativeIdentityIconTestFile("a.jpg", 1)), steps)
	if !errors.Is(err, ErrNativeIdentityIconUpload) || out.Attempted || len(f.trace) != 0 {
		t.Fatal("unbound dependency began original side effects", err, out)
	}
}
