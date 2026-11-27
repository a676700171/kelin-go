package legacy

import (
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestWAPWatermarkColorDeferredCultureDelta(t *testing.T) {
	for _, spec := range []struct {
		name, stop string
		want       []string
		calls      int
	}{
		{"web-trim-fault", "web-trim", []string{"web-trim"}, 0},
		{"color-trim-fault", "color-trim", []string{"web-trim", "color-trim"}, 0},
		{"culture-observe-fault", "culture", []string{"web-trim", "color-trim", "culture"}, 0},
		{"provider-error", "provider", []string{"web-trim", "color-trim", "culture"}, 1},
		{"profile-error", "profile", []string{"web-trim", "color-trim", "culture"}, 1},
		{"rgb-success", "", []string{"web-trim", "color-trim", "culture", "list-separator", "integer:0", "integer:1", "integer:2"}, 1},
	} {
		t.Run(spec.name, func(t *testing.T) {
			fault := errors.New("delta stage failure")
			events := []string{}
			calls := 0
			input := TextFromString("#1,2,3 ")
			before := slices.Clone(input)
			converter := NewWAPWatermarkColorConverter(WAPWatermarkColorSteps{
				Observe: func(stage string) error {
					events = append(events, stage)
					if stage == spec.stop {
						return fault
					}
					return nil
				},
				Culture: func() (*WAPWatermarkColorCulture, error) {
					calls++
					if spec.stop == "provider" {
						return nil, fault
					}
					profile, err := WAPWatermarkColorCultureProfile("zh-CN")
					if spec.stop == "profile" {
						profile.ListSeparator = Text{';'}
					}
					return profile, err
				},
			})
			if calls != 0 || len(events) != 0 {
				t.Fatal("constructor eagerly observed culture")
			}
			value, err := converter.ConvertFromString(input)
			if calls != spec.calls || !reflect.DeepEqual(events, spec.want) || !slices.Equal(input, before) {
				t.Fatalf("delta prefix/calls/input differs: %v / %d", events, calls)
			}
			switch spec.stop {
			case "":
				if err != nil || value != 0xff010203 {
					t.Fatalf("RGB result: %08X / %v", value, err)
				}
			case "profile":
				if !errors.Is(err, ErrWAPWatermarkColorPending) || !errors.Is(err, ErrWAPGDIPending) {
					t.Fatalf("custom profile must remain Pending: %v", err)
				}
			default:
				if !errors.Is(err, fault) || value != 0 {
					t.Fatalf("delta failure cause lost: %08X / %v", value, err)
				}
				if spec.stop == "provider" && !errors.Is(err, ErrWAPWatermarkColorPending) {
					t.Fatal("provider failure lost Pending classification")
				}
			}
		})
	}
}
