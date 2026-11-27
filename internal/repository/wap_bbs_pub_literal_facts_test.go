package repository

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"kelin-go/internal/legacy"
)

func bbsPubTestQuoted(raw legacy.Text) legacy.Text {
	text := legacy.TextFromString("book_pub='")
	for _, unit := range raw {
		text = append(text, unit)
		if unit == '\'' {
			text = append(text, unit)
		}
	}
	return append(text, '\'')
}

func bbsPubTestParse(t *testing.T, source legacy.Text) (*bbsPredicateNode, *bbsListPredicateParser) {
	t.Helper()
	tokens, literals, err := bbsListTokens(source)
	if err != nil {
		t.Fatal(err)
	}
	p := &bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
	root, err := bbsParsePredicate(p, nil)
	if err != nil || p.pos != len(tokens) {
		t.Fatal("raw pub AST parse differs", p.pos, len(tokens), err)
	}
	return root, p
}

func TestBBSPubLiteralActualNumericRequestsRemainRaw(t *testing.T) {
	f := bbsSearchPubOriginalFixture(t)
	count, sawNUL, sawLong := 0, false, false
	for _, equality := range f.Equality {
		if !equality.Emitted {
			continue
		}
		t.Run(equality.Name, func(t *testing.T) {
			root, p := bbsPubTestParse(t, bbsPubTestQuoted(equality.Literal))
			if root.kind != bbsPredicateLeaf || !root.pub || root.pubLiteral == nil || p.args != nil {
				t.Fatal("pub was coerced to an ordinary number or scratch binding", root, p.args)
			}
			literal := root.pubLiteral
			wire, err := legacy.EncodeSQLVarCharCP936(equality.Literal)
			if err != nil || !slices.Equal(literal.rawValue(), equality.Literal) || !slices.Equal(literal.sqlValue(), equality.Literal) || !slices.Equal(literal.wireValue(), wire) {
				t.Fatal("successful original literal was trimmed, reformatted or transcoded", equality.Name, err)
			}
			for _, pair := range equality.Pairs {
				if !slices.Equal(literal.sqlValue(), pair.Literal) {
					t.Fatal("non-N literal differs from native SQL received value", pair.Name)
				}
			}
			if sql, args, err := bbsRenderPredicate(root); !errors.Is(err, ErrWAPBBSListStoragePending) || sql != "" || args != nil || !strings.HasSuffix(err.Error(), ": SQL80 pub sequence comparator") {
				t.Fatal("raw literal/facts silently enabled an unproved sequence comparator", sql, args, err)
			}
		})
		count++
		sawNUL = sawNUL || slices.Contains(equality.Literal, 0)
		sawLong = sawLong || len(equality.Literal) == 1101
	}
	if count != 23 || !sawNUL || !sawLong {
		t.Fatal("complete original Numeric success literal ledger missing", count, sawNUL, sawLong)
	}
}

