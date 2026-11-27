package auth

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"kelin-go/internal/legacy"
)

func wapLinkViewLatestAuthFixture() (*WAPLinkViewState, WAPLinkViewSteps, *[]string) {
	x := legacy.TextFromString
	s := NewWAPLinkViewState(x("saved"))
	s.SiteID, s.UserID, s.IP, s.ClassID = x("1000"), x("42"), x("127.0.0.1"), x("8")
	parts := []string{"1", "0", "0", "1", "", "", "", "  <custom-down>  ", "", "", "", "1"}
	s.Class = &WAPClassModel{SmallImg: x(strings.Join(parts, "|")), Admin: x("")}
	s.WML = &WAPWMLContext{}
	events := []string{}
	oldFlag := x("snapshot,")
	p := WAPLinkViewSteps{
		RequestValue: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "request:"+key.String())
			switch key.String() {
			case "action":
				return x("class"), nil
			case "id":
				return x("73"), nil
			case "lpage":
				return x("4"), nil
			}
			return nil, nil
		},
		FormGet: func(key legacy.Text) (legacy.Text, error) {
			events = append(events, "form:"+key.String())
			return x("yes"), nil
		},
		IsNumeric: func(v legacy.Text) (bool, error) { events = append(events, "numeric:"+v.String()); return true, nil },
		Query:     func() (legacy.Text, error) { events = append(events, "query"); return x("action=class"), nil },
		Charge:    func(key, url, back legacy.Text) error { events = append(events, "charge:"+key.String()); return nil },
		ArrayPart: func(v legacy.Text, slot int64) (legacy.Text, error) {
			events = append(events, "slot:"+strconv.FormatInt(slot, 10))
			return WAPLinkListArrayPart(v, '|', int(slot))
		}, Trim: TrimWAPLinkListText, Lower: legacy.CLRLowerZhCN,
		NewLink: func(legacy.Text) (any, error) { events = append(events, "new-link"); return &struct{}{}, nil },
		Flag: func(site, user, ip legacy.Text) (legacy.Text, error) {
			events = append(events, "flag-read")
			return slicesCloneText(oldFlag), nil
		},
		IndexOf:   func(v, sub legacy.Text) (int, error) { return strings.Index(v.String(), sub.String()), nil },
		UpdateSQL: func(command legacy.Text) error { events = append(events, "sql:"+command.String()); return nil },
		GetModel: func(any, int64) (*WAPLinkModel, error) {
			events = append(events, "legacy-get-model")
			return &WAPLinkModel{ID: 73, ClassID: 8, Title: x("legacy"), Pub: x("https://site.test"), Content: x("old")}, nil
		},
		GetLatestModel: func(_ any, id int64) (*WAPLinkModel, error) {
			events = append(events, "latest-get-model:"+strconv.FormatInt(id, 10))
			return &WAPLinkModel{ID: id, ClassID: 8, Title: x("title"), Pub: x("https://site.test"), Content: x("desc→wx"), File: x("qr.png|"), Image: x("logo.png")}, nil
		},
		Int64Text: legacy.FormatCLRMembershipInt64ZhCN,
		NewAd:     func(legacy.Text) (any, error) { events = append(events, "new-ad"); return &struct{}{}, nil },
		AdModel: func(any, legacy.Text) (*WAPAdShowModel, error) {
			events = append(events, "ad-model")
			return &WAPAdShowModel{}, nil
		},
		Visit: func(v legacy.Text) error { events = append(events, "visit"); return nil },
		CharReplace: func(site, content legacy.Text) (legacy.Text, error) {
			events = append(events, "char-replace:"+site.String())
			return x("replaced"), nil
		},
		ExceptionString: func(err error) (legacy.Text, error) { return x("caught:" + err.Error()), nil },
		IsPending:       func(err error) bool { return errors.Is(err, ErrWAPLinkPending) },
	}
	return s, p, &events
}

