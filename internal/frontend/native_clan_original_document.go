package frontend

import (
	"bytes"
	"errors"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const ClanOriginalBodyStart = "<!--native-clan-original-body-start-->"
const ClanOriginalBodyEnd = "<!--native-clan-original-body-end-->"

// The complete actual source shell is retained, not substituted by the
// generic native head/header/main/footer wrapper. Markers are invisible Go
// ownership metadata around the actual body before its one source conversion.
type ClanOriginalTerminalDocument struct {
	Source, Prefix, Body, Suffix string
}

func CloneClanOriginalTerminalDocument(d *ClanOriginalTerminalDocument) *ClanOriginalTerminalDocument {
	if d == nil {
		return nil
	}
	copy := *d
	return &copy
}

func clanOriginalProgram(source string) (*ClanOriginalTerminalDocument, error) {
	if source == "" || len(source) > maxLayoutSource || strings.Contains(source, "\x00") {
		return nil, errors.New("clan original full shell is missing/oversized")
	}
	root, err := html.Parse(strings.NewReader(source))
	if err != nil {
		return nil, err
	}
	var start, end *html.Node
	starts, ends := 0, 0
	var walk func(*html.Node)
	walk = func(n *html.Node) {
		if n.Type == html.CommentNode {
			switch n.Data {
			case "native-clan-original-body-start":
				start = n
				starts++
			case "native-clan-original-body-end":
				end = n
				ends++
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(root)
	if starts != 1 || ends != 1 || start.Parent == nil || start.Parent != end.Parent {
		return nil, errors.New("clan original actual body boundary is absent/repeated/moved")
	}
	var body bytes.Buffer
	found := false
	for n := start.NextSibling; n != nil; n = n.NextSibling {
		if n == end {
			found = true
			break
		}
		if err = html.Render(&body, n); err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, errors.New("clan original actual body end precedes its start")
	}
	var normalized bytes.Buffer
	if err = html.Render(&normalized, root); err != nil {
		return nil, err
	}
	full := normalized.String()
	before, after, ok := strings.Cut(full, ClanOriginalBodyStart)
	if !ok {
		return nil, errors.New("clan original source marker was lost")
	}
	_, suffix, ok := strings.Cut(after, ClanOriginalBodyEnd)
	if !ok {
		return nil, errors.New("clan original source end was lost")
	}
	return &ClanOriginalTerminalDocument{Source: full, Prefix: before + ClanOriginalBodyStart, Body: body.String(), Suffix: ClanOriginalBodyEnd + suffix}, nil
}

// Expectation is independently prepared from the real source result before
// actual migration/Claim. It is not learned from actual frontend output.
func PrepareClanOriginalTerminalExpectation(v ClanTerminalView, source, refresh string) (*ClanTerminalDocument, error) {
	program, err := clanOriginalProgram(source)
	if err != nil {
		return nil, err
	}
	d := &ClanTerminalDocument{Template: program.Source, Values: map[string]string{"terminalKind": string(v.Kind)}, Lists: map[string][]HomepageItem{}, RefreshContent: refresh, Original: program}
	if err = validateClanOriginalTerminalDocument(d); err != nil {
		return nil, err
	}
	if err = validateClanOriginalBody(v, program.Body); err != nil {
		return nil, err
	}
	return d, nil
}

// Migrate separately from expectation using the complete actual source shell.
// The frontend body is independently produced from the typed source view;
// original source head, chrome, scripts, styles and outer containers survive.
func MigrateClanOriginalTerminalDocument(v ClanTerminalView, source, refresh string) (*ClanTerminalDocument, error) {
	program, err := clanOriginalProgram(source)
	if err != nil {
		return nil, err
	}
	d := &ClanTerminalDocument{Template: program.Source, Values: map[string]string{"terminalKind": string(v.Kind)}, Lists: map[string][]HomepageItem{}, RefreshContent: refresh, Original: program}
	if err = validateClanOriginalTerminalDocument(d); err != nil {
		return nil, err
	}
	if _, _, err = renderClanOriginalTerminalDocument(v, d); err != nil {
		return nil, err
	}
	return d, nil
}

func validateClanOriginalTerminalDocument(d *ClanTerminalDocument) error {
	if d == nil || d.Original == nil || d.Template == "" || d.Original.Source != d.Template {
		return errors.New("clan original source document is unconfirmed")
	}
	program, err := clanOriginalProgram(d.Original.Source)
	if err != nil {
		return err
	}
	if *program != *d.Original {
		return errors.New("clan original source program was changed")
	}
	if err = clanTerminalRefresh(d.RefreshContent); err != nil {
		return err
	}
	if err = inspectClanTerminalSource(d.Original.Source); err != nil {
		return err
	}
	if d.Values == nil || len(d.Values) != 1 || d.Values["terminalKind"] == "" || len(d.Lists) != 0 {
		return errors.New("clan original shell introduced detached template values/lists")
	}
	return nil
}

func clanOriginalBodyNormalized(source string) (string, error) {
	nodes, err := html.ParseFragment(strings.NewReader(source), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	for _, n := range nodes {
		if err = html.Render(&out, n); err != nil {
			return "", err
		}
	}
	return out.String(), nil
}

func validateClanOriginalBody(v ClanTerminalView, sourceBody string) error {
	if v.SourceVersion == "1" {
		return errors.New("clan original WML needs its native compact control codec")
	}
	want, err := clanTerminalBody(v)
	if err != nil {
		return err
	}
	want, err = clanOriginalBodyNormalized(want)
	if err != nil {
		return err
	}
	got, err := clanOriginalBodyNormalized(sourceBody)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("clan original source body differs from independently prepared exact message/form/IP/home controls")
	}
	return nil
}

func renderClanOriginalSourceExpectation(v ClanTerminalView, d *ClanTerminalDocument) ([]byte, pageLayout, error) {
	if err := validateClanOriginalTerminalDocument(d); err != nil {
		return nil, pageLayout{}, err
	}
	if err := validateClanOriginalBody(v, d.Original.Body); err != nil {
		return nil, pageLayout{}, err
	}
	if d.Values["terminalKind"] != string(v.Kind) {
		return nil, pageLayout{}, errors.New("clan original source terminal kind changed")
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return nil, pageLayout{}, err
	}
	return []byte(d.Original.Source), layout, nil
}

func renderClanOriginalTerminalDocument(v ClanTerminalView, d *ClanTerminalDocument) ([]byte, pageLayout, error) {
	if err := validateClanOriginalTerminalDocument(d); err != nil {
		return nil, pageLayout{}, err
	}
	if err := validateClanOriginalBody(v, d.Original.Body); err != nil {
		return nil, pageLayout{}, err
	}
	if d.Values["terminalKind"] != string(v.Kind) {
		return nil, pageLayout{}, errors.New("clan original actual terminal kind changed")
	}
	body, err := clanTerminalBody(v)
	if err != nil {
		return nil, pageLayout{}, err
	}
	body, err = clanOriginalBodyNormalized(body)
	if err != nil {
		return nil, pageLayout{}, err
	}
	layout, err := newPageLayout(v.PageContext, v.Title)
	if err != nil {
		return nil, pageLayout{}, err
	}
	return []byte(d.Original.Prefix + body + d.Original.Suffix), layout, nil
}

func validateClanOriginalExpected(value []byte, v ClanTerminalView, refresh string) error {
	d := v.Source.ExpectedDocument
	if err := validateClanOriginalTerminalDocument(d); err != nil {
		return err
	}
	if refresh != d.RefreshContent {
		return errors.New("clan original inherited timer changed")
	}
	program, err := clanOriginalProgram(string(value))
	if err != nil {
		return err
	}
	if *program != *d.Original {
		return errors.New("clan original expectation is not the real complete source shell")
	}
	return validateClanOriginalBody(v, program.Body)
}

func validateClanOriginalClaim(value, expected []byte, v ClanTerminalView, refresh string) error {
	if err := validateClanOriginalExpected(expected, v, refresh); err != nil {
		return err
	}
	got, err := clanOriginalProgram(string(value))
	if err != nil {
		return err
	}
	want, err := clanOriginalProgram(string(expected))
	if err != nil {
		return err
	}
	if *got != *want {
		return errors.New("clan actual complete original shell differs from pre-claim source expectation")
	}
	return nil
}
