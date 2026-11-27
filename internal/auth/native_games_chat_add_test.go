package auth

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/legacy"
)

func chatAddFixture() (NativeGamesChatAddInput, NativeGamesChatAddSteps, *[]string, *NativeGamesChatSpeech, *legacy.Text) {
	calls := []string{}
	speech := new(NativeGamesChatSpeech)
	visit := new(legacy.Text)
	in := NativeGamesChatAddInput{SiteID: 1000, UserID: 42, GameID: "waBao", Nickname: "name", WaitingSeconds: "0", Content: legacy.TextFromString(" hello ")}
	p := NativeGamesChatAddSteps{
		IndexOf: func(v, needle legacy.Text) (int, error) {
			calls = append(calls, "IndexOf")
			return strings.Index(v.String(), needle.String()), nil
		},
		ActionSeconds: func() (int64, error) { calls = append(calls, "seconds"); return 10, nil },
		SiteIsCheck:   func() (int64, error) { calls = append(calls, "isCheck"); return 1, nil },
		Now: func() time.Time {
			calls = append(calls, "Now")
			return time.Date(2026, 11, 19, 12, 0, 0, 0, time.Local)
		},
		Insert:   func(v NativeGamesChatSpeech) error { calls = append(calls, "Insert"); *speech = v; return nil },
		Remember: func(v legacy.Text) error { calls = append(calls, "Session"); return nil },
		Visit:    func(v legacy.Text) error { calls = append(calls, "Visit"); *visit = slices.Clone(v); return nil },
	}
	return in, p, &calls, speech, visit
}

func TestNativeGamesChatExactContentAndZeroWait(t *testing.T) {
	in, p, calls, speech, _ := chatAddFixture()
	out, err := AddNativeGamesChatOriginal(in, p)
	if err != nil || out.Info != "OK" || !out.Committed || !out.VisitAttempted || speech.Content != " hello " || speech.IsCheck != 1 || speech.GameName != "\u6316\u5b9d" {
		t.Fatalf("out=%+v speech=%+v err=%v", out, speech, err)
	}
	if !slices.Equal(*calls, []string{"IndexOf", "isCheck", "Now", "Insert", "Session", "Visit"}) {
		t.Fatal(*calls)
	}
}

func TestNativeGamesChatRejectedBranchesStillVisit(t *testing.T) {
	for _, branch := range []string{"NULL", "ERR_FORMAT", "REPEAT", "WAITING"} {
		t.Run(branch, func(t *testing.T) {
			in, p, calls, _, _ := chatAddFixture()
			switch branch {
			case "NULL":
				in.Content = legacy.TextFromString("\u2003\t")
			case "ERR_FORMAT":
				in.Content = legacy.TextFromString("$(x)")
			case "REPEAT":
				in.PreviousPresent = true
				in.Previous = slices.Clone(in.Content)
				in.WaitingSeconds = "invalid"
			case "WAITING":
				in.WaitingSeconds = "11"
			}
			out, err := AddNativeGamesChatOriginal(in, p)
			if err != nil || out.Info != branch || out.Committed || !out.VisitAttempted {
				t.Fatalf("out=%+v err=%v", out, err)
			}
			for _, name := range *calls {
				if name == "Insert" || name == "Session" || name == "isCheck" {
					t.Fatal(*calls)
				}
			}
			if (*calls)[len(*calls)-1] != "Visit" {
				t.Fatal(*calls)
			}
			if branch == "REPEAT" && slices.Contains(*calls, "seconds") {
				t.Fatal(*calls)
			}
		})
	}
}

func TestNativeGamesChatWaitUsesStrictGreaterAndOriginalNegative(t *testing.T) {
	for _, waiting := range []string{"10", "-1"} {
		in, p, calls, _, _ := chatAddFixture()
		in.WaitingSeconds = waiting
		out, err := AddNativeGamesChatOriginal(in, p)
		if err != nil || out.Info != "OK" || !slices.Contains(*calls, "seconds") {
			t.Fatalf("%s %+v %v %v", waiting, out, *calls, err)
		}
	}
}