func TestBBSPubLiteralOwnsRawWireAndASTScope(t *testing.T) {
	raw := legacy.Text{' ', '+', '0', '0', '1', '\t', 0}
	literal, err := newBBSPubLiteral(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := slices.Clone(raw)
	raw[0] = 'x'
	value, sql, wire := literal.rawValue(), literal.sqlValue(), literal.wireValue()
	value[0], sql[0], wire[0] = 'y', 'z', 'w'
	if !slices.Equal(literal.rawValue(), want) || !slices.Equal(literal.sqlValue(), want) || literal.wireValue()[0] != ' ' {
		t.Fatal("raw literal retained caller/output aliases")
	}
	for _, source := range []string{"book_pub='2AND''x'", "[BOOK_PUB]='2AND''x'"} {
		root, _ := bbsPubTestParse(t, legacy.TextFromString(source))
		if root.pubLiteral.rawValue().String() != "2AND'x" {
			t.Fatal("quoted/escaped pub literal was reinterpreted as SQL", source)
		}
	}
	root, _ := bbsPubTestParse(t, legacy.TextFromString("userid=1000 and (id=1 or book_pub='001')"))
	if !root.hasPub() {
		t.Fatal("raw pub leaf lost its deferred scope identity")
	}
	base := root.withoutPub()
	sqlText, args, err := bbsRenderPredicate(base)
	if err != nil || sqlText != "`userid`=CAST(? AS DECIMAL(38,0))" || !reflect.DeepEqual(args, []any{"1000"}) {
		t.Fatal("raw pub borrowed its OR sibling as necessary scope", sqlText, args, err)
	}
	for _, source := range []string{"book_pub=1", "book_pub is null", "book_pub in ('1')"} {
		tokens, literals, err := bbsListTokens(legacy.TextFromString(source))
		if err != nil {
			t.Fatal(err)
		}
		p := &bbsListPredicateParser{userVisitWriteParser: userVisitWriteParser{visitSQLParser: visitSQLParser{tokens: tokens}, literals: literals}}
		if _, err := bbsParsePredicate(p, nil); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("raw literal atom admitted an unimplemented operator", source, err)
		}
	}
}

func TestBBSPubLiteralEmptyAndLoneSurrogateAdmission(t *testing.T) {
	for _, raw := range []legacy.Text{{}, {0xD800}, {0xDBFF}, {0xDC00}, {0xDFFF}} {
		literal, err := newBBSPubLiteral(raw)
		if err != nil || literal == nil {
			t.Fatal("non-null raw literal was rejected", raw, err)
		}
		wantSQL, wantWire := legacy.Text{}, []byte{}
		if len(raw) != 0 {
			wantSQL, wantWire = legacy.Text{'?'}, []byte{'?'}
		}
		if literal.rawValue() == nil || literal.sqlValue() == nil || literal.wireValue() == nil || !slices.Equal(literal.rawValue(), raw) || !slices.Equal(literal.sqlValue(), wantSQL) || !slices.Equal(literal.wireValue(), wantWire) {
			t.Fatal("empty/null or raw surrogate/non-N fallback boundary changed", raw, literal.rawValue(), literal.sqlValue(), literal.wireValue())
		}
		root, _ := bbsPubTestParse(t, bbsPubTestQuoted(raw))
		if root.pubLiteral == nil || root.pubLiteral.rawValue() == nil || !slices.Equal(root.pubLiteral.rawValue(), raw) || !slices.Equal(root.pubLiteral.sqlValue(), wantSQL) || !slices.Equal(root.pubLiteral.wireValue(), wantWire) {
			t.Fatal("SQL token admission replaced the raw UTF-16 literal", raw)
		}
	}
	if literal, err := newBBSPubLiteral(nil); literal != nil || !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": null pub SQL literal") {
		t.Fatal("null raw literal became the non-null empty SQL string", literal, err)
	}
}

