package httpapp

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"sync"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

// NativeLinkQQWryCity owns the actual static appsetting and a fixed read-only
// database beneath the explicit site root. Reuse it across requests as the
// source IPLocation has process-static state; no request controls the root.
type NativeLinkQQWryCity struct {
	mu    sync.Mutex
	root  string
	close legacy.Text
}

func NewNativeLinkQQWryCity(settings *legacy.AppSettings, root string) (*NativeLinkQQWryCity, error) {
	if settings == nil || !filepath.IsAbs(root) {
		return nil, auth.ErrWAPLinkPending
	}
	value, err := settings.GetAppString(legacy.TextFromString("KL_Close_IPtoCity"))
	if err != nil {
		return nil, err
	}
	if value == nil {
		return nil, fmt.Errorf("%w: KL_Close_IPtoCity missing/null setting", auth.ErrWAPLinkPending)
	}
	return &NativeLinkQQWryCity{root: filepath.Clean(root), close: append(legacy.Text{}, value...)}, nil
}

func (p *NativeLinkQQWryCity) LocateNativeLinkCity(ctx context.Context, requestedPath string, ip legacy.Text) (legacy.Text, error) {
	if p == nil || ctx == nil {
		return nil, auth.ErrWAPLinkPending
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Latest IPLocate's empty/1 setting genuinely disables lookup before it
	// reads the path or IP. Do not substitute this value for an enabled owner.
	if len(p.close) == 0 || p.close.String() == "1" {
		return legacy.Text{}, nil
	}
	if filepath.Clean(requestedPath) != filepath.Join(p.root, "visiteCount", "QQWry.Dat") {
		return nil, auth.ErrWAPLinkPending
	}
	ip4, err := netip.ParseAddr(ip.String())
	if err != nil || !ip4.Is4() {
		return nil, fmt.Errorf("%w: IPLocate original unanchored-regex/stale-state IP domain", auth.ErrWAPLinkPending)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	root, err := os.OpenRoot(p.root)
	if err != nil {
		return nil, fmt.Errorf("%w: configured QQWry root: %w", auth.ErrWAPLinkPending, err)
	}
	defer root.Close()
	file, err := root.Open(filepath.Join("visiteCount", "QQWry.Dat"))
	if err != nil {
		return nil, fmt.Errorf("%w: configured QQWry file: %w", auth.ErrWAPLinkPending, err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, auth.ErrWAPLinkPending
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	bytes := ip4.As4()
	target := binary.BigEndian.Uint32(bytes[:])
	return nativeLinkQQWryLookup(data, target)
}

// This is the pinned latest IPLocation's binary-search/pointer/string branch,
// not an external GeoIP substitute. Malformed/truncated/cyclic fixtures are
// explicit pending instead of emulating an error-page write with stale city.
func nativeLinkQQWryLookup(data []byte, target uint32) (legacy.Text, error) {
	p := nativeLinkQQWryReader{data: data}
	first, err := p.u32(0)
	if err != nil {
		return nil, err
	}
	last, err := p.u32(4)
	if err != nil {
		return nil, err
	}
	if last < first || (last-first)%7 != 0 {
		return nil, p.pending("index bounds")
	}
	count := int64((last - first) / 7)
	if count <= 1 {
		return nil, p.pending("short database retains source-static local value")
	}
	low, high := int64(0), count
	for low < high-1 {
		mid := (low + high) / 2
		start, err := p.u32(int64(first) + mid*7)
		if err != nil {
			return nil, err
		}
		if target == start {
			low = mid
			break
		}
		if target > start {
			low = mid
		} else {
			high = mid
		}
	}
	start, err := p.u32(int64(first) + low*7)
	if err != nil {
		return nil, err
	}
	offset, err := p.u24(int64(first) + low*7 + 4)
	if err != nil {
		return nil, err
	}
	p.endOffset = offset
	end, err := p.u32(offset)
	if err != nil {
		return nil, err
	}
	if start > target || end < target {
		return legacy.TextFromString("未知"), nil
	}
	flag, err := p.byte(offset + 4)
	if err != nil {
		return nil, err
	}
	p.countryFlag = flag
	country, err := p.flagString(offset + 4)
	if err != nil {
		return nil, err
	}
	var local legacy.Text
	if flag == 1 || flag == 2 {
		if p.countryFlag == 1 {
			local = legacy.TextFromString(" ")
		} else {
			local, err = p.flagString(p.endOffset + 8)
		}
	} else {
		local, err = p.flagString(p.position)
	}
	if err != nil {
		return nil, err
	}
	local = local.Replace("（我们一定要解放台湾！！！）", "")
	combined := append(append(legacy.Text{}, country...), local...)
	lower, err := legacy.CLRLowerZhCN(combined)
	if err != nil {
		return nil, err
	}
	return lower.Replace("cz88.net", "").Replace(".com", ""), nil
}

type nativeLinkQQWryReader struct {
	data                []byte
	position, endOffset int64
	countryFlag         byte
}

func (p *nativeLinkQQWryReader) pending(stage string) error {
	return fmt.Errorf("%w: QQWry %s", auth.ErrWAPLinkPending, stage)
}
func (p *nativeLinkQQWryReader) byte(offset int64) (byte, error) {
	if offset < 0 || offset >= int64(len(p.data)) {
		return 0, p.pending("byte bounds")
	}
	return p.data[offset], nil
}
func (p *nativeLinkQQWryReader) u24(offset int64) (int64, error) {
	if offset < 0 || offset > int64(len(p.data))-3 {
		return 0, p.pending("pointer bounds")
	}
	return int64(p.data[offset]) | int64(p.data[offset+1])<<8 | int64(p.data[offset+2])<<16, nil
}
func (p *nativeLinkQQWryReader) u32(offset int64) (uint32, error) {
	if offset < 0 || offset > int64(len(p.data))-4 {
		return 0, p.pending("index bounds")
	}
	return binary.LittleEndian.Uint32(p.data[offset : offset+4]), nil
}
func (p *nativeLinkQQWryReader) flagString(offset int64) (legacy.Text, error) {
	seen := make(map[int64]bool)
	for {
		if seen[offset] {
			return nil, p.pending("cyclic redirect")
		}
		seen[offset] = true
		flag, err := p.byte(offset)
		if err != nil {
			return nil, err
		}
		if flag != 1 && flag != 2 {
			break
		}
		if flag == 2 {
			p.countryFlag = 2
			p.endOffset = offset - 4
		}
		offset, err = p.u24(offset + 1)
		if err != nil {
			return nil, err
		}
	}
	if offset < 12 {
		return legacy.TextFromString(" "), nil
	}
	var out legacy.Text
	for {
		b, err := p.byte(offset)
		if err != nil {
			return nil, err
		}
		offset++
		if b == 0 {
			p.position = offset
			return append(legacy.Text{}, out...), nil
		}
		if b > 127 {
			second, err := p.byte(offset)
			if err != nil {
				return nil, err
			}
			offset++
			if second == 0 {
				p.position = offset
				return append(legacy.Text{}, out...), nil
			}
			pair, err := legacy.DecodeBytes([]byte{b, second}, "gb2312")
			if err != nil {
				return nil, err
			}
			out = append(out, pair...)
		} else {
			out = append(out, uint16(b))
		}
	}
}

var _ NativeLinkCityLocator = (*NativeLinkQQWryCity)(nil)
