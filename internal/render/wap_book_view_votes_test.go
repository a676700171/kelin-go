package render

import (
	"errors"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func TestWAPBookViewVotesLazyAndWrongTypeDomain(t *testing.T) {
	txt := legacy.TextFromString
	for _, wml := range []bool{true, false} {
		builder := txt("prefix")
		s := &auth.WAPBookViewState{Book: &auth.WAPBBSModel{}, HTML: &builder, VoteList: "not an original typed vote list"}
		if err := AppendWAPBookViewVotes(s, wml); err != nil || builder.String() != "prefix" {
			t.Fatal("inactive vote inspected builder/list or changed output", err)
		}
		s.Book.IsVote = 1
		if err := AppendWAPBookViewVotes(s, wml); !errors.Is(err, auth.ErrWAPBookViewPending) || !strings.HasSuffix(builder.String(), "----------<br/>\u6295\u7968\u9009\u9879\uff1a<br/>") {
			t.Fatal("unsupported Go type became empty original success or lost prefix", err, builder.String())
		}
	}
	if err := AppendWAPBookViewVotes(nil, true); err == nil {
		t.Fatal("null page accepted")
	}
}
