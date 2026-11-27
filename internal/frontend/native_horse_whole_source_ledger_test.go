package frontend

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
)

// This tests the authored transport boundary with distinct trusted sentinels;
// it is not a genuine original ToWML conversion or an installed game receipt.
func TestHorseWholeOriginalErrorInsideOutsideBothVersions(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		for _, kind := range []HorsePageKind{HorseIndex, HorseHistory, HorseBets, HorseInfo} {
			v := horseTestView(kind, ver)
			rawError := "<i>raw-inner-error</i>"
			inside := kind == HorseHistory || kind == HorseBets
			if kind == HorseHistory {
				v.WholeSource.History.Error = &rawError
			}
			if kind == HorseBets {
				v.WholeSource.Bets.Error = &rawError
			}
			raw, err := HorseWholeBodySource(v)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(raw, rawError) != inside || strings.Contains(raw, "source-error") {
				t.Fatal("original ERROR conversion boundary changed", kind, ver)
			}
			ctx := context.Background()
			lease := horseWholeTestLease(t, ctx, v)
			lease.result = &HomepageContent{Template: "<article>converted-single-body</article>"}
			var out bytes.Buffer
			if err := RenderHorsePageWithWhole(&out, ctx, v, lease); err != nil {
				t.Fatal(err)
			}
			if lease.calls != 1 || lease.resolveCalls != 0 || strings.Contains(out.String(), rawError) || strings.Count(out.String(), "source-error") != func() int {
				if inside {
					return 0
				}
				return 1
			}() {
				t.Fatal("whole output repeats an inside slot or drops outside ERROR")
			}
			if !inside && strings.Index(out.String(), "source-error") < strings.Index(out.String(), "converted-single-body") {
				t.Fatal("outside ERROR moved before converted body")
			}
		}
	}
}

func TestHorseWholeAliasRejectedBeforeOwnedCloneOrClaim(t *testing.T) {
	v := horseTestView(HorseIndex, "2")
	v.Index.AdDown = v.Index.AdTop
	other := "<b>different-raw-same-ledger</b>"
	v.WholeSource.Index.AdDown = &other
	if _, err := HorseWholeBodySource(v); err == nil {
		t.Fatal("source clone hid conflicting raw bindings on the same pointer")
	}
	service := &horseWholeLease{}
	var out bytes.Buffer
	if RenderHorsePageWithWhole(&out, context.Background(), v, service) == nil || out.Len() != 0 || service.calls != 0 {
		t.Fatal("aliased raw slots passed into conversion")
	}
}

func TestHorseWholeOrderedRawNamesAndSelfNicknameExclusion(t *testing.T) {
	for _, ver := range []string{"1", "2"} {
		v := horseTestView(HorseIndex, ver)
		v.Index.ChatRows = []HorseChatRow{
			{GameID: "horse", GameName: "game-one", UserID: "568", Time: "time-one", Nickname: horseTestRich("native-nickname-one"), Content: horseTestRich("native-content-one"), Game: horseTestLink(horsePath(HorseIndex), horseQ(v)), User: horseTestLink("/bbs/userinfo.html", horseQ(v, "touserid", "568"))},
			{GameID: "horse", GameName: "game-two", UserID: "569", Time: "time-two", Nickname: horseTestRich("native-nickname-two"), Content: horseTestRich("native-content-two"), Game: horseTestLink(horsePath(HorseIndex), horseQ(v)), User: horseTestLink("/bbs/userinfo.html", horseQ(v, "touserid", "569"))},
		}
		v.Index.ChatMore = horseTestLink("/games/chat/book_re.html", horseQ(v, "nid", "horse"))
		n1, c1, n2, c2 := "<b>raw-nickname-one</b>", "<i>raw-content-one</i>", "<b>raw-nickname-two</b>", "<i>raw-content-two</i>"
		v.WholeSource.Index.Chats = []HorseRawChat{{&n1, &c1}, {&n2, &c2}}
		raw, err := HorseWholeBodySource(v)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(raw, "native-nickname") || strings.Contains(raw, "native-content") || strings.Index(raw, n1) > strings.Index(raw, n2) {
			t.Fatal("raw source list lost ownership or source ordering")
		}
		if (strings.Index(raw, c1) < strings.Index(raw, n1)) != (ver == "1") {
			t.Fatal("original compact/modern chat emission ordering changed")
		}

		b := horseTestView(HorseBets, ver)
		q := horseQ(b, "touserid", "568")
		q.Del("classid")
		if ver != "1" {
			q.Set("sid", b.SID)
		}
		b.Bets.Rows = []HorseBetRow{
			{Number: "1", PeriodID: "99", UserID: b.UserID, TypesName: "self-type", Money: "1", Nickname: horseTestRich("hidden-native-self")},
			{Number: "2", PeriodID: "99", UserID: "568", TypesName: "other-type", Money: "2", Nickname: horseTestRich("native-other"), User: horseTestLink("/bbs/userinfo.html", q)},
		}
		b.WholeSource.Bets.Nicknames = []*string{nil, &n1}
		body, err := HorseWholeBodySource(b)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(body, n1) || strings.Contains(body, "native-other") || strings.Contains(body, "hidden-native-self") {
			t.Fatal("record raw nickname emission differs from original self test")
		}
		b.WholeSource.Bets.Nicknames[0] = &n2
		if _, err := HorseWholeBodySource(b); err == nil {
			t.Fatal("hidden self nickname gained an unoriginal raw slot")
		}
	}
}

func TestHorseWholeCloneAllRawPayloadsEqualIndependentOracle(t *testing.T) {
	fixture := func(shape int) HorsePageView {
		s := "original-raw"
		v := HorsePageView{PageContext: horseNullContextFixture(shape), WholeSource: &HorseWholeSource{
			Index:   &HorseRawIndex{AdTop: horseCloneString(&s), AdDown: horseCloneString(&s)},
			History: &HorseRawHistory{Error: horseCloneString(&s), Pagination: horseCloneString(&s)},
			Bets:    &HorseRawBets{Error: horseCloneString(&s), Pagination: horseCloneString(&s)},
		}}
		if shape == 2 {
			v.WholeSource.Index.Chats = []HorseRawChat{}
			v.WholeSource.Bets.Nicknames = []*string{}
		}
		if shape == 3 {
			v.WholeSource.Index.Chats = []HorseRawChat{{horseCloneString(&s), horseCloneString(&s)}}
			v.WholeSource.Bets.Nicknames = []*string{nil, horseCloneString(&s)}
		}
		return v
	}
	for shape := 0; shape < 4; shape++ {
		source, expected := fixture(shape), fixture(shape)
		owned := CloneHorsePageView(source)
		if !reflect.DeepEqual(source, owned) {
			t.Fatal("complete raw DTO clone changed null/empty shape")
		}
		horseNullMutateOwned(reflect.ValueOf(&owned))
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("complete raw clone shares mutable state")
		}
	}
}