func TestBBSPubLiteralThreeQueryBoundariesRemainPendingWithoutSQL(t *testing.T) {
	for _, tc := range []struct {
		name, source string
	}{
		{"and", "userid=1000 and book_pub=' +001 \t\x00'"},
		{"pub-first", "book_pub='001' and userid=1000"},
		{"parenthesized", "userid=1000 and (book_pub='001')"},
		{"nested-and", "(userid=1000 and (id=7 and book_pub='001'))"},
		{"empty-raw", "userid=1000 and (book_pub='')"},
		{"quoted-and", "userid=1000 and (book_pub='2AND''x')"},
		{"lone-surrogate", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			where := legacy.TextFromString(tc.source)
			if tc.name == "lone-surrogate" {
				where = append(legacy.TextFromString("userid=1000 and ("), bbsPubTestQuoted(legacy.Text{0xD800})...)
				where = append(where, ')')
			}
			countSource := append(legacy.TextFromString("select count(id) from wap_bbs where "), where...)
			topSource := append(legacy.TextFromString("select "+wapBBSListTopColumns+" from wap_bbs where "), where...)
			topSource = append(topSource, legacy.TextFromString(" order by book_top desc")...)
			pageInput := bbsSearchFalseTestPage("")
			pageInput.Where = where
			checkPending := func(stage string, err error) {
				t.Helper()
				if !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": "+stage) {
					t.Fatal("raw pub pending stage changed", stage, err)
				}
			}
			countPlan, err := planWAPBBSListCount(countSource)
			checkPending("SQL80 pub sequence comparator", err)
			if countPlan.query != "SELECT COUNT(`id`) FROM `wap_bbs`" || countPlan.args != nil || countPlan.dateClock {
				t.Fatal("failed Count published a partial predicate or bindings", countPlan)
			}
			topPlan, err := planWAPBBSListTop(topSource)
			checkPending("SQL80 pub sequence comparator", err)
			if !reflect.DeepEqual(topPlan, wapBBSListPlan{}) {
				t.Fatal("failed Top published an executable plan", topPlan)
			}
			pagePlan, err := planWAPBBSListPage(pageInput)
			checkPending("complete forum predicate", err)
			if !reflect.DeepEqual(pagePlan, wapBBSListPlan{view: true}) {
				t.Fatal("failed Page published an executable plan", pagePlan)
			}
			// This explicit missing-resource baseline must not inherit public
			// lazy activation, which is covered by the public transport tests.
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			mock.ExpectClose()
			t.Cleanup(func() {
				if err := db.Close(); err != nil {
					t.Error(err)
				}
				if err := mock.ExpectationsWereMet(); err != nil {
					t.Error(err)
				}
			})
			provider := &WAPBLLConnection{CommandDB: db}
			count, err := provider.queryWAPBBSListCountWithPub(context.Background(), countSource, nil)
			checkPending("SQL80 pub sequence comparator", err)
			if count != 0 {
				t.Fatal("pending Count returned a result", count)
			}
			top, err := provider.queryWAPBBSListTopWithPub(context.Background(), topSource, nil)
			checkPending("SQL80 pub sequence comparator", err)
			if top != nil {
				t.Fatal("pending Top returned a dataset")
			}
			page, err := provider.queryWAPBBSListPageWithPub(context.Background(), pageInput, nil)
			checkPending("complete forum predicate", err)
			if page != nil || db.Stats().InUse != 0 {
				t.Fatal("pending Page returned a dataset or retained a native connection", db.Stats())
			}
		})
	}
}

