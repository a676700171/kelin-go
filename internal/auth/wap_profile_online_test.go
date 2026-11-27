package auth

import (
	"errors"
	"fmt"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestWAPProfileOnlineOrdinalFlagAndRawUnits(t *testing.T) {
	prefix, sex := legacy.Text{0xd800, 0, '"', '/'}, legacy.Text{'1', '"', 0, 0xdc00}
	for _, flag := range []legacy.Text{nil, {}, legacy.TextFromString("1"), legacy.TextFromString(" 1"), legacy.TextFromString("01"), {'1', 0}, {0xff11}} {
		status, alt := "off", "OFFLINE"
		if reflect.DeepEqual(flag, legacy.Text{'1'}) {
			status, alt = "on", "ONLINE"
		}
		want := wapProfileOnlineConcat(legacy.TextFromString("<img src=\""), prefix, legacy.TextFromString("NetImages/"+status), sex, legacy.TextFromString(".gif\" alt=\""+alt+"\"/>"))
		got, err := GetWAPProfileOnline(prefix, flag, sex)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("raw online units or ordinal flag changed", flag, err)
		}
	}
	got, err := GetWAPProfileOnline(nil, nil, nil)
	if err != nil || !textEqual(got, "<img src=\"NetImages/off.gif\" alt=\"OFFLINE\"/>") {
		t.Fatal("null concat was not empty", got, err)
	}
}

func TestWAPProfileOnlineOLTimeStrictReverseAndUncheckedMultiply(t *testing.T) {
	for _, c := range []struct {
		level string
		times int64
		want  string
	}{
		{"0|1|2_a|b|c", 172800, "b"},
		{"0|1|2_a|b|c", 172801, "c"},
		{"2|1|0_a|b|c", 1, "c"},
		{"24856_a", 0, "a"},
		{"24855_a", 2147472000, ""},
		{"-1_a", -86400, ""},
		{"-1_a", -86399, "a"},
	} {
		got, err := GetWAPProfileOLTimePic(nil, legacy.TextFromString(c.level), c.times, WAPProfileOnlineSteps{})
		want := legacy.Text{}
		if c.want != "" {
			want = legacy.TextFromString("<img src=\"bbs/medal/" + c.want + "\" alt=\".\"/>")
		}
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Fatal("reverse scan, strict threshold or original Int32 multiplication differs", c, got, err)
		}
	}
}

func TestWAPProfileOnlineOLTimeOriginalCatchAndReachedConversion(t *testing.T) {
	for _, level := range []legacy.Text{nil, {}, legacy.TextFromString("plain"), legacy.TextFromString("_"), legacy.TextFromString("x_a"), legacy.TextFromString("2147483648_a"), legacy.TextFromString("0|1_short")} {
		got, err := GetWAPProfileOLTimePic(nil, level, 86401, WAPProfileOnlineSteps{})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal("original catch/default did not return nonnull empty", level, got, err)
		}
	}
	for _, level := range []legacy.Text{nil, {}, legacy.TextFromString("plain")} {
		got, err := GetWAPProfileOLTimePic(nil, level, 0, WAPProfileOnlineSteps{ConvertInt32: func(legacy.Text) (int32, error) { t.Fatal("early domain eagerly reached conversion"); return 0, nil }})
		if err != nil || got == nil || len(got) != 0 {
			t.Fatal(err)
		}
	}
	var inputs []legacy.Text
	got, err := GetWAPProfileOLTimePic(nil, legacy.TextFromString("bad|1_a|b"), 86401, WAPProfileOnlineSteps{ConvertInt32: func(v legacy.Text) (int32, error) {
		inputs = append(inputs, v)
		return ConvertWAPProfileOnlineInt32ZhCN(v)
	}})
	if err != nil || !textEqual(got, "<img src=\"bbs/medal/b\" alt=\".\"/>") || len(inputs) != 1 || !textEqual(inputs[0], "1") {
		t.Fatal("unreached lower bad threshold was parsed eagerly", inputs, got, err)
	}
}

func TestWAPProfileOnlineOLTimePendingDoesNotBecomeBusinessEmpty(t *testing.T) {
	failure := fmt.Errorf("%w: custom NumberFormat converter", ErrWAPProfileOnlinePending)
	got, err := GetWAPProfileOLTimePic(nil, legacy.TextFromString("0_a"), 1, WAPProfileOnlineSteps{ConvertInt32: func(legacy.Text) (int32, error) { return 0, failure }})
	if got != nil || err != failure || !errors.Is(err, ErrWAPProfileOnlinePending) {
		t.Fatal("unfinished dependency swallowed by original catch", got, err)
	}
	ordinary := errors.New("original-compatible conversion failure")
	got, err = GetWAPProfileOLTimePic(nil, legacy.TextFromString("0_a"), 1, WAPProfileOnlineSteps{ConvertInt32: func(legacy.Text) (int32, error) { return 0, ordinary }})
	if got == nil || len(got) != 0 || err != nil {
		t.Fatal("ordinary conversion exception escaped original catch", got, err)
	}
}