func slicesCloneText(value legacy.Text) legacy.Text { return slices.Clone(value) }
func filterWAPLinkViewLatestEvents(events []string, prefix string) []string {
	var out []string
	for _, event := range events {
		if strings.HasPrefix(event, prefix) {
			out = append(out, event)
		}
	}
	return out
}
func indexWAPLinkViewLatest(events []string, want string) int { return slices.Index(events, want) }

func TestWAPLinkViewLatestUsesOneOldFlagSnapshotAndLatestProjection(t *testing.T) {
	s, p, recorded := wapLinkViewLatestAuthFixture()
	if err := LoadWAPLinkViewLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	events := *recorded
	wantWrites := []string{
		"sql:update wap_link set book_click=book_click+1 where id=73",
		"sql:update [fcount] set SubMoneyFlag='snapshot,LINK73,' where fip='127.0.0.1' and fuserid=1000 and userid=42",
		"sql:update wap_link set smalltype=smalltype+1 where id=73",
		"sql:update [fcount] set SubMoneyFlag='snapshot,LKVT73,' where fip='127.0.0.1' and fuserid=1000 and userid=42",
	}
	if !slices.Equal(filterWAPLinkViewLatestEvents(events, "sql:"), wantWrites) {
		t.Fatal("click/vote flags not based on same original snapshot", events)
	}
	if slices.Contains(events, "legacy-get-model") || !slices.Contains(events, "latest-get-model:73") || s.Book.File.String() != "qr.png|" || s.Book.Image.String() != "logo.png" || s.LatestBuju2.String() != "1" || s.DownLink.String() != "<custom-down>" {
		t.Fatal(s.Book, s.LatestBuju2, s.DownLink, events)
	}
	wantOrder := append([]string{"charge:LIN73", "slot:7", "slot:11", "flag-read"}, wantWrites...)
	wantOrder = append(wantOrder, "latest-get-model:73", "ad-model", "char-replace:1000", "visit")
	last := -1
	for _, want := range wantOrder {
		at := indexWAPLinkViewLatest(events, want)
		if at <= last {
			t.Fatal("latest branch reordered lifecycle/Visit", want, events)
		}
		last = at
	}
	if len(filterWAPLinkViewLatestEvents(events, "flag-read")) != 1 || s.Content.String() != "replaced" || s.Book.Content.String() != "desc→wx" {
		t.Fatal("flag snapshot or content replacement changed", events, s.Content, s.Book.Content)
	}
}

func TestWAPLinkViewLatestDoesNotFallbackWhenOwnerMissing(t *testing.T) {
	s, p, recorded := wapLinkViewLatestAuthFixture()
	p.GetLatestModel = nil
	if err := LoadWAPLinkViewLatestPage(s, p); !errors.Is(err, ErrWAPLinkPending) {
		t.Fatal(err)
	}
	events := *recorded
	if slices.Contains(events, "legacy-get-model") || s.Book.ID != 0 || s.LatestBuju2.String() != "1" {
		t.Fatal("missing latest owner fell back", s.Book, events)
	}
}

func TestWAPLinkViewLegacyPageDoesNotReadLatestSlotOrProjection(t *testing.T) {
	s, p, recorded := wapLinkViewLatestAuthFixture()
	p.GetLatestModel = func(any, int64) (*WAPLinkModel, error) {
		t.Fatal("legacy view reached latest projection")
		return nil, nil
	}
	if err := LoadWAPLinkViewPage(s, p); err != nil {
		t.Fatal(err)
	}
	events := *recorded
	if !slices.Contains(events, "legacy-get-model") || slices.Contains(events, "slot:11") || slices.Contains(events, "char-replace:1000") || s.LatestBuju2 != nil {
		t.Fatal("legacy opt-out changed", events, s.LatestBuju2)
	}
}