func TestNativeGamesChatStoredTextIsNotTrimmedForRepeat(t *testing.T) {
	in, p, _, _, _ := chatAddFixture()
	in.PreviousPresent = true
	in.Previous = legacy.TextFromString("hello")
	out, err := AddNativeGamesChatOriginal(in, p)
	if err != nil || out.Info != "OK" {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestNativeGamesChatCultureGuardIsActuallyCalled(t *testing.T) {
	in, p, calls, _, _ := chatAddFixture()
	p.IndexOf = func(_, needle legacy.Text) (int, error) {
		if needle.String() != "$(" {
			t.Fatal(needle)
		}
		return 1, nil
	}
	out, err := AddNativeGamesChatOriginal(in, p)
	if err != nil || out.Info != "ERR_FORMAT" || !slices.Equal(*calls, []string{"Visit"}) {
		t.Fatalf("%+v %v %v", out, *calls, err)
	}
}

func TestNativeGamesChatVisitTruncatesUTF16Only(t *testing.T) {
	in, p, _, speech, visit := chatAddFixture()
	in.Content = legacy.TextFromString("123456789\U0001F600z")
	out, err := AddNativeGamesChatOriginal(in, p)
	want := append(slices.Clone(in.Content[:10]), legacy.TextFromString("...")...)
	if err != nil || !out.Committed || speech.Content != in.Content.String() || !slices.Equal(*visit, want) {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestNativeGamesChatPostCommitFailureKeepsCommit(t *testing.T) {
	failure := errors.New("session unavailable")
	in, p, calls, _, _ := chatAddFixture()
	p.Remember = func(legacy.Text) error { return failure }
	out, err := AddNativeGamesChatOriginal(in, p)
	var stopped *NativeGamesChatAddFailure
	if !errors.Is(err, failure) || !errors.As(err, &stopped) || !out.Committed || out.Info != "OK" || out.VisitAttempted || stopped.Stage != "Session content" || slices.Contains(*calls, "Visit") {
		t.Fatalf("%+v %v %v", out, *calls, err)
	}
}

func TestNativeGamesChatVisitFailureIsNotRollback(t *testing.T) {
	failure := errors.New("visit unavailable")
	in, p, _, _, _ := chatAddFixture()
	p.Visit = func(legacy.Text) error { return failure }
	out, err := AddNativeGamesChatOriginal(in, p)
	if !errors.Is(err, failure) || !out.Committed || !out.VisitAttempted || out.Info != "OK" {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestNativeGamesChatGameNameDoesNotTrim(t *testing.T) {
	for id, want := range map[string]string{"WaBaO": "\u6316\u5b9d", " waBao": "\u5f53\u524d", "": "\u5f53\u524d", "quankun": "\u4e7e\u5764\u5b9d", "ball": "\u7403\u5f69"} {
		got, err := NativeGamesChatGameName(id)
		if err != nil || got != want {
			t.Fatalf("%q: %q %v", id, got, err)
		}
	}
}

func TestNativeGamesChatInsertIdentityFailureKeepsCommitBeforeInfo(t *testing.T) {
	cause := errors.New("identity overflow")
	in, p, calls, _, _ := chatAddFixture()
	p.Insert = func(NativeGamesChatSpeech) error {
		return &NativeWaBaoCommandFailure{Command: "games chat insert", CommandCommitted: true, Cause: cause}
	}
	out, err := AddNativeGamesChatOriginal(in, p)
	if !errors.Is(err, cause) || !out.Committed || out.Info != "" || out.VisitAttempted || slices.Contains(*calls, "Session") || slices.Contains(*calls, "Visit") {
		t.Fatalf("%+v %v %v", out, *calls, err)
	}
}

func TestNativeGamesChatNullDoesNotRequireUnreachedWriteSteps(t *testing.T) {
	in := NativeGamesChatAddInput{SiteID: 1000, UserID: 42, Content: legacy.TextFromString(" ")}
	visits := 0
	out, err := AddNativeGamesChatOriginal(in, NativeGamesChatAddSteps{Visit: func(legacy.Text) error { visits++; return nil }})
	if err != nil || out.Info != "NULL" || out.Committed || visits != 1 {
		t.Fatal(out, visits, err)
	}
}
