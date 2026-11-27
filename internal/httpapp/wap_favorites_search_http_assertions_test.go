package httpapp

import (
	"fmt"
	"io"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/net/html"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/render"
)

func favoritesSearchHTTPIDs(t *testing.T, body string) []int64 {
	t.Helper()
	ids, err := favoritesSearchHTTPIDsCheck(body)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

func favoritesSearchHTTPIDsCheck(body string) ([]int64, error) {
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	rows := []*html.Node{}
	counts := map[*html.Node]int{}
	var visit func(*html.Node, *html.Node) error
	visit = func(n, row *html.Node) error {
		if n.Type == html.ElementNode && n.Data == "div" && favoritesSearchHTTPHasClass(n, "line1", "line2") {
			if row != nil {
				return fmt.Errorf("nested favorites rows")
			}
			row = n
			rows = append(rows, row)
		}
		if n.Type == html.ElementNode && n.Data == "a" {
			href := favoritesHTTPNativeAttr(n, "href")
			u, parseErr := url.Parse(href)
			if parseErr != nil {
				if strings.Contains(strings.ToLower(href), "favlist_change.aspx") {
					return fmt.Errorf("invalid transfer URL: %w", parseErr)
				}
			} else if strings.EqualFold(path.Base(u.Path), "favlist_change.aspx") {
				if row == nil {
					return fmt.Errorf("transfer link outside favorites row")
				}
				q, err := url.ParseQuery(u.RawQuery)
				if err != nil {
					return fmt.Errorf("invalid transfer query: %w", err)
				}
				if len(q["id"]) != 1 || len(q["action"]) != 1 || q.Get("action") != "del" {
					return fmt.Errorf("transfer link lacks one original action/id")
				}
				text := q.Get("id")
				if text == "" || strings.IndexFunc(text, func(r rune) bool { return r < '0' || r > '9' }) >= 0 {
					return fmt.Errorf("transfer id is not a positive decimal integer")
				}
				id, err := strconv.ParseInt(text, 10, 64)
				if err != nil || id <= 0 {
					return fmt.Errorf("transfer id is outside positive int64")
				}
				counts[row]++
				if counts[row] != 1 {
					return fmt.Errorf("favorites row has more than one transfer link")
				}
				ids = append(ids, id)
			}
		}
		for child := n.FirstChild; child != nil; child = child.NextSibling {
			if err := visit(child, row); err != nil {
				return err
			}
		}
		return nil
	}
	if err := visit(doc, nil); err != nil {
		return nil, err
	}
	for _, row := range rows {
		if counts[row] != 1 {
			return nil, fmt.Errorf("favorites row has no transfer link")
		}
	}
	return ids, nil
}

func favoritesSearchHTTPHasClass(n *html.Node, names ...string) bool {
	for _, class := range strings.Fields(favoritesHTTPNativeAttr(n, "class")) {
		if slices.Contains(names, class) {
			return true
		}
	}
	return false
}

func favoritesSearchHTTPNativeError(t *testing.T, body, caseID, connectionID string) {
	t.Helper()
	if err := favoritesSearchHTTPNativeErrorCheck(body, caseID, connectionID, favoritesSQLCallerHTTPCases(t)); err != nil {
		t.Fatal(err)
	}
}

var favoritesSearchHTTPConnectionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

// The shared seed's Version[11] is "0"; reference tail composition preserves it
// as GlobalDown. Match that observed HTML profile, not an arbitrary footer.
const favoritesSearchHTTPFixtureDown = "0\n</body>\n</html>\r\n\r\n\r\n"

func favoritesSearchHTTPNativeErrorCheck(body, caseID, connectionID string, cases []favoritesSQLCallerHTTPCase) error {
	var capture *favoritesSQLCallerHTTPCase
	for i := range cases {
		if cases[i].ID == caseID {
			if capture != nil {
				return fmt.Errorf("duplicate SQL caller case %q", caseID)
			}
			capture = &cases[i]
		}
	}
	if capture == nil {
		return fmt.Errorf("unknown SQL caller case %q", caseID)
	}
	if !favoritesSearchHTTPConnectionID.MatchString(connectionID) {
		return fmt.Errorf("connection identity is not canonical lowercase v4")
	}
	// Preserve every captured UTF16 unit; only the one observed ID is dynamic.
	copy := slices.Clone(capture.ERROR)
	original := copy.String()
	if strings.Count(original, capture.ClientConnectionID) != 1 || capture.ClientConnectionID == "" {
		return fmt.Errorf("captured ERROR does not contain exactly one original identity")
	}
	expected := strings.Replace(original, capture.ClientConnectionID, connectionID, 1)
	if strings.Count(body, expected) != 1 {
		return fmt.Errorf("body lacks exactly one complete raw captured SQL ERROR")
	}
	errorStart := strings.Index(body, expected)
	errorEnd := errorStart + len(expected)
	if body[errorEnd:] != favoritesSearchHTTPFixtureDown {
		return fmt.Errorf("raw ERROR is not immediately before the qualified fixture HTML Down")
	}
	top, lower := capture.After.LinkTOP.String(), capture.After.LinkURL.String()
	if top == "" || lower == "" || strings.Count(body[:errorStart], top) != 1 || strings.Count(body[:errorStart], lower) != 1 {
		return fmt.Errorf("body does not retain both original ver2 pagers")
	}
	topAt, lowerAt := strings.Index(body, top), strings.Index(body, lower)
	if topAt+len(top) > lowerAt {
		return fmt.Errorf("original TOP and lower pager order changed")
	}
	linkStart, linkEnd, err := favoritesSearchHTTPMylinkOffsets(body[:errorStart])
	if err != nil {
		return err
	}
	if lowerAt+len(lower) > linkStart || strings.TrimSpace(body[linkEnd:errorStart]) != "" {
		return fmt.Errorf("raw ERROR must follow the complete mylink body, not be inside it")
	}
	return nil
}

func favoritesSearchHTTPMylinkOffsets(prefix string) (int, int, error) {
	z := html.NewTokenizer(strings.NewReader(prefix))
	offset, depth, linkDepth, matches := 0, 0, -1, 0
	start, end := -1, -1
	for {
		kind := z.Next()
		tokenStart := offset
		offset += len(z.Raw())
		if kind == html.ErrorToken {
			if z.Err() != io.EOF {
				return 0, 0, z.Err()
			}
			break
		}
		token := z.Token()
		if kind == html.StartTagToken && token.Data == "div" {
			depth++
			n := &html.Node{Attr: token.Attr}
			if favoritesSearchHTTPHasClass(n, "mylink") {
				matches++
				if matches != 1 {
					return 0, 0, fmt.Errorf("more than one mylink body")
				}
				start, linkDepth = tokenStart, depth
			}
		}
		if kind == html.EndTagToken && token.Data == "div" {
			if depth == linkDepth {
				end = offset
			}
			depth--
			if depth < 0 {
				return 0, 0, fmt.Errorf("unbalanced body div")
			}
		}
	}
	if matches != 1 || start < 0 || end < start {
		return 0, 0, fmt.Errorf("missing complete mylink body before raw ERROR")
	}
	return start, end, nil
}

func TestFavoritesSearchHTTPIDs(t *testing.T) {
	const first = `<div class="line1"><a href="http://127.0.0.1:8080/bbs/favlist_change.aspx?action=del&amp;id=17">transfer</a><a href="bbs/favlist_del.aspx?action=del&amp;id=17">delete</a></div>`
	const second = `<div class="line2"><span><a href="bbs/favlist_change.aspx?action=del&amp;id=5">transfer</a></span></div>`
	for _, tc := range []struct {
		name, body string
		ids        []int64
	}{
		{"DOM-order-not-ID-sort", first + second, []int64{17, 5}},
		{"reversed-DOM-order", second + first, []int64{5, 17}},
		{"empty-nil-list-tip", `<div class="tip">no records</div>`, []int64{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := favoritesSearchHTTPIDs(t, tc.body); !slices.Equal(got, tc.ids) {
				t.Fatal("transfer IDs or DOM order changed", got, tc.ids)
			}
		})
	}
	for name, body := range map[string]string{
		"missing-id":         strings.Replace(first, "&amp;id=17", "", 1),
		"zero-id":            strings.Replace(first, "id=17", "id=0", 1),
		"negative-id":        strings.Replace(first, "id=17", "id=-1", 1),
		"overflow-id":        strings.Replace(first, "id=17", "id=9223372036854775808", 1),
		"duplicate-id-field": strings.Replace(first, "id=17", "id=17&amp;id=18", 1),
		"invalid-query":      strings.Replace(first, "id=17", "id=%ZZ", 1),
		"wrong-action":       strings.Replace(first, "action=del", "action=godel", 1),
		"two-transfer-links": strings.Replace(first, "favlist_del.aspx", "favlist_change.aspx", 1),
		"no-transfer-link":   strings.Replace(first, "favlist_change.aspx", "favlist_del.aspx", 1),
		"outside-row":        `<a href="bbs/favlist_change.aspx?action=del&amp;id=17">transfer</a>`,
	} {
		t.Run(name, func(t *testing.T) {
			if ids, err := favoritesSearchHTTPIDsCheck(body); err == nil {
				t.Fatal("malformed transfer rows accepted", ids)
			}
		})
	}
}

// Render actual FavList body/order with controlled Top and real fixture Down;
// the expected diagnostic and pagers come only from the saved native fixture.
func favoritesSearchHTTPAssertionBody(t *testing.T, c favoritesSQLCallerHTTPCase, connectionID string) (string, string) {
	t.Helper()
	x := legacy.TextFromString
	expected := strings.Replace(c.ERROR.String(), c.ClientConnectionID, connectionID, 1)
	s := auth.NewWAPFavoritesListState(x("saved"))
	s.SiteID, s.UserID, s.ClassID, s.SID = x("1000"), x("42"), x("0"), x("")
	s.HTTPStart, s.Ver, s.Lang, s.BackURL = x("http://127.0.0.1:8080/"), x("2"), x("1"), x("myfile.aspx?siteid=1000")
	s.Key, s.FavoriteTypeID, s.ERROR = slices.Clone(c.Key), slices.Clone(c.After.FavoriteTypeID), x(expected)
	s.LinkTOP, s.LinkURL = slices.Clone(c.After.LinkTOP), slices.Clone(c.After.LinkURL)
	s.Total, s.PageSize, s.CurrentPage, s.Index = c.After.Total, c.After.PageSize, c.After.CurrentPage, c.After.Index
	s.WML.Ver, s.WML.GlobalDown, s.WML.Site = x("2"), x("0"), nil
	var body strings.Builder
	downConversions := 0
	ended, err := render.RenderWAPFavoritesList(s, render.WAPFavoritesListRenderSteps{
		WAPBookLockRenderSteps: render.WAPBookLockRenderSteps{
			Top: func(legacy.Text, *auth.WAPWMLContext) (legacy.Text, error) { return x("<html><body>"), nil },
			Down: func(w *auth.WAPWMLContext) (legacy.Text, error) {
				b, err := auth.ShowWAPReferenceDown(w, auth.WAPReferenceChromeSteps{
					ToWML: func(v legacy.Text, actual *auth.WAPWMLContext) (legacy.Text, error) {
						if actual != s.WML || v.String() != "0" {
							return nil, fmt.Errorf("unexpected fixture Down conversion")
						}
						downConversions++
						return slices.Clone(v), nil
					},
				})
				if err != nil {
					return nil, err
				}
				return b.Text, nil
			},
			WEB:   func(legacy.Text) (legacy.Text, error) { return x(""), nil },
			Write: func(v legacy.Text) error { _, err := body.WriteString(v.String()); return err },
		},
		URLEncode: favoritesURLEncode,
		GetVS:     func(*auth.WAPWMLContext) (legacy.Text, error) { return x(""), nil },
	})
	if err != nil || ended {
		t.Fatal("controlled actual FavList render failed", ended, err)
	}
	if downConversions != 1 {
		t.Fatal("fixture GlobalDown must be converted exactly once", downConversions)
	}
	return body.String(), expected
}

func TestFavoritesSearchHTTPNativeErrorGolden(t *testing.T) {
	const id = "12345678-1234-4234-8234-123456789abc"
	for _, c := range favoritesSQLCallerHTTPCases(t) {
		t.Run(c.ID, func(t *testing.T) {
			before := slices.Clone(c.ERROR)
			body, expected := favoritesSearchHTTPAssertionBody(t, c, id)
			favoritesSearchHTTPNativeError(t, body, c.ID, id)
			if strings.Count(expected, id) != 1 || strings.Contains(expected, c.ClientConnectionID) || !slices.Equal(c.ERROR, before) {
				t.Fatal("native ERROR was mutated or original identity replacement changed")
			}
		})
	}
}

func TestFavoritesSearchHTTPNativeErrorRejectsInvalidBody(t *testing.T) {
	const id = "12345678-1234-4234-8234-123456789abc"
	cases := favoritesSQLCallerHTTPCases(t)
	c := cases[0]
	body, expected := favoritesSearchHTTPAssertionBody(t, c, id)
	for _, tc := range []struct{ name, body, caseID, id string }{
		{"unknown-case", body, "missing", id},
		{"missing-identity", body, c.ID, ""},
		{"uppercase-identity", body, c.ID, strings.ToUpper(id)},
		{"wrong-version", body, c.ID, strings.Replace(id, "4234", "1234", 1)},
		{"wrong-variant", body, c.ID, strings.Replace(id, "8234", "0234", 1)},
		{"missing-error", strings.Replace(body, expected, "", 1), c.ID, id},
		{"normalized-newlines", strings.Replace(body, expected, strings.ReplaceAll(expected, "\r\n", "\n"), 1), c.ID, id},
		{"escaped-error", strings.Replace(body, expected, strings.ReplaceAll(expected, "&", "&amp;"), 1), c.ID, id},
		{"missing-TOP", strings.Replace(body, c.After.LinkTOP.String(), "", 1), c.ID, id},
		{"missing-bottom", strings.Replace(body, c.After.LinkURL.String(), "", 1), c.ID, id},
		{"inside-mylink", strings.Replace(body, "</div>"+expected, expected+"</div>", 1), c.ID, id},
		{"after-Down", strings.Replace(strings.Replace(body, expected, "", 1), favoritesSearchHTTPFixtureDown, favoritesSearchHTTPFixtureDown+expected, 1), c.ID, id},
		{"missing-fixture-Down", strings.Replace(body, favoritesSearchHTTPFixtureDown, strings.TrimPrefix(favoritesSearchHTTPFixtureDown, "0"), 1), c.ID, id},
		{"duplicate-fixture-Down", strings.Replace(body, favoritesSearchHTTPFixtureDown, "0"+favoritesSearchHTTPFixtureDown, 1), c.ID, id},
		{"invented-Down", strings.Replace(body, favoritesSearchHTTPFixtureDown, "<down/>", 1), c.ID, id},
		{"duplicate-error", body + expected, c.ID, id},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := favoritesSearchHTTPNativeErrorCheck(tc.body, tc.caseID, tc.id, cases); err == nil {
				t.Fatal("invalid raw native ERROR/body profile accepted")
			}
		})
	}
}
