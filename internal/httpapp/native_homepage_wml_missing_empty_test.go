package httpapp

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

type nativeHomepageWMLEmptyReaderFunc func(context.Context, int64, int64, string) (string, error)

func (f nativeHomepageWMLEmptyReaderFunc) ReadNativeHomepageWML(ctx context.Context, site, id int64, ver string) (string, error) {
	return f(ctx, site, id, ver)
}

func TestNativeHomepageWMLMissingEmptySameIDAndWrappedMissingMatchOriginalBlank(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	for _, readErr := range []error{nil, &NativeHomepageWMLMissingError{ID: 239}, fmt.Errorf("qualified lookup: %w", &NativeHomepageWMLMissingError{ID: 239})} {
		calls := 0
		service := NativeHomepageService{WML: nativeHomepageWMLEmptyReaderFunc(func(_ context.Context, site, id int64, ver string) (string, error) {
			calls++
			if site != 1000 || id != 239 || ver != "3" {
				t.Fatal("original selected WML context changed", site, id, ver)
			}
			return "", readErr
		})}
		out, err := service.expandWML(context.Background(), page, "before[getwml=239]after", map[int64]bool{}, 0)
		if err != nil || out != "beforeafter" || calls != 1 {
			t.Fatal("ordinary missing was not original blank", out, err, calls)
		}
	}
}

func TestNativeHomepageWMLMissingEmptyNeverConvertsDatabaseOrDifferentIDFailure(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	dbError := errors.New("actual database read failed")
	for _, readErr := range []error{dbError, fmt.Errorf("read context: %w", dbError), errors.Join(ErrNativeHomepagePending, dbError), &NativeHomepageWMLMissingError{ID: 240}, fmt.Errorf("other missing: %w", &NativeHomepageWMLMissingError{ID: 240})} {
		var calls []int64
		service := NativeHomepageService{WML: nativeHomepageWMLEmptyReaderFunc(func(_ context.Context, _, id int64, _ string) (string, error) {
			calls = append(calls, id)
			return "not admitted partial data", readErr
		})}
		out, err := service.expandWML(context.Background(), page, "before[getwml=239][getwml=299]after", map[int64]bool{}, 0)
		if out != "" || !errors.Is(err, readErr) || !reflect.DeepEqual(calls, []int64{239}) {
			t.Fatal("nonmissing failure became success, partial output or another read", out, err, calls)
		}
	}
}

func TestNativeHomepageWMLMissingEmptyContinuesActualRecursiveAndFollowingBlocks(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	reader := &nativeHomepageWMLTestReader{
		blocks:  map[int64]string{305: "[getwml=239]<b>head</b>[getwml=301]", 301: "middle[getwml=299]", 299: "body"},
		missing: map[int64]bool{239: true},
	}
	service := NativeHomepageService{WML: reader}
	stack := map[int64]bool{}
	out, err := service.expandWML(context.Background(), page, "<div>[getwml=305][getwml=239]tail</div>", stack, 0)
	if err != nil || out != "<div><b>head</b>middlebodytail</div>" || len(stack) != 0 || !reflect.DeepEqual(reader.calls, []int64{305, 239, 301, 299, 239}) {
		t.Fatal("ordinary missing blocked following/recursive original content", out, err, stack, reader.calls)
	}
	reader.calls = nil
	delete(reader.blocks, 299)
	out, err = service.expandWML(context.Background(), page, "[getwml=239][getwml=299]", map[int64]bool{}, 0)
	if out != "" || !errors.Is(err, ErrNativeHomepagePending) || !reflect.DeepEqual(reader.calls, []int64{239, 299}) {
		t.Fatal("earlier normal missing hid a later unqualified failure", out, err, reader.calls)
	}
}

func TestNativeHomepageWMLMissingEmptyPreservesCycleUnboundInvalidAndExpansionGuards(t *testing.T) {
	page := nativeHomepageTestPage()
	page.display.Ver = legacy.TextFromString("3")
	reader := &nativeHomepageWMLTestReader{blocks: map[int64]string{}, missing: map[int64]bool{239: true}}
	service := NativeHomepageService{WML: reader}
	for _, source := range []string{"[getwml=0]", "[getwml=bad]"} {
		if out, err := service.expandWML(context.Background(), page, source, map[int64]bool{}, 0); out != "" || !errors.Is(err, ErrNativeHomepagePending) {
			t.Fatal("invalid ID became original missing blank", source, out, err)
		}
	}
	if out, err := service.expandWML(context.Background(), page, "[getwml=239]", map[int64]bool{239: true}, 0); out != "" || !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("cycle became original missing blank", out, err)
	}
	if out, err := service.expandWML(context.Background(), page, "[getwml=239]", map[int64]bool{}, 13); out != "" || !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("depth overflow became original missing blank", out, err)
	}
	if out, err := service.expandWML(context.Background(), page, strings.Repeat("x", nativeLayoutMaxSource+1), map[int64]bool{}, 0); out != "" || !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("source overflow became original missing blank", out, err)
	}
	if out, err := (NativeHomepageService{}).expandWML(context.Background(), page, "[getwml=239]", map[int64]bool{}, 0); out != "" || !errors.Is(err, ErrNativeHomepagePending) {
		t.Fatal("unbound real WML source became original missing blank", out, err)
	}
	if len(reader.calls) != 0 {
		t.Fatal("a rejected expansion guard reached the reader", reader.calls)
	}
}