func TestBBSPubLiteralAdmissionRetainsEarlierFailureOrder(t *testing.T) {
	where := "userid=1000 and (book_pub='001')"
	countSource := legacy.TextFromString("select count(id) from wap_bbs where " + where)
	var missing *WAPBLLConnection
	if _, err := missing.QueryWAPBBSListCount(context.Background(), countSource); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": saved forum DAL provider") {
		t.Fatal("raw Count admission preceded original Open", err)
	}
	if _, err := missing.QueryWAPBBSListTop(context.Background(), legacy.TextFromString("select "+wapBBSListTopColumns+" from wap_bbs where "+where+" order by book_top desc")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": saved forum DAL provider") {
		t.Fatal("raw Top admission preceded original Open", err)
	}
	pageInput := bbsSearchFalseTestPage(where)
	pageInput.TotalCount = math.MaxInt32 + 1
	if _, err := missing.QueryWAPBBSListPage(context.Background(), pageInput); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": saved forum DAL provider") {
		t.Fatal("raw Page admission or parameter conversion preceded original Open", err)
	}
	var parameter *WAPBBSListParameterError
	if _, err := planWAPBBSListPage(pageInput); !errors.As(err, &parameter) || parameter.Parameter != "@TotalCount" || !errors.Is(err, legacy.ErrCLROverflow) {
		t.Fatal("raw pub comparator preceded Page parameter coercion", err)
	}
	pageInput = bbsSearchFalseTestPage(where)
	pageInput.TotalCount, pageInput.PageSize, pageInput.PageIndex = 1, math.MaxInt32, 2
	var native *WAPBBSListSQLError
	if _, err := planWAPBBSListPage(pageInput); !errors.As(err, &native) || native.Number != 8115 {
		t.Fatal("raw pub comparator preceded checked Page arithmetic", err)
	}
	pageInput = bbsSearchFalseTestPage(where)
	pageInput.Fields = legacy.TextFromString("book_pub,hangbiaoshi")
	if _, err := planWAPBBSListPage(pageInput); !errors.As(err, &native) || native.Number != 207 {
		t.Fatal("raw pub comparator preceded missing derived order column", err)
	}
	pageInput = bbsSearchFalseTestPage(where + strings.Repeat(" ", 1001))
	if _, err := planWAPBBSListPage(pageInput); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": procedure varchar truncation") {
		t.Fatal("raw pub comparator preceded Page formal-width boundary", err)
	}
	if _, err := planWAPBBSListCount(legacy.TextFromString("select count(id) from wap_bbs where userid=1000 and (book_pub='001'")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": predicate parentheses") {
		t.Fatal("raw pub renderer preceded complete Count AST parsing", err)
	}
	if _, err := planWAPBBSListTop(legacy.TextFromString("select " + wapBBSListTopColumns + " from wap_bbs where userid=1000 and (book_pub='001' order by book_top desc")); !errors.Is(err, ErrWAPBBSListStoragePending) || !strings.HasSuffix(err.Error(), ": predicate parentheses") {
		t.Fatal("raw pub renderer preceded complete Top AST parsing", err)
	}
}

func TestBBSPubScalarFactsUseEntirePinnedOriginalBits(t *testing.T) {
	facts, err := loadBBSPubScalarFacts()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := loadBBSPubScalarFacts(); err != nil || again != facts {
		t.Fatal("scalar facts immutable owner was replaced", err)
	}
	literals := []legacy.Text{{'+'}, {'-'}, {'0'}, {'1'}, {'2'}, {'3'}, {'4'}, {'5'}, {'6'}, {'7'}, {'8'}, {'9'}, {' '}, {'\t'}, {'\n'}, {'\v'}, {'\f'}, {'\r'}, {}}
	for unit := 0; unit < 65536; unit++ {
		bits := binary.LittleEndian.Uint32(bbsPubScalarEvidence[unit*4:])
		fact := facts.at(uint16(unit))
		prefix, infix, suffix := fact.contexts12()
		if prefix != (bits&1 != 0) || infix != (bits&2 != 0) || suffix != (bits&4 != 0) {
			t.Fatal("scalar original context bits differ", unit)
		}
		for i, literal := range literals {
			equal, known := fact.singleEqual(literal)
			if !known || equal != (bits&(uint32(1)<<uint(i+3)) != 0) {
				t.Fatal("scalar original single-literal bit differs", unit, i)
			}
		}
		for _, unproved := range []legacy.Text{nil, {0}, {'1', '2'}, {0xD83D, 0xDE00}} {
			if equal, known := fact.singleEqual(unproved); equal || known {
				t.Fatal("scalar facts inferred an unobserved literal or pair", unit, unproved)
			}
		}
	}
	if p, i, s := facts.at(0x0E4C).contexts12(); p || !i || !s {
		t.Fatal("Thai context-dependent evidence was flattened")
	}
	for _, corrupt := range [][]byte{nil, bbsPubScalarEvidence[:len(bbsPubScalarEvidence)-1], slices.Clone(bbsPubScalarEvidence)} {
		if len(corrupt) == len(bbsPubScalarEvidence) {
			corrupt[0] ^= 1
		}
		if _, err := newBBSPubScalarFacts(corrupt); !errors.Is(err, ErrWAPBBSListStoragePending) {
			t.Fatal("scalar fact loader accepted missing/altered original evidence", err)
		}
	}
}
