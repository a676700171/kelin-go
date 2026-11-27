package legacy

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
)

type ensureSaveTestException string

func (e ensureSaveTestException) Error() string { return string(e) }

type ensureSaveTestStream struct {
	length      func() (int64, error)
	position    func() (int64, error)
	setPosition func(int64) error
	read        func([]byte, int32, int32) (int32, error)
	close       func() error
}

func (s *ensureSaveTestStream) Length() (int64, error)   { return s.length() }
func (s *ensureSaveTestStream) Position() (int64, error) { return s.position() }
func (s *ensureSaveTestStream) SetPosition(v int64) error {
	return s.setPosition(v)
}
func (s *ensureSaveTestStream) Read(b []byte, off, count int32) (int32, error) {
	return s.read(b, off, count)
}
func (s *ensureSaveTestStream) Close() error { return s.close() }

type ensureSaveFixture struct {
	image                                      *WAPGDIImage
	steps                                      wapGDIEnsureSaveSteps
	stream                                     *ensureSaveTestStream
	events                                     []string
	lengths, reads, frames                     int
	firstLength, secondLength                  int64
	readCount                                  int32
	format                                     [16]byte
	dimensions                                 [][16]byte
	frameCount                                 int32
	rawErr, dimensionsErr                      error
	frameErr, positionErr, setErr, openErr     error
	allocateErr, readErr, closeErr, restoreErr error
}

func newEnsureSaveFixture(t *testing.T) *ensureSaveFixture {
	t.Helper()
	f := &ensureSaveFixture{image: &WAPGDIImage{rawData: []byte{9}}, firstLength: 4, secondLength: 4, readCount: 4, format: wapGDIGIFFormat, dimensions: [][16]byte{wapGDIFrameTime}, frameCount: 2}
	f.stream = &ensureSaveTestStream{
		length: func() (int64, error) {
			f.events = append(f.events, "length")
			f.lengths++
			if f.lengths == 1 {
				return f.firstLength, nil
			}
			return f.secondLength, nil
		},
		position: func() (int64, error) { f.events = append(f.events, "position"); return 17, f.positionErr },
		setPosition: func(v int64) error {
			f.events = append(f.events, fmt.Sprint("position:", v))
			if v == 0 {
				return f.setErr
			}
			if v != 17 {
				t.Fatal("wrong restored position")
			}
			return f.restoreErr
		},
		read: func(data []byte, offset, count int32) (int32, error) {
			f.events = append(f.events, fmt.Sprint("read:", count))
			f.reads++
			if offset != 0 || count != int32(f.secondLength) || len(data) != int(int32(f.firstLength)) || &data[0] != &f.image.rawData[0] {
				t.Fatal("single Read arguments or pre-Read cache assignment differ")
			}
			n := min(f.readCount, count, int32(len(data)))
			if f.readErr != nil {
				n = 2
			}
			for i := int32(0); i < n; i++ {
				data[i] = byte(i + 1)
			}
			return n, f.readErr
		},
		close: func() error { f.events = append(f.events, "close"); return f.closeErr },
	}
	f.steps = wapGDIEnsureSaveSteps{
		RawFormat: func(image *WAPGDIImage) ([16]byte, error) {
			f.events = append(f.events, "raw")
			if image != f.image {
				t.Fatal("wrong image")
			}
			return f.format, f.rawErr
		},
		Dimensions: func(*WAPGDIImage) ([][16]byte, error) {
			f.events = append(f.events, "dimensions")
			return f.dimensions, f.dimensionsErr
		},
		FrameCount: func(_ *WAPGDIImage, dimension [16]byte) (int32, error) {
			f.events = append(f.events, "frames")
			f.frames++
			if dimension != wapGDIFrameTime {
				t.Fatal("wrong Time GUID")
			}
			return f.frameCount, f.frameErr
		},
		OpenRead: func(name Text) (wapGDIEnsureSaveStream, error) {
			f.events = append(f.events, "open")
			if !slices.Equal(name, Text{'o', 'w', 'n'}) {
				t.Fatal("filename units changed")
			}
			return f.stream, f.openErr
		},
		NewBytes: func(length int64) ([]byte, error) {
			f.events = append(f.events, fmt.Sprint("allocate:", length))
			if f.allocateErr != nil {
				return nil, f.allocateErr
			}
			return make([]byte, int(length)), nil
		},
		Caught: func(err error) bool {
			f.events = append(f.events, "catch")
			for _, name := range []string{"UnauthorizedAccess", "DirectoryNotFound", "IO", "NotSupported", "ObjectDisposed", "Argument"} {
				if err == ensureSaveTestException(name) {
					return true
				}
			}
			return false
		},
	}
	return f
}

