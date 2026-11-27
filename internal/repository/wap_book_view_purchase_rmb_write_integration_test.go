package repository

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func purchaseSetExpectedRMB(t *testing.T, data *counterSQLDataset, id int64, value string) {
	t.Helper()
	for _, row := range data.Tables[0].Rows {
		if row[0].Number == fmt.Sprint(id) {
			row[61] = counterSQLCell{Kind: "System.Decimal", Number: value}
			return
		}
	}
	t.Fatal("fixture RMB user not found", id)
}

func TestMySQLWAPBookViewPurchaseRMBOwnedBoundaries(t *testing.T) {
	if os.Getenv("KELIN_TEST_BBS_PURCHASE_ISOLATED") != "1" {
		t.Skip("requires approved independent purchase schema")
	}
	cases := []struct {
		name, balance, amount, op string
		noMatch                   bool
	}{
		{"whole-buyer-fraction", "1.2345", "5", "-", false},
		{"whole-author-cross-site", "-1.2345", "5", "+", false},
		{"leading-zero", "0.0001", "0000000000000000000000000000000000000001", "+", false},
		{"int-max", "1.2345", "2147483647", "+", false},
		{"numeric-first", "1.2345", "2147483648", "+", false},
		{"int-min", "1.2345", "-2147483648", "+", false},
		{"numeric-negative-first", "1.2345", "-2147483649", "-", false},
		{"positive-edge-ok", "922337203685476.5807", "1", "+", false},
		{"positive-edge-overflow", "922337203685477.5807", "1", "+", false},
		{"negative-edge-ok", "-922337203685476.5808", "1", "-", false},
		{"negative-edge-overflow", "-922337203685477.5808", "1", "-", false},
		{"positive-edge-zero", "922337203685477.5807", "0", "+", false},
		{"negative-edge-zero", "-922337203685477.5808", "0", "-", false},
		{"long-max-overflow", "0", "9223372036854775807", "+", false},
		{"long-min-overflow", "0", "-9223372036854775808", "+", false},
		{"zero-row-huge", "0", "9223372036854775807", "-", true},
		{"zero-row-negative-huge", "0", "-9223372036854775808", "+", true},
		{"negative-spaced", "1.2345", "- 1", "-", false},
		{"positive-spaced", "-1.2345", "+ 1", "+", false},
	}
	for _, noBackslash := range []bool{false, true} {
		t.Run(fmt.Sprintf("no-backslash=%t", noBackslash), func(t *testing.T) {
			s := newWAPBookViewPurchaseIsolation(t)
			ctx := context.Background()
			conn := s.acquire(t)
			mode := "STRICT_TRANS_TABLES"
			if noBackslash {
				mode += ",NO_BACKSLASH_ESCAPES"
			}
			if _, err := conn.ExecContext(ctx, "SET SESSION sql_mode=?", mode); err != nil {
				t.Fatal(err)
			}
			conn.Close()
			bll := wapChargeMoneySavedUserBLL(t, s.db)
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					base := purchaseOriginalUserBaseline(t)
					target := int64(8)
					if c.name == "whole-author-cross-site" {
						target = 9
					}
					purchaseSetExpectedRMB(t, &base, target, c.balance)
					wapChargeMoneySeedOriginal(t, s, base)
					wapChargeMoneyVerifyOriginal(t, s.db, base)
					expected := purchaseOriginalUserBaseline(t)
					purchaseSetExpectedRMB(t, &expected, target, c.balance)
					want, overflow := purchaseRMBExpected(t, c.balance, c.amount, c.op)
					user := target
					if c.noMatch {
						user = 99999
						overflow = false
					} else if !overflow {
						purchaseSetExpectedRMB(t, &expected, target, want)
					}
					rows, err := bll.UpdateWAPBookViewPurchaseSQL(ctx, legacy.TextFromString(fmt.Sprintf("update [user] set RMB=RMB%s %s where userid=%d", c.op, c.amount, user)))
					var nativeOverflow *WAPBookViewPurchaseRMBOverflow
					if overflow {
						if !errors.As(err, &nativeOverflow) || nativeOverflow.SQLNumber() != 8115 {
							t.Fatal("native RMB assignment did not preserve original SQL8115", c, rows, err)
						}
					} else if err != nil || rows != func() int64 {
						if c.noMatch {
							return 0
						}
						return 1
					}() {
						t.Fatal("native RMB value/count differs", c, rows, err)
					}
					wapChargeMoneyVerifyOriginal(t, s.db, expected)
					t.Logf("RMB native case=%s full66+39wires unchanged-other-columns overflow=%t zero=%t", c.name, overflow, c.noMatch)
				})
			}
			for _, scenario := range []string{"adjacent-comment-all", "comment-newline-predicate", "partial-author-overflow", "invalid-stored-pending"} {
				t.Run(scenario, func(t *testing.T) {
					base := purchaseOriginalUserBaseline(t)
					purchaseSetExpectedRMB(t, &base, 8, "12.3456")
					if scenario == "partial-author-overflow" {
						purchaseSetExpectedRMB(t, &base, 9, "922337203685477.5807")
					}
					if scenario == "invalid-stored-pending" {
						purchaseSetExpectedRMB(t, &base, 8, "922337203685477.5808")
					}
					wapChargeMoneySeedOriginal(t, s, base)
					wapChargeMoneyVerifyOriginal(t, s.db, base)
					switch scenario {
					case "adjacent-comment-all", "comment-newline-predicate":
						sql := "update [user] set RMB=RMB--1'INVALID where userid=8"
						want := int64(5)
						if scenario == "comment-newline-predicate" {
							sql = strings.ReplaceAll(sql, "where userid=8", "\r\nwhere userid=8")
							want = 1
						}
						if rows, err := bll.UpdateWAPBookViewPurchaseSQL(ctx, legacy.TextFromString(sql)); err != nil || rows != want {
							t.Fatal("original RMB -- matched rows changed", rows, err)
						}
					case "partial-author-overflow":
						if rows, err := bll.UpdateWAPBookViewPurchaseSQL(ctx, legacy.TextFromString("update [user] set RMB=RMB-1 where userid=8")); err != nil || rows != 1 {
							t.Fatal(rows, err)
						}
						purchaseSetExpectedRMB(t, &base, 8, "11.3456")
						_, err := bll.UpdateWAPBookViewPurchaseSQL(ctx, legacy.TextFromString("update [user] set RMB=RMB+1 where userid=9"))
						var overflow *WAPBookViewPurchaseRMBOverflow
						if !errors.As(err, &overflow) {
							t.Fatal("author failure did not stop independently", err)
						}
					case "invalid-stored-pending":
						if _, err := bll.UpdateWAPBookViewPurchaseSQL(ctx, legacy.TextFromString("update [user] set RMB=RMB-1 where userid=8")); !errors.Is(err, auth.ErrWAPUserVisitDALPending) {
							t.Fatal("invalid mapped MONEY admitted", err)
						}
					}
					wapChargeMoneyVerifyOriginal(t, s.db, base)
					t.Logf("RMB native case=%s full66+39wires unchanged-other-columns", scenario)
				})
			}
		})
	}
}
