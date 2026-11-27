package httpapp

import (
 "errors"
 "testing"
 "kelin-go/internal/legacy"
)

func TestNativeAdminForumReplyEditLatestSixReplacementsDoesNotDoubleDollars(t *testing.T) {
 calls := 0
 actual, err := nativeAdminForumReplyEditToHTML(legacy.TextFromString("&\"'<$>\r\n\n"), func(key legacy.Text) (legacy.Text, error) { calls++; if key.String() != "KL_In" { t.Fatal(key) }; return legacy.Text{}, nil })
 if err != nil || actual.String() != "&amp;\u201c\u2018&lt;$&gt;[br]\n" || calls != 1 { t.Fatal(actual.String(), err, calls) }
}

func TestNativeAdminForumReplyEditFilterKeepsEmptyPatternInvalidCatchAndUTF16(t *testing.T) {
 actual, err := nativeAdminForumReplyEditToHTML(legacy.TextFromString("A\U0001f600B"), func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("[|\U0001f600|$"), nil })
 if err != nil || actual.String() != "A*B*" { t.Fatal(actual.String(), err) }
 actual, err = nativeAdminForumReplyEditToHTML(legacy.TextFromString("AB"), func(legacy.Text) (legacy.Text, error) { return legacy.TextFromString("x|"), nil })
 if err != nil || actual.String() != "*A*B*" { t.Fatal(actual.String(), err) }
}

func TestNativeAdminForumReplyEditEmptyTextSkipsConfigButUnavailableLookupFails(t *testing.T) {
 actual, err := nativeAdminForumReplyEditToHTML(nil, func(legacy.Text) (legacy.Text, error) { t.Fatal("empty config lookup"); return nil, nil })
 if err != nil || actual.String() != "" { t.Fatal(actual, err) }
 failure := legacy.ErrAppSettingsPending
 if _, err := nativeAdminForumReplyEditToHTML(legacy.TextFromString("text"), func(legacy.Text) (legacy.Text, error) { return nil, failure }); !errors.Is(err, failure) { t.Fatal(err) }
}
