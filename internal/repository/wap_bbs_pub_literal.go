package repository

import (
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

// The parsed number selected Search's branch; it is not the SQL literal.
// Keep both the original UTF-16 and its non-N CP936 wire value unchanged.
type bbsPubLiteral struct {
	raw   legacy.Text
	nonN  legacy.Text
	bytes []byte
}

func newBBSPubLiteral(raw legacy.Text) (*bbsPubLiteral, error) {
	if raw == nil {
		return nil, bbsListPending("null pub SQL literal")
	}
	wire, err := legacy.EncodeSQLVarCharCP936(raw)
	if err != nil {
		return nil, bbsListPending("pub non-N literal wire")
	}
	value, err := legacy.DecodeBytes(wire, "cp936")
	if err != nil {
		return nil, bbsListPending("pub non-N literal decoding")
	}
	return &bbsPubLiteral{raw: append(legacy.Text{}, raw...), nonN: value, bytes: wire}, nil
}

func (l *bbsPubLiteral) rawValue() legacy.Text { return append(legacy.Text{}, l.raw...) }
func (l *bbsPubLiteral) sqlValue() legacy.Text { return append(legacy.Text{}, l.nonN...) }
func (l *bbsPubLiteral) wireValue() []byte     { return append([]byte{}, l.bytes...) }

func bbsPredicateReadAtom(p *bbsListPredicateParser) (*bbsPredicateNode, error) {
	if p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "identifier" && p.tokens[p.pos].kind != "quoted" || !strings.EqualFold(p.tokens[p.pos].text, "book_pub") {
		return bbsPredicatePlainAtom(p)
	}
	p.pos++
	if !p.take("=") || p.pos >= len(p.tokens) || p.tokens[p.pos].kind != "string" {
		return nil, bbsListPending("pub literal equality shape")
	}
	index, err := strconv.Atoi(p.tokens[p.pos].text)
	if err != nil || index < 0 || index >= len(p.literals) {
		return nil, bbsListPending("pub literal token identity")
	}
	p.pos++
	literal, err := newBBSPubLiteral(p.literals[index])
	if err != nil {
		return nil, err
	}
	return &bbsPredicateNode{kind: bbsPredicateLeaf, pub: true, pubLiteral: literal}, nil
}
