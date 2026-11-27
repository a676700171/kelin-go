package legacy

import (
	_ "embed"
	"encoding/binary"
	"errors"
)

//go:embed testdata/csharp_wap_language.json.simplified.table.bin
var clrZhCNSimplified []byte

//go:embed testdata/csharp_wap_language.json.traditional.table.bin
var clrZhCNTraditional []byte

var ErrCLRChineseTable = errors.New("verified CLR zh-CN Chinese conversion table is incomplete")

// These implement the ORIGINAL lossy VB StrConv behavior for zh-CN, not OpenCC.
// Unrepresentable UTF-16 units (including each surrogate) can become '?'.
func CLRChineseSimplifyZhCN(source Text) (Text, error) {
	return clrChineseZhCN(source, clrZhCNSimplified)
}

func CLRChineseTraditionalZhCN(source Text) (Text, error) {
	return clrChineseZhCN(source, clrZhCNTraditional)
}

func clrChineseZhCN(source Text, table []byte) (Text, error) {
	if len(source) == 0 {
		return Text{}, nil
	}
	if len(table) != 65536*2 {
		return nil, ErrCLRChineseTable
	}
	result := make(Text, len(source))
	for i, unit := range source {
		result[i] = binary.LittleEndian.Uint16(table[int(unit)*2:])
	}
	return result, nil
}