func TestWAPGDIEnsureSaveOrdering(t *testing.T) {
	for _, name := range []string{"non-gif", "no-time", "single-frame", "duplicate-first", "owned-full", "owned-short", "borrowed", "two-lengths", "allocate-error", "read-error", "position-error", "set-position-error", "open-error", "close-replaces", "restore-replaces", "frame-error", "conv-i4", "zero-array", "raw-error", "dimensions-error"} {
		t.Run(name, func(t *testing.T) {
			f := newEnsureSaveFixture(t)
			var stream wapGDIEnsureSaveStream
			want := []string{"raw", "dimensions", "frames", "open", "length", "allocate:4", "length", "read:4", "close"}
			wantData := []byte{1, 2, 3, 4}
			var wantErr error
			switch name {
			case "non-gif":
				f.format[0] = 0xaf
				want, wantData = []string{"raw"}, []byte{9}
			case "no-time":
				f.dimensions = [][16]byte{{1}}
				f.steps.FrameCount = nil
				want, wantData = []string{"raw", "dimensions"}, []byte{9}
			case "single-frame", "duplicate-first":
				f.frameCount = 1
				if name == "duplicate-first" {
					f.dimensions = append(f.dimensions, wapGDIFrameTime)
				}
				want, wantData = []string{"raw", "dimensions", "frames"}, []byte{9}
			case "owned-short", "two-lengths", "conv-i4":
				f.readCount = 2
				wantData = []byte{1, 2, 0, 0}
				if name == "two-lengths" || name == "conv-i4" {
					f.secondLength = 2
					want[7] = "read:2"
				}
				if name == "conv-i4" {
					// The native oracle qualifies truncation only at the second
					// Length; first-array allocation retains its original length.
					f.secondLength += 1 << 32
				}
			case "zero-array":
				f.firstLength, f.secondLength = 0, 0
				want[5], want[7], wantData = "allocate:0", "read:0", []byte{}
				f.stream.read = func(data []byte, offset, count int32) (int32, error) {
					f.reads++
					f.events = append(f.events, "read:0")
					if data == nil || f.image.rawData == nil || len(data) != 0 || offset != 0 || count != 0 {
						t.Fatal("zero array was replaced with nil or Read skipped")
					}
					return 0, nil
				}
			case "raw-error":
				f.rawErr = ensureSaveTestException("IO")
				wantErr, want, wantData = f.rawErr, []string{"raw"}, []byte{9}
			case "dimensions-error":
				f.dimensionsErr = ensureSaveTestException("IO")
				f.steps.FrameCount = nil
				wantErr, want, wantData = f.dimensionsErr, []string{"raw", "dimensions"}, []byte{9}
			case "borrowed", "position-error", "set-position-error", "restore-replaces":
				stream = f.stream
				want = []string{"raw", "dimensions", "frames", "position", "position:0", "length", "allocate:4", "length", "read:4", "position:17"}
				if name == "position-error" {
					f.positionErr = ensureSaveTestException("IO")
					want, wantData = append(want[:4], "catch"), []byte{9}
				} else if name == "set-position-error" {
					f.setErr = ensureSaveTestException("IO")
					want, wantData = append(want[:5], "catch"), []byte{9}
				} else if name == "restore-replaces" {
					f.readErr, f.restoreErr = ensureSaveTestException("NullReference"), ensureSaveTestException("NotSupported")
					want, wantData = append(want, "catch"), []byte{1, 2, 0, 0}
				}
			case "allocate-error":
				f.allocateErr = ensureSaveTestException("Overflow")
				wantErr = f.allocateErr
				want, wantData = append(want[:6], "close", "catch"), []byte{9}
			case "read-error", "close-replaces":
				f.readErr = ensureSaveTestException("IO")
				if name == "close-replaces" {
					f.readErr, f.closeErr = ensureSaveTestException("NullReference"), ensureSaveTestException("Argument")
				}
				want, wantData = append(want, "catch"), []byte{1, 2, 0, 0}
			case "open-error":
				f.openErr = ensureSaveTestException("IO")
				want, wantData = []string{"raw", "dimensions", "frames", "open", "catch"}, []byte{9}
			case "frame-error":
				f.frameErr = ensureSaveTestException("IO")
				wantErr = f.frameErr
				want, wantData = []string{"raw", "dimensions", "frames"}, []byte{9}
			}
			err := wapGDIEnsureSave(f.image, Text{'o', 'w', 'n'}, stream, f.steps)
			if name == "open-error" {
				var null *wapGDIEnsureSaveNullReference
				if !errors.As(err, &null) || null.CLRType() != "System.NullReferenceException" || errors.Is(err, f.openErr) {
					t.Fatal("failed OpenRead did not get replaced by finally null.Position", err)
				}
			} else if err != wantErr {
				t.Fatal("wrong outer catch/replacement result", err, wantErr)
			}
			if !reflect.DeepEqual(f.events, want) || !slices.Equal(f.image.rawData, wantData) || f.reads > 1 || f.frames > 1 {
				t.Fatalf("ordering/cache/counts differ: %v / %v", f.events, f.image.rawData)
			}
		})
	}
}

func TestWAPGDIEnsureSaveCatchBoundaries(t *testing.T) {
	for _, name := range []string{"UnauthorizedAccess", "DirectoryNotFound", "IO", "NotSupported", "ObjectDisposed", "Argument", "NullReference", "Overflow", "OOM", "Pending"} {
		t.Run(name, func(t *testing.T) {
			f := newEnsureSaveFixture(t)
			f.readErr = ensureSaveTestException(name)
			if name == "Pending" {
				f.readErr = fmt.Errorf("unqualified Read: %w", ErrWAPGDIPending)
				f.closeErr = ensureSaveTestException("IO")
			}
			err := wapGDIEnsureSave(f.image, Text{'o', 'w', 'n'}, nil, f.steps)
			if name == "Pending" {
				if !errors.Is(err, ErrWAPGDIPending) || slices.Contains(f.events, "catch") {
					t.Fatal("finally replacement swallowed an unqualified path", err)
				}
			} else if name == "NullReference" || name == "Overflow" || name == "OOM" {
				if err != f.readErr {
					t.Fatal("unhandled exception changed", err)
				}
			} else if err != nil {
				t.Fatal("qualified six-catch predicate not applied", err)
			}
			if !slices.Equal(f.image.rawData, []byte{1, 2, 0, 0}) || f.reads != 1 || slices.Index(f.events, "close") < slices.Index(f.events, "read:4") {
				t.Fatal("partial cache was rolled back or Read/Close changed")
			}
		})
	}
}
