package main

import "testing"

func TestNativeAccountPageNonceKeepsOriginalExclusiveRange(t *testing.T) {
	for i := 0; i < 32; i++ {
		value, err := nativeAccountPageNonce()
		if err != nil || value < 5000 || value >= 99999 {
			t.Fatalf("original page nonce: value=%d err=%v", value, err)
		}
	}
}
