package repository

import (
	"errors"
	"reflect"
	"testing"

	"kelin-go/internal/legacy"
)

func TestBBSAdjacentANDReadLexerPreservesOriginalAndWriteScope(t *testing.T) {
	for _, source := range []string{"1=2AND userid=1000", "1=2and userid=1000", "1=2AnD userid=1000"} {
		where, args, err := bbsListWhere(legacy.TextFromString(source))
		if err != nil || where != " WHERE 1=2 AND `userid`=CAST(? AS DECIMAL(38,0))" || !reflect.DeepEqual(args, []any{"1000"}) {
			t.Fatal("original adjacent AND read tokens differ", source, where, args, err)
		}
		shared, _, err := userVisitWriteTokens(legacy.TextFromString(source))
		if err != nil || len(shared) != 6 || shared[2] != (visitToken{"integer", source[2:6]}) {
			t.Fatal("forum read change expanded Visit-write lexer", source, shared, err)
		}
	}
	for _, source := range []string{"1=2ANDuserid=1000", "1=2AND3", "1=2abcAND userid=1000", "1=[2AND] userid=1000", "1='2AND' userid=1000", "1=2AND"} {
		if _, _, err := bbsListWhere(legacy.TextFromString(source)); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("unproved adjacent token shape was admitted", source, err)
		}
	}
	tokens, literals, err := bbsListTokens(legacy.TextFromString("book_pub='2AND'"))
	if err != nil || len(tokens) != 3 || tokens[2].kind != "string" || len(literals) != 1 || literals[0].String() != "2AND" {
		t.Fatal("forum lexer rewrote quoted literal", tokens, literals, err)
	}
}
