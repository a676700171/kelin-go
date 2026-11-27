package legacy

import (
	"errors"
	"fmt"
)

// These private seams model Image.EnsureSave, not HTTP SaveAs or a generic
// copy loop. Windows bindings and CLR exception classification are separate.
type wapGDIEnsureSaveStream interface {
	Length() (int64, error)
	Position() (int64, error)
	SetPosition(int64) error
	Read([]byte, int32, int32) (int32, error)
	Close() error
}

type wapGDIEnsureSaveSteps struct {
	RawFormat  func(*WAPGDIImage) ([16]byte, error)
	Dimensions func(*WAPGDIImage) ([][16]byte, error)
	FrameCount func(*WAPGDIImage, [16]byte) (int32, error)
	OpenRead   func(Text) (wapGDIEnsureSaveStream, error)
	NewBytes   func(int64) ([]byte, error)
	Caught     func(error) bool
}

var wapGDIFrameTime = [16]byte{0x6d, 0xbd, 0xed, 0x6a, 0xb5, 0x3f, 0x8a, 0x41, 0x83, 0xa6, 0x7f, 0x45, 0x22, 0x9d, 0xc8, 0x72}
var wapGDIGIFFormat = [16]byte{0xb0, 0x3c, 0x6b, 0xb9, 0x28, 0x07, 0xd3, 0x11, 0x9d, 0x7b, 0, 0, 0xf8, 0x1e, 0xf3, 0x2e}

type wapGDIEnsureSaveNullReference struct{ stage string }

func (e *wapGDIEnsureSaveNullReference) Error() string {
	return "System.NullReferenceException: " + e.stage
}
func (*wapGDIEnsureSaveNullReference) CLRType() string { return "System.NullReferenceException" }

func wapGDIEnsureSave(image *WAPGDIImage, filename Text, stream wapGDIEnsureSaveStream, p wapGDIEnsureSaveSteps) error {
	if image == nil || p.RawFormat == nil {
		return wapGDIPending("EnsureSave image/RawFormat dependency")
	}
	// IL0000..005F is outside all six outer handlers.
	format, err := p.RawFormat(image)
	if err != nil || format != wapGDIGIFFormat {
		return err
	}
	if p.Dimensions == nil {
		return wapGDIPending("EnsureSave dimensions dependency")
	}
	dimensions, err := p.Dimensions(image)
	if err != nil {
		return err
	}
	cache := false
	for _, dimension := range dimensions {
		if dimension == wapGDIFrameTime {
			if p.FrameCount == nil {
				return wapGDIPending("EnsureSave frame-count dependency")
			}
			count, err := p.FrameCount(image, dimension)
			if err != nil {
				return err
			}
			cache = count > 1
			break
		}
	}
	if !cache {
		return nil
	}
	finish := func(err error) error {
		if err == nil || errors.Is(err, ErrWAPGDIPending) {
			return err
		}
		if p.Caught == nil {
			return fmt.Errorf("%w: EnsureSave CLR catch classification: %w", ErrWAPGDIPending, err)
		}
		if p.Caught(err) {
			return nil
		}
		return err
	}
	var position int64
	if stream != nil {
		position, err = stream.Position()
		if err != nil {
			return finish(err)
		}
		if err = stream.SetPosition(0); err != nil {
			return finish(err)
		}
	}
	var owned wapGDIEnsureSaveStream
	innerErr := func() error {
		if stream == nil {
			if p.OpenRead == nil {
				return wapGDIPending("EnsureSave File.OpenRead dependency")
			}
			opened, err := p.OpenRead(filename)
			if err != nil {
				return err
			}
			stream, owned = opened, opened
		}
		if stream == nil {
			return wapGDIPending("EnsureSave OpenRead returned null")
		}
		length, err := stream.Length()
		if err != nil {
			return err
		}
		if p.NewBytes == nil {
			return wapGDIPending("EnsureSave managed byte[] allocation dependency")
		}
		// Preserve the first Length for the host's managed-array allocation
		// qualification. The second Length still feeds conv.i4 and one Read.
		data, err := p.NewBytes(length)
		if err != nil {
			return err
		}
		if data == nil || int64(len(data)) != int64(int32(length)) {
			return wapGDIPending("EnsureSave byte[] allocation shape")
		}
		image.rawData = data
		length, err = stream.Length()
		if err != nil {
			return err
		}
		// Keep the second conv.i4 and exactly one Read. Its count is popped;
		// the first conversion/allocation combination is owned by NewBytes.
		_, err = stream.Read(image.rawData, 0, int32(length))
		return err
	}()
	var finalErr error
	if owned != nil {
		finalErr = owned.Close()
	} else if stream == nil {
		finalErr = &wapGDIEnsureSaveNullReference{stage: "EnsureSave.finally.dataStream.Position"}
	} else {
		finalErr = stream.SetPosition(position)
	}
	// A Pending placeholder is not a CLR exception. Do not let a simulated
	// finally replacement accidentally turn an unqualified path into success.
	if errors.Is(innerErr, ErrWAPGDIPending) {
		return errors.Join(innerErr, finalErr)
	}
	if finalErr != nil {
		innerErr = finalErr
	}
	return finish(innerErr)
}
