package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPProfileRankStrictReverseAndDistinctFields(t *testing.T) {
	level := legacy.TextFromString("0|1|2_A|B|C_L0|L1|L2_ignored")
	for _, c := range []struct {
		expr, money  int64
		typ          string
		title, level string
	}{
		{2, 3, "0", "B", "L1"}, {3, 0, "0", "C", "L2"}, {0, 3, "1", "C", "L2"}, {0, 3, "01", "", ""}, {0, 3, " 1", "", ""},
	} {
		handle, err := GetWAPProfileHandle(level, c.expr, c.money, legacy.TextFromString(c.typ))
		if err != nil || !textEqual(handle, c.title) {
			t.Fatal("original Handle strict comparison/type selection differs", c, handle, err)
		}
		rank, err := GetWAPProfileLevel(level, c.expr, c.money, legacy.TextFromString(c.typ))
		if err != nil || !textEqual(rank, c.level) {
			t.Fatal("original Level third field differs", c, rank, err)
		}
	}
	handle, err := GetWAPProfileHandle(legacy.TextFromString("2|1|0_A|B|C_L0|L1|L2"), 1, 0, nil)
	if err != nil || !textEqual(handle, "C") {
		t.Fatal("thresholds were sorted instead of scanned in original reverse order", handle, err)
	}
}

func TestWAPProfileRankOriginalCatchAndEarlyDomains(t *testing.T) {
	for _, level := range []legacy.Text{nil, {}, legacy.TextFromString("plain"), legacy.TextFromString("_"), legacy.TextFromString("x_A_L"), legacy.TextFromString("9223372036854775808_A_L"), legacy.TextFromString("0|1_A_L")} {
		for _, fn := range []func(legacy.Text, int64, int64, legacy.Text) (legacy.Text, error){GetWAPProfileHandle, GetWAPProfileLevel} {
			got, err := fn(level, 2, 0, nil)
			if err != nil || got == nil || len(got) != 0 {
				t.Fatal("rank catch/default did not return nonnull empty", level, got, err)
			}
		}
	}
	for _, level := range []legacy.Text{nil, {}, legacy.TextFromString("plain")} {
		got, err := wapProfileRank(level, 0, 0, nil, 1, wapProfileRankSteps{ParseInt64: func(legacy.Text) (int64, error) { t.Fatal("early rank domain parsed a threshold"); return 0, nil }})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal(err)
		}
	}
	var inputs []legacy.Text
	got, err := wapProfileRank(legacy.TextFromString("bad|1_A|B_L0|L1"), 2, 0, nil, 1, wapProfileRankSteps{ParseInt64: func(value legacy.Text) (int64, error) {
		inputs = append(inputs, value)
		return legacy.ParseCLRInt64ZhCN(value)
	}})
	if err != nil || !textEqual(got, "B") || len(inputs) != 1 || !textEqual(inputs[0], "1") {
		t.Fatal("rank eagerly parsed unreached lower invalid threshold", got, inputs, err)
	}
}

func TestWAPProfileRankRawUTF16AndPendingBoundary(t *testing.T) {
	level := legacy.Text{'0', '_', 0xd800, 0, '"', '_', 0xdc00, 0, '<'}
	handle, err := GetWAPProfileHandle(level, 1, 0, nil)
	if err != nil || !reflect.DeepEqual(handle, legacy.Text{0xd800, 0, '"'}) {
		t.Fatal("Handle altered raw string units", handle, err)
	}
	rank, err := GetWAPProfileLevel(level, 1, 0, nil)
	if err != nil || !reflect.DeepEqual(rank, legacy.Text{0xdc00, 0, '<'}) {
		t.Fatal("Level altered raw string units", rank, err)
	}
	failure := fmt.Errorf("%w: custom NumberFormat parser", ErrWAPProfileRankPending)
	got, err := wapProfileRank(legacy.TextFromString("0_A_L"), 1, 0, nil, 1, wapProfileRankSteps{ParseInt64: func(legacy.Text) (int64, error) { return 0, failure }})
	if got != nil || err != failure {
		t.Fatal("unfinished parser swallowed by rank catch", got, err)
	}
}

func TestWAPProfileRankMedalLazyCultureAndNoOrdinalFallback(t *testing.T) {
	for _, money := range []legacy.Text{nil, {}, legacy.TextFromString("||")} {
		got, err := GetWAPProfileMedal(money, nil, WAPProfileMedalSteps{})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("empty Medal unnecessarily required culture", money, got, err)
		}
	}
	for _, money := range []legacy.Text{legacy.TextFromString("XinZhang/a"), legacy.TextFromString("ordinary"), legacy.TextFromString(" ")} {
		got, err := GetWAPProfileMedal(money, nil, WAPProfileMedalSteps{})
		if got != nil || !errors.Is(err, ErrWAPProfileRankPending) {
			t.Fatal("reached Medal culture invented ordinal search", money, got, err)
		}
	}
}

func TestWAPProfileRankMedalPreservesRawPrefixAndEmptyItemOrder(t *testing.T) {
	calls := 0
	entries := []legacy.Text{legacy.TextFromString("a"), legacy.TextFromString(" "), legacy.TextFromString("XinZhang/b")}
	prefix := legacy.Text{'"', 0, 0xd800, '/'}
	got, err := GetWAPProfileMedal(legacy.TextFromString("|a|| |XinZhang/b|"), prefix, WAPProfileMedalSteps{IndexOf: func(source, needle legacy.Text) (int, error) {
		if calls >= len(entries) || !reflect.DeepEqual(source, entries[calls]) || !textEqual(needle, "XinZhang") {
			t.Fatal("Medal trimmed/skipped/reordered nonempty item", source, needle, calls)
		}
		calls++
		if calls == 3 {
			return 0, nil
		}
		return -1, nil
	}})
	want := legacy.Text{}
	for i, entry := range entries {
		path := legacy.TextFromString("bbs/medal/")
		if i == 2 {
			path = legacy.Text{}
		}
		want = wapProfileOnlineConcat(want, legacy.TextFromString("<img src=\""), prefix, path, entry, legacy.TextFromString("\" alt=\".\"/>"))
	}
	if err != nil || calls != 3 || !reflect.DeepEqual(got, want) {
		t.Fatal("Medal raw prefix/path differs", got, want, calls, err)
	}
}

func TestWAPProfileRankMedalPropagatesReachedError(t *testing.T) {
	failure := errors.New("original IndexOf failure")
	calls := 0
	got, err := GetWAPProfileMedal(legacy.TextFromString("a|b|c"), nil, WAPProfileMedalSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) {
		calls++
		if calls == 2 {
			return 0, failure
		}
		return -1, nil
	}})
	if got != nil || err != failure || calls != 2 {
		t.Fatal("Medal added a catch, returned partial result or continued after error", got, err, calls)
	}
	got, err = GetWAPProfileMedal(legacy.TextFromString("a"), nil, WAPProfileMedalSteps{IndexOf: func(legacy.Text, legacy.Text) (int, error) { return int(int64(1) << 32), nil }})
	if got != nil || !errors.Is(err, ErrWAPProfileRankPending) {
		t.Fatal("outside CLR Int32 IndexOf domain was silently narrowed", got, err)
	}
}
