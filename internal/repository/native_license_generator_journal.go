package repository

import (
	"bytes"
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeLicenseJournal = errors.New("original license journal application root unavailable")

type NativeLicenseFileJournal struct {
	root string
	mu   sync.Mutex
}

var _ auth.NativeLicenseGenerationJournal = (*NativeLicenseFileJournal)(nil)

// Root is the existing application's mapped root, supplied by main. No cwd
// fallback, new directory, alternate path, table or state store is created.
func NewNativeLicenseFileJournal(root string) (*NativeLicenseFileJournal, error) {
	if !filepath.IsAbs(root) || filepath.Clean(root) != root {
		return nil, ErrNativeLicenseJournal
	}
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return nil, ErrNativeLicenseJournal
	}
	return &NativeLicenseFileJournal{root: root}, nil
}

func nativeLicenseReadCount(path string) int32 {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	count, err := legacy.ParseInt64(string(data))
	if err != nil || count < math.MinInt32 || count > math.MaxInt32 {
		return 0
	}
	return int32(count)
}

func (j *NativeLicenseFileJournal) ReadLicenseGenerationCount(ctx context.Context) int32 {
	if ctx == nil || j == nil || ctx.Err() != nil {
		return 0
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return nativeLicenseReadCount(filepath.Join(j.root, "count.txt"))
}

func (j *NativeLicenseFileJournal) AppendLicenseGenerationLog(ctx context.Context, entry string) error {
	if ctx == nil || j == nil {
		return ErrNativeLicenseJournal
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	f, err := os.OpenFile(filepath.Join(j.root, "log.txt"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	info, err := f.Stat()
	if err != nil {
		return errors.Join(err, f.Close())
	}
	data := []byte(entry)
	if info.Size() == 0 {
		data = append([]byte{0xef, 0xbb, 0xbf}, data...)
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (j *NativeLicenseFileJournal) IncrementLicenseGenerationCount(ctx context.Context) (int32, error) {
	if ctx == nil || j == nil {
		return 0, ErrNativeLicenseJournal
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	path := filepath.Join(j.root, "count.txt")
	count := nativeLicenseReadCount(path)
	count++ // Original default unchecked Int32 arithmetic.
	data := append([]byte{0xef, 0xbb, 0xbf}, []byte(strconv.FormatInt(int64(count), 10))...)
	if err := os.WriteFile(path, data, 0600); err != nil {
		return 0, err
	}
	return count, nil
}
