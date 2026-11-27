package auth

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func clanSubmitFixture() (NativeClanChatSubmitSteps, *[]string, *legacy.Text) {
	events := []string{}
	var saved legacy.Text
	steps := NativeClanChatSubmitSteps{Waiting: func() (bool, error) { events = append(events, "wait"); return false, nil }, Write: func(value legacy.Text) error { events = append(events, "write"); return nil }, SetContent: func(value legacy.Text) error { events = append(events, "session"); saved = value; return nil }, Visit: func() error { events = append(events, "visit"); return nil }}
	return steps, &events, &saved
}

func TestNativeClanChatNullFormatRepeatDoNotReachTimeOrSQLButVisit(t *testing.T) {
	for _, test := range []struct{ content, previous, info string }{{"   ", "", "NULL"}, {"raw $(x)", "raw $(x)", "ERR_FORMAT"}, {"same", "same", "REPEAT"}} {
		steps, events, _ := clanSubmitFixture()
		info, err := SubmitNativeClanChat(legacy.TextFromString(test.content), legacy.TextFromString(test.previous), steps)
		if err != nil || info != test.info || !reflect.DeepEqual(*events, []string{"visit"}) {
			t.Fatal(test, info, err, *events)
		}
	}
}

func TestNativeClanChatComparesUntruncatedTextThenStoresExactlyLeft400(t *testing.T) {
	steps, events, saved := clanSubmitFixture()
	content := legacy.TextFromString(strings.Repeat("x", 401))
	previous := legacy.TextFromString(strings.Repeat("x", 400))
	info, err := SubmitNativeClanChat(content, previous, steps)
	if err != nil || info != "OK" || len(*saved) != 400 || !reflect.DeepEqual(*events, []string{"wait", "write", "session", "visit"}) {
		t.Fatal(info, err, len(*saved), *events)
	}
}

func TestNativeClanChatWriteFailureKeepsPrefixWithoutForgedSessionOrVisit(t *testing.T) {
	steps, events, saved := clanSubmitFixture()
	failure := errors.New("synthetic insert failure")
	steps.Write = func(legacy.Text) error { *events = append(*events, "write"); return failure }
	info, err := SubmitNativeClanChat(legacy.TextFromString("hello"), nil, steps)
	if !errors.Is(err, failure) || info != "" || *saved != nil || !reflect.DeepEqual(*events, []string{"wait", "write"}) {
		t.Fatal(info, err, *saved, *events)
	}
}

func TestNativeClanChatWaitingStillVisitsAndNeverWrites(t *testing.T) {
	steps, events, _ := clanSubmitFixture()
	steps.Waiting = func() (bool, error) { *events = append(*events, "wait"); return true, nil }
	info, err := SubmitNativeClanChat(legacy.TextFromString("hello"), nil, steps)
	if err != nil || info != "WAITING" || !reflect.DeepEqual(*events, []string{"wait", "visit"}) {
		t.Fatal(info, err, *events)
	}
}
