package legacy

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

func (g *wapGDINative) frameDimensions(image *WAPGDIImage) ([][16]byte, error) {
	if err := g.image(image); err != nil {
		return nil, err
	}
	var count uint32
	release := wapGDIPin(&count)
	defer release()
	if err := g.call("Image.FrameDimensionsList.count", "GdipImageGetFrameDimensionsCount", image.handle, uintptr(unsafe.Pointer(&count))); err != nil {
		runtime.KeepAlive(image)
		return nil, err
	}
	if count == 0 || count > 64 {
		runtime.KeepAlive(image)
		return nil, wapGDIPending("FrameDimensionsList allocation/empty-list domain")
	}
	dimensions := make([][16]byte, int(count))
	releaseDimensions := wapGDIPin(&dimensions[0][0])
	defer releaseDimensions()
	err := g.call("Image.FrameDimensionsList.list", "GdipImageGetFrameDimensionsList", image.handle, uintptr(unsafe.Pointer(&dimensions[0][0])), uintptr(count))
	runtime.KeepAlive(image)
	runtime.KeepAlive(dimensions)
	return dimensions, err
}

func (g *wapGDINative) frameCount(image *WAPGDIImage, dimension [16]byte) (int32, error) {
	if err := g.image(image); err != nil {
		return 0, err
	}
	var count uint32
	release := wapGDIPin(&count, &dimension[0])
	defer release()
	err := g.call("Image.GetFrameCount", "GdipImageGetFrameCount", image.handle, uintptr(unsafe.Pointer(&dimension[0])), uintptr(unsafe.Pointer(&count)))
	runtime.KeepAlive(image)
	return int32(count), err
}

// The normal-file adapter retains File.OpenRead's Read/ShareRead and 4096-byte
// buffering. Failed native I/O is not a qualified CLR catch/text mapping.
type wapGDIOwnedRead struct {
	file   *os.File
	buffer *bufio.Reader
	closed bool
}

func wapGDIOperationPending(stage string, err error) error {
	return fmt.Errorf("%w: %s: %w", ErrWAPGDIPending, stage, err)
}

func wapGDIOrdinaryFileName(path Text) ([]uint16, error) {
	name, err := wapGDIFromFileName(path)
	if err != nil {
		return nil, err
	}
	for at := path.String(); ; at = filepath.Dir(at) {
		wide, err := syscall.UTF16PtrFromString(at)
		if err != nil {
			return nil, wapGDIOperationPending("FileStream ancestor name", err)
		}
		attrs, err := syscall.GetFileAttributes(wide)
		if err == nil && attrs&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return nil, wapGDIPending("FileStream reparse input domain")
		}
		if err != nil && !errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) && !errors.Is(err, syscall.ERROR_PATH_NOT_FOUND) {
			return nil, wapGDIOperationPending("FileStream ancestor attributes", err)
		}
		if filepath.Dir(at) == at {
			break
		}
	}
	return name, nil
}

func wapGDIOpenRead(path Text) (wapGDIEnsureSaveStream, error) {
	name, err := wapGDIOrdinaryFileName(path)
	if err != nil {
		return nil, err
	}
	release := wapGDIPin(&name[0])
	defer release()
	handle, err := syscall.CreateFile(&name[0], syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	runtime.KeepAlive(name)
	if err != nil {
		return nil, wapGDIOperationPending("File.OpenRead", err)
	}
	file := os.NewFile(uintptr(handle), path.String())
	return &wapGDIOwnedRead{file: file, buffer: bufio.NewReaderSize(file, 4096)}, nil
}

func (s *wapGDIOwnedRead) Length() (int64, error) {
	if s.closed {
		return 0, wapGDIPending("FileStream.Length disposed domain")
	}
	info, err := s.file.Stat()
	if err != nil {
		return 0, wapGDIOperationPending("FileStream.Length", err)
	}
	if !info.Mode().IsRegular() {
		return 0, wapGDIPending("FileStream.Length ordinary file domain")
	}
	return info.Size(), nil
}

func (s *wapGDIOwnedRead) Position() (int64, error) {
	if s.closed {
		return 0, wapGDIPending("FileStream.Position disposed domain")
	}
	position, err := s.file.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, wapGDIOperationPending("FileStream.Position", err)
	}
	return position - int64(s.buffer.Buffered()), nil
}

func (s *wapGDIOwnedRead) SetPosition(position int64) error {
	if s.closed || position < 0 {
		return wapGDIPending("FileStream.Position setter disposed/negative domain")
	}
	if _, err := s.file.Seek(position, io.SeekStart); err != nil {
		return wapGDIOperationPending("FileStream.Position setter", err)
	}
	s.buffer.Reset(s.file)
	return nil
}

func (s *wapGDIOwnedRead) Read(data []byte, offset, count int32) (int32, error) {
	if s.closed || offset < 0 || count < 0 || int64(offset)+int64(count) > int64(len(data)) {
		return 0, wapGDIPending("FileStream.Read disposed/argument domain")
	}
	if count == 0 {
		return 0, nil
	}
	n, err := s.buffer.Read(data[int(offset) : int(offset)+int(count)])
	if err != nil && !errors.Is(err, io.EOF) {
		return int32(n), wapGDIOperationPending("FileStream.Read", err)
	}
	return int32(n), nil
}

func (s *wapGDIOwnedRead) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	if err := s.file.Close(); err != nil {
		return wapGDIOperationPending("FileStream.Close", err)
	}
	return nil
}

func wapGDINormalBytes(length int64) ([]byte, error) {
	// This is a qualification boundary, not a replacement upload size rule.
	// Large/negative lengths remain Pending. Runtime OOM/pressure is not
	// classified by make and is not a qualified CLR allocation-error domain.
	if length < 0 || length > 16<<20 {
		return nil, wapGDIPending("managed byte[] normal allocation domain")
	}
	return make([]byte, int(length)), nil
}

func (g *wapGDINative) ensureSaveImage(image *WAPGDIImage, path Text) error {
	return wapGDIEnsureSave(image, path, nil, wapGDIEnsureSaveSteps{
		RawFormat: g.rawFormat, Dimensions: g.frameDimensions, FrameCount: g.frameCount,
		OpenRead: wapGDIOpenRead, NewBytes: wapGDINormalBytes,
	})
}

func wapGDIWriteRawCache(path Text, data []byte) error {
	name, err := wapGDIOrdinaryFileName(path)
	if err != nil {
		return err
	}
	release := wapGDIPin(&name[0])
	defer release()
	// File.OpenWrite is OpenOrCreate/Write/ShareNone, offset zero: no truncate.
	handle, err := syscall.CreateFile(&name[0], syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	runtime.KeepAlive(name)
	if err != nil {
		return wapGDIOperationPending("cached Image.Save File.OpenWrite", err)
	}
	file := os.NewFile(uintptr(handle), path.String())
	buffer := bufio.NewWriterSize(file, 4096)
	n, writeErr := buffer.Write(data)
	if n != len(data) && writeErr == nil {
		writeErr = io.ErrShortWrite
	}
	flushErr := buffer.Flush()
	closeErr := file.Close()
	if err := errors.Join(writeErr, flushErr, closeErr); err != nil {
		return wapGDIOperationPending("cached Image.Save Write/Close", err)
	}
	return nil
}
