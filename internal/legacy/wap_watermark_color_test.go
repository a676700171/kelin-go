package legacy

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
)

type watermarkColorOracle struct {
	Cases []struct {
		Name       string   `json:"name"`
		Culture    string   `json:"culture"`
		Normalized []uint16 `json:"normalized_utf16"`
		Success    *struct {
			ARGB     uint32 `json:"argb"`
			IsSystem bool   `json:"is_system"`
		} `json:"success"`
	} `json:"cases"`
}

func TestWAPWatermarkColorOracleProjection(t *testing.T) {
	path := os.Getenv("KELIN_TEST_WATERMARK_COLOR_ORACLE")
	if path == "" {
		t.Fatal("Requires the new hash-pinned actual CLR color oracle")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	if strings.ToUpper(hex.EncodeToString(sum[:])) != "620CBB2970F96BE82730F7009C82DA443A261F10D1A47267F93F964D31473747" {
		t.Fatal("Actual CLR color oracle changed")
	}
	var oracle watermarkColorOracle
	if err := json.Unmarshal(data, &oracle); err != nil || len(oracle.Cases) != 72 {
		t.Fatalf("Color oracle shape: %v", err)
	}
	seen := map[string]bool{}
	for _, row := range oracle.Cases {
		if seen[row.Name] {
			t.Fatal("Duplicate oracle case")
		}
		seen[row.Name] = true
		t.Run(row.Name, func(t *testing.T) {
			c := NewWAPWatermarkColorConverter(WAPWatermarkColorSteps{Culture: func() (*WAPWatermarkColorCulture, error) {
				return WAPWatermarkColorCultureProfile(row.Culture)
			}})
			value, err := c.ConvertFromString(Text(row.Normalized))
			if row.Success == nil {
				// Complete CLR error/stack lowering has not been qualified. The
				// two null raw colors are also outside this normalized entrance.
				if !errors.Is(err, ErrWAPWatermarkColorPending) || !errors.Is(err, ErrWAPGDIPending) {
					t.Fatalf("CLR error must stay Pending, got %08X / %v", value, err)
				}
				return
			}
			if row.Success.IsSystem || err != nil || value != row.Success.ARGB {
				t.Fatalf("Actual CLR ARGB mismatch: got %08X / %v, want %08X", value, err, row.Success.ARGB)
			}
		})
	}
}

func TestWAPWatermarkColorDependencies(t *testing.T) {
	for _, name := range []string{"zh", "fr", "missing", "unknown", "separator", "positive", "negative", "provider-error", "constructor-deferred", "input-domain"} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			profile, _ := WAPWatermarkColorCultureProfile("zh-CN")
			providerError := errors.New("numeric provider failed")
			p := WAPWatermarkColorSteps{Culture: func() (*WAPWatermarkColorCulture, error) { calls++; return profile, nil }}
			input := TextFromString("#FAE264")
			switch name {
			case "fr":
				profile, _ = WAPWatermarkColorCultureProfile("fr-FR")
			case "missing":
				p.Culture = nil
			case "unknown":
				profile.Name = "unqualified"
			case "separator":
				profile.ListSeparator = Text{';'}
			case "positive":
				profile.PositiveSign = Text{0xff0b}
			case "negative":
				profile.NegativeSign = Text{0x2212}
			case "provider-error":
				p.Culture = func() (*WAPWatermarkColorCulture, error) { return nil, providerError }
			case "input-domain":
				input = TextFromString("FAE264")
			}
			c := NewWAPWatermarkColorConverter(p)
			if calls != 0 {
				t.Fatal("Constructor read numeric culture before Font")
			}
			value, err := c.ConvertFromString(input)
			if name == "zh" || name == "fr" || name == "constructor-deferred" {
				if err != nil || value != 0xfffae264 || calls != 1 {
					t.Fatalf("Qualified profile: %08X / %v / %d", value, err, calls)
				}
			} else if !errors.Is(err, ErrWAPWatermarkColorPending) {
				t.Fatalf("Unknown dependency/domain did not stay Pending: %v", err)
			}
			if name == "provider-error" && !errors.Is(err, providerError) {
				t.Fatal("Numeric provider cause lost")
			}
			if name == "input-domain" && calls != 0 {
				t.Fatal("Unqualified input read culture")
			}
		})
	}
}

func TestWAPWatermarkColorOrdering(t *testing.T) {
	for _, spec := range []struct {
		name, text string
		last       []string
		pending    bool
	}{{"hex", "#123456", []string{"six-hex"}, false}, {"rgb", "#1,2,3 ", []string{"integer:0", "integer:1", "integer:2"}, false},
		{"count-error", "#1,2   ", []string{"integer:0", "integer:1"}, true}, {"empty-error", "#1,,2  ", []string{"integer:0", "integer:1"}, true}} {
		t.Run(spec.name, func(t *testing.T) {
			events := []string{}
			c := NewWAPWatermarkColorConverter(WAPWatermarkColorSteps{
				Culture: func() (*WAPWatermarkColorCulture, error) { return WAPWatermarkColorCultureProfile("zh-CN") },
				Observe: func(stage string) error { events = append(events, stage); return nil },
			})
			input := TextFromString(spec.text)
			before := slices.Clone(input)
			_, err := c.ConvertFromString(input)
			want := append([]string{"web-trim", "color-trim", "culture", "list-separator"}, spec.last...)
			if !reflect.DeepEqual(events, want) || spec.pending != errors.Is(err, ErrWAPWatermarkColorPending) {
				t.Fatalf("Color sequence: %v / %v", events, err)
			}
			if !slices.Equal(input, before) {
				t.Fatal("Converter mutated caller UTF16")
			}
		})
	}
}