func TestWAPLinkViewLatestEmptyLayoutAndPageFollowSource(t *testing.T) {
	s, p, _ := wapLinkViewLatestAuthFixture()
	s.Class.SmallImg = legacy.TextFromString("1|||||||||||")
	request := p.RequestValue
	p.RequestValue = func(key legacy.Text) (legacy.Text, error) {
		if key.String() == "lpage" {
			return legacy.Text{}, nil
		}
		return request(key)
	}
	if err := LoadWAPLinkViewLatestPage(s, p); err != nil {
		t.Fatal(err)
	}
	if s.LatestBuju2Raw == nil || len(s.LatestBuju2Raw) != 0 || s.LatestBuju2.String() != "0" || s.LPage.String() != "1" {
		t.Fatal(s.LatestBuju2Raw, s.LatestBuju2, s.LPage)
	}
}

func TestWAPLinkViewLatestRedirectBranchesTerminateBeforeVisit(t *testing.T) {
	terminal := errors.New("redirect terminal")
	for _, show := range []string{"0", "2"} {
		t.Run(show, func(t *testing.T) {
			s, p, recorded := wapLinkViewLatestAuthFixture()
			s.Class.SmallImg[0] = uint16(show[0])
			s.LinkPaths.Go = "/link/g.html"
			p.GetLatestModel = func(any, int64) (*WAPLinkModel, error) {
				return &WAPLinkModel{ID: 73, ClassID: 8, Title: legacy.TextFromString("title"), Pub: legacy.TextFromString("https://site.test?a=1&amp;b=2"), Content: legacy.TextFromString("body")}, nil
			}
			var target string
			p.Redirect = func(value legacy.Text) error { target = value.String(); return terminal }
			p.IsTerminal = func(err error) bool { return errors.Is(err, terminal) }
			if err := LoadWAPLinkViewLatestPage(s, p); !errors.Is(err, terminal) {
				t.Fatal(err)
			}
			want := "https://site.test?a=1&b=2"
			if show == "0" {
				want = "/link/g.html?siteid=1000&url=" + want
			}
			if target != want || slices.Contains(*recorded, "visit") || !slices.Contains(*recorded, "char-replace:1000") {
				t.Fatal(target, *recorded)
			}
		})
	}
}

func TestWAPLinkViewLatestChargeAndSlotFailuresPrecedeCaughtBusiness(t *testing.T) {
	failure := errors.New("outside catch")
	for _, stage := range []string{"charge", "slot11"} {
		t.Run(stage, func(t *testing.T) {
			s, p, recorded := wapLinkViewLatestAuthFixture()
			if stage == "charge" {
				p.Charge = func(_, _, _ legacy.Text) error { return failure }
			} else {
				part := p.ArrayPart
				p.ArrayPart = func(value legacy.Text, slot int64) (legacy.Text, error) {
					if slot == 11 {
						return nil, failure
					}
					return part(value, slot)
				}
			}
			if err := LoadWAPLinkViewLatestPage(s, p); !errors.Is(err, failure) || slices.Contains(*recorded, "flag-read") || s.ERROR.String() != "" {
				t.Fatal(err, *recorded, s.ERROR)
			}
		})
	}
}

func TestWAPLinkViewLatestURLUsesHttpSubstringAndPendingReplacement(t *testing.T) {
	for _, pub := range []string{"https://site.test", "prefixHTTPvalue", "site.test"} {
		t.Run(pub, func(t *testing.T) {
			s, p, _ := wapLinkViewLatestAuthFixture()
			p.GetLatestModel = func(any, int64) (*WAPLinkModel, error) {
				return &WAPLinkModel{ID: 73, ClassID: 8, Title: legacy.TextFromString("title"), Pub: legacy.TextFromString(pub), Content: legacy.TextFromString("body")}, nil
			}
			if err := LoadWAPLinkViewLatestPage(s, p); err != nil {
				t.Fatal(err)
			}
			want := pub
			if pub == "site.test" {
				want = "http://" + pub
			}
			if s.Book.Pub.String() != want {
				t.Fatal(s.Book.Pub, want)
			}
		})
	}
	s, p, recorded := wapLinkViewLatestAuthFixture()
	p.CharReplace = nil
	if err := LoadWAPLinkViewLatestPage(s, p); !errors.Is(err, ErrWAPLinkPending) || slices.Contains(*recorded, "visit") {
		t.Fatal(err, *recorded)
	}
}
