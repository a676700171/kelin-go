package auth

import "testing"

func TestNativeClanReviewOriginalBranchOrder(t *testing.T) {
	if got := NativeClanReviewInfo("0007", 3, 3, 1); got != "\u4f1a\u5458ID:0007\u5df2\u7ecf\u52a0\u5165\u4e863\u4e2a\u5bb6\u65cf\uff0c\u7cfb\u7edf\u9650\u5b9a\u6700\u591a\u4e3a:3\u4e2a" {
		t.Fatalf("cap-before-duplicate/spelling: %q", got)
	}
	if got := NativeClanReviewInfo("7", 0, 3, 1); got != "\u4f1a\u5458ID:7\u5df2\u7ecf\u5728\u672c\u5bb6\u65cf\u6210\u5458\u4e2d\u4e86\u3002" {
		t.Fatalf("duplicate: %q", got)
	}
	if got := NativeClanReviewInfo("7", 0, 3, 0); got != "" {
		t.Fatalf("accepted: %q", got)
	}
	if got := NativeClanReviewInfo("7", 0, 0, 0); got == "" {
		t.Fatal("zero maximum must deny, not default")
	}
}
