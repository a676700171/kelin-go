package auth

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPReferenceLatestVersionAutoOnlyForEmptyOrZero(t *testing.T) {
	x := legacy.TextFromString
	for _, input := range []string{"", "0"} {
		for _, resolved := range []string{"2", "3", "5", "1", "4", "", "0", "unknown"} {
			t.Run(input+"/"+resolved, func(t *testing.T) {
				version, ua, fallback := x(input), legacy.Text{0xd800, 'U', 'A'}, x("2")
				beforeVersion, beforeUA, beforeFallback := slices.Clone(version), slices.Clone(ua), slices.Clone(fallback)
				calls := 0
				got, err := ResolveWAPReferenceLatestVersion(version, ua, fallback, func(v legacy.Text) (legacy.Text, error) {
					calls++
					if !reflect.DeepEqual(v, ua) {
						t.Fatalf("UA changed: got %v, want %v", v, ua)
					}
					return x(resolved), nil
				})
				want := fallback
				if resolved == "2" || resolved == "3" || resolved == "5" {
					want = x(resolved)
				}
				if err != nil || calls != 1 || !reflect.DeepEqual(got, want) {
					t.Fatalf("got %v, %v, calls %d; want %v and one call", got, err, calls, want)
				}
				if !reflect.DeepEqual(version, beforeVersion) || !reflect.DeepEqual(ua, beforeUA) || !reflect.DeepEqual(fallback, beforeFallback) {
					t.Fatal("scalar inputs were mutated")
				}
			})
		}
	}
}

func TestWAPReferenceLatestVersionExplicitValuesDoNotAuto(t *testing.T) {
	x := legacy.TextFromString
	for _, value := range []string{"2", "3", "5", "1", "4", " 0", "0 ", "02", "2 ", "03", "unknown"} {
		t.Run(value, func(t *testing.T) {
			version, fallback := x(value), legacy.Text{0xd800, 'F'}
			want := fallback
			if value == "2" || value == "3" || value == "5" {
				want = version
			}
			got, err := ResolveWAPReferenceLatestVersion(version, nil, fallback, func(legacy.Text) (legacy.Text, error) {
				t.Fatal("explicit version reached AutoVersion")
				return nil, nil
			})
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, %v; want %v", got, err, want)
			}
			got, err = ResolveWAPReferenceLatestVersion(version, nil, fallback, nil)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("unreached nil adapter: got %v, %v; want %v", got, err, want)
			}
		})
	}
}

func TestWAPReferenceLatestVersionNullAndFallbackAreLazy(t *testing.T) {
	x := legacy.TextFromString
	t.Run("nil input is not empty", func(t *testing.T) {
		fallback := x("5")
		got, err := ResolveWAPReferenceLatestVersion(nil, nil, fallback, func(legacy.Text) (legacy.Text, error) {
			t.Fatal("null version reached AutoVersion")
			return nil, nil
		})
		if err != nil || !reflect.DeepEqual(got, fallback) {
			t.Fatalf("got %v, %v; want raw fallback", got, err)
		}
	})
	t.Run("nil adapter with nil input", func(t *testing.T) {
		got, err := ResolveWAPReferenceLatestVersion(nil, nil, nil, nil)
		if got != nil || err != nil {
			t.Fatalf("got %v, %v; want nil, nil", got, err)
		}
	})
	for _, value := range []string{"2", "3", "5", "1", "4"} {
		t.Run("nil fallback/"+value, func(t *testing.T) {
			got, err := ResolveWAPReferenceLatestVersion(x(value), nil, nil, nil)
			var want legacy.Text
			if value == "2" || value == "3" || value == "5" {
				want = x(value)
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v, %v; want %v", got, err, want)
			}
		})
	}
	for _, fallback := range []legacy.Text{nil, x(""), legacy.Text{0xd800}} {
		calls := 0
		got, err := ResolveWAPReferenceLatestVersion(x("0"), nil, fallback, func(ua legacy.Text) (legacy.Text, error) {
			calls++
			if ua != nil {
				t.Fatalf("nil UA changed to %v", ua)
			}
			return nil, nil
		})
		if err != nil || calls != 1 || !reflect.DeepEqual(got, fallback) {
			t.Fatalf("null AutoVersion result: got %v, %v, calls %d; want raw fallback %v", got, err, calls, fallback)
		}
	}
}

func TestWAPReferenceLatestVersionReachedAutoFailure(t *testing.T) {
	x := legacy.TextFromString
	stop := errors.New("AutoVersion failed")
	for _, input := range []string{"", "0"} {
		t.Run(input, func(t *testing.T) {
			calls := 0
			got, err := ResolveWAPReferenceLatestVersion(x(input), x("UA"), x("5"), func(legacy.Text) (legacy.Text, error) {
				calls++
				return x("3"), stop
			})
			if got != nil || err != stop || calls != 1 {
				t.Fatalf("got %v, %v, calls %d; want nil, original error, one call", got, err, calls)
			}
			got, err = ResolveWAPReferenceLatestVersion(x(input), nil, nil, nil)
			if got != nil || !errors.Is(err, ErrWAPLoadDefaultsPending) || err == ErrWAPLoadDefaultsPending {
				t.Fatalf("reached nil adapter: got %v, %v; want wrapped Pending", got, err)
			}
		})
	}
}
