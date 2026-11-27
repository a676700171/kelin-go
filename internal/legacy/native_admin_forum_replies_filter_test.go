package legacy

import "testing"

func TestNativeAdminForumRepliesLatestBaseFilterPreservesDollar(t *testing.T) {
	got, err := NativeAdminForumRepliesToHtm(TextFromString("&\"'<x>$\r\n"), "")
	if err != nil || got.String() != "&amp;\u201c\u2018&lt;x&gt;$[br]" {
		t.Fatal(got.String(), err)
	}
}

func TestNativeAdminForumRepliesLatestBaseFilterKeepsEmptyPattern(t *testing.T) {
	got, err := NativeAdminForumRepliesToHtm(TextFromString("cat"), "cat|")
	if err != nil || got.String() != "***" {
		t.Fatal(got.String(), err)
	}
}
