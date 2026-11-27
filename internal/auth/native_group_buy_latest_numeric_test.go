package auth

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"kelin-go/internal/legacy"
)

func TestNativeGroupBuyLatestNumericPredicateKeepsRawInt64Boundary(t *testing.T) {
	x := legacy.TextFromString
	for _, tc := range []struct {
		name    string
		value   legacy.Text
		numeric bool
	}{
		{"null", nil, false},
		{"empty", legacy.Text{}, false},
		{"zero", x("0"), true},
		{"plus-zero", x("+0"), true},
		{"minus-zero", x("-0"), false},
		{"positive", x("2"), true},
		{"positive-space", x(" \t+2\r\n"), true},
		{"negative", x("-2"), false},
		{"negative-space", x(" \t-2\r\n"), false},
		{"negative-int64-min", x("-9223372036854775808"), false},
		{"negative-int32-underflow", x("-2147483649"), false},
		{"positive-int32-overflow", x("2147483648"), true},
		{"positive-int64-max", x("9223372036854775807"), true},
		{"positive-int64-overflow", x("9223372036854775808"), false},
		{"exponent", x("1e2"), false},
		{"decimal", x("2.0"), false},
		{"positive-trailing-nul", x("2\x00"), true},
		{"negative-trailing-nul", x("-2\x00"), false},
		{"invalid-surrogate", legacy.Text{0xd800, '2'}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := slices.Clone(tc.value)
			got, err := nativeGroupBuyLatestNumeric(tc.value)
			if err != nil || got != tc.numeric {
				t.Fatalf("latest numeric predicate: got=%v err=%v want=%v", got, err, tc.numeric)
			}
			if !slices.Equal(before, tc.value) || (before == nil) != (tc.value == nil) {
				t.Fatal("predicate changed raw input")
			}
		})
	}
	older, err := legacy.CLRIsNumericZhCN(x("-2"))
	if err != nil || !older {
		t.Fatal("the older shared numeric oracle was changed", older, err)
	}
}

func TestNativeGroupBuyLatestNegativeNumFallsBackBeforePriceAndVisit(t *testing.T) {
	for _, num := range []string{"-2", "-0", " \t-2\r\n", "-2147483649", "-9223372036854775808"} {
		t.Run(num, func(t *testing.T) {
			owner, user := nativeGroupBuyTestAccount(t, false)
			store := &nativeGroupBuyTestStore{price: 7}
			in := nativeGroupBuyTestInput()
			in.Num = legacy.TextFromString(num)
			out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error {
				store.trace = append(store.trace, "visit")
				return nil
			})
			if err != nil || out.Info != "OK" || out.Num != "1" || out.Price != 7 || !out.VisitReached ||
				len(out.Receipts) != 2 || !reflect.DeepEqual(store.trace, []string{"identity", "update", "log", "visit"}) {
				t.Fatalf("latest negative fallback lost original payment/Visit: %+v %v %v", out, err, store.trace)
			}
			if store.log.Amount != 7 {
				t.Fatal("negative request entered old closed/negative-price branch", store.log)
			}
		})
	}
}

func TestNativeGroupBuyLatestPositiveMonthsAndInt32FailureOrder(t *testing.T) {
	for _, tc := range []struct {
		name, input, normalized, info string
		price                         int64
		parseFailure                  bool
	}{
		{"positive", "2", "2", "OK", 14, false},
		{"plus", "+2", "+2", "OK", 14, false},
		{"zero", "0", "0", "CLOSE", 0, false},
		{"above100", "101", "1000", "OK", 7000, false},
		{"exponent-default", "1e2", "1", "OK", 7, false},
		{"int64-overflow-default", "9223372036854775808", "1", "OK", 7, false},
		{"int32-overflow", "2147483648", "2147483648", "", 0, true},
		{"int64-max-int32-overflow", "9223372036854775807", "9223372036854775807", "", 0, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			owner, user := nativeGroupBuyTestAccount(t, false)
			store := &nativeGroupBuyTestStore{price: 7}
			in := nativeGroupBuyTestInput()
			in.Num = legacy.TextFromString(tc.input)
			out, err := nativeGroupBuyTestController(store).Execute(context.Background(), owner, user, in, func() error {
				store.trace = append(store.trace, "visit")
				return nil
			})
			if tc.parseFailure {
				if err == nil || out.Num != tc.normalized || out.VisitReached || len(out.Receipts) != 0 || len(store.trace) != 0 {
					t.Fatalf("Int32 failure reached GetModel/payment/Visit: %+v %v %v", out, err, store.trace)
				}
				return
			}
			if err != nil || out.Num != tc.normalized || out.Info != tc.info || out.Price != tc.price || !out.VisitReached {
				t.Fatalf("original positive/nonnumeric month branch changed: %+v %v", out, err)
			}
			want := []string{"identity", "visit"}
			if tc.info == "OK" {
				want = []string{"identity", "update", "log", "visit"}
			}
			if !reflect.DeepEqual(store.trace, want) {
				t.Fatal("original statement/Visit order changed", store.trace, want)
			}
		})
	}
}
