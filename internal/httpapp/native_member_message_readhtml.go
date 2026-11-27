package httpapp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var nativeMessageReadHTMLPattern = regexp.MustCompile(`(\[readhtm\])(.[^\[]*)(\[/readhtm\])`)

func nativeMessageReadHTMLText(raw []byte) (string, error) {
	// StreamReader's four-byte UTF32 BOM wins over its two-byte UTF16 prefix.
	if bytes.HasPrefix(raw, []byte{0xff, 0xfe, 0, 0}) {
		return nativeMessageReadHTMLUnicode(raw[4:], binary.LittleEndian, 4)
	}
	if bytes.HasPrefix(raw, []byte{0, 0, 0xfe, 0xff}) {
		return nativeMessageReadHTMLUnicode(raw[4:], binary.BigEndian, 4)
	}
	if bytes.HasPrefix(raw, []byte{0xff, 0xfe}) {
		return nativeMessageReadHTMLUnicode(raw[2:], binary.LittleEndian, 2)
	}
	if bytes.HasPrefix(raw, []byte{0xfe, 0xff}) {
		return nativeMessageReadHTMLUnicode(raw[2:], binary.BigEndian, 2)
	}
	raw = bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})
	text, e := legacy.DecodeBytes(raw, "utf-8")
	if e != nil {
		return "", e
	}
	return text.String(), nil
}

func nativeMessageReadHTMLUnicode(raw []byte, order binary.ByteOrder, width int) (string, error) {
	fail := func() (string, error) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "StreamReader malformed UTF16/UTF32 fallback qualification", Token: strconv.Itoa(width)}
	}
	// Normal BOM text is decoded directly. Do not invent Framework fallback
	// grouping for malformed units, odd bytes or out-of-range UTF32 scalars.
	if len(raw)%width != 0 {
		return fail()
	}
	out := make(legacy.Text, 0, len(raw)/2)
	for position := 0; position < len(raw); position += width {
		if width == 2 {
			unit := order.Uint16(raw[position:])
			if unit >= 0xd800 && unit <= 0xdbff {
				if position+2 >= len(raw) {
					return fail()
				}
				low := order.Uint16(raw[position+2:])
				if low < 0xdc00 || low > 0xdfff {
					return fail()
				}
				out = append(out, unit, low)
				position += 2
			} else if unit >= 0xdc00 && unit <= 0xdfff {
				return fail()
			} else {
				out = append(out, unit)
			}
			continue
		}
		scalar := order.Uint32(raw[position:])
		if scalar > 0x10ffff || scalar >= 0xd800 && scalar <= 0xdfff {
			return fail()
		}
		if scalar <= 0xffff {
			out = append(out, uint16(scalar))
		} else {
			scalar -= 0x10000
			out = append(out, uint16(0xd800+(scalar>>10)), uint16(0xdc00+(scalar&0x3ff)))
		}
	}
	return out.String(), nil
}

func nativeMessageReadHTMLFile(ctx context.Context, root *os.Root, address string) (string, error) {
	if root == nil {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "readhtm actual site filesystem root", Token: address}
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	local := filepath.FromSlash(strings.TrimPrefix(address, "/"))
	if !filepath.IsLocal(local) {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "readhtm outside configured site root", Token: address}
	}
	// Existing links/junctions outside the configured site are a native scope
	// dependency failure, not a fabricated source file-not-found catch result.
	resolved, e := filepath.EvalSymlinks(filepath.Join(root.Name(), local))
	if e == nil {
		base, e := filepath.EvalSymlinks(root.Name())
		if e != nil {
			return "", e
		}
		relative, e := filepath.Rel(base, resolved)
		if e != nil || !filepath.IsLocal(relative) {
			return "", &NativeMemberMessageContentCapabilityError{Stage: "readhtm linked target outside site root", Token: address}
		}
	}
	file, e := root.Open(local)
	if e != nil {
		return "", e
	}
	raw, e := io.ReadAll(io.LimitReader(file, int64(nativeForumDetailContentLimit)+1))
	e = errors.Join(e, file.Close())
	if e != nil {
		return "", e
	}
	if len(raw) > nativeForumDetailContentLimit {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "readhtm actual file allocation budget", Token: address}
	}
	if e := ctx.Err(); e != nil {
		return "", e
	}
	return nativeMessageReadHTMLText(raw)
}

func nativeMessageReadHTML(ctx context.Context, source string, root *os.Root) (string, error) {
	if ctx == nil {
		return "", &NativeMemberMessageContentCapabilityError{Stage: "readhtm request context", Token: "nil"}
	}
	if strings.Index(source, "[/readhtm]") <= 0 {
		return source, nil
	}
	pattern := nativeMessageReadHTMLPattern
	original := source
	// Match.NextMatch keeps the original Match input, while Regex.Replace(1)
	// applies to the changing output. Preserve that source sequencing.
	for _, match := range pattern.FindAllStringSubmatch(original, -1) {
		address := match[2]
		pieces := strings.Split(address, "/")
		extension := strings.Split(pieces[len(pieces)-1]+".", ".")[1]
		var e error
		if !strings.HasPrefix(address, "/") {
			source, e = nativeMessageContentReplaceAll(source, pattern, "{\u5730\u5740\u9700\u8981\u4ece/\u5f00\u5934}")
		} else if !strings.EqualFold(extension, "htm") && !strings.EqualFold(extension, "html") {
			source, e = nativeMessageContentReplaceAll(source, pattern, "{\u6269\u5c55\u540d\u8981.htm\u6216.html}")
		} else {
			var text string
			text, e = nativeMessageReadHTMLFile(ctx, root, address)
			if e == nil {
				source, e = nativeMessageContentReplaceFirst(source, pattern, strings.ReplaceAll(text, "$0", "$$0"))
			}
		}
		if e != nil {
			if errors.Is(e, ErrNativeMemberMessageContentCapability) || ctx.Err() != nil {
				return "", e
			}
			// Only an actual file I/O error takes the source catch. A missing
			// provider, decoder/resource limit or malformed capability does not.
			var pathError *os.PathError
			if !errors.As(e, &pathError) {
				return "", e
			}
			return nativeMessageContentReplaceAll(source, pattern, "{"+strings.Split(e.Error(), "\n")[0]+"}")
		}
	}
	return source, nil
}
