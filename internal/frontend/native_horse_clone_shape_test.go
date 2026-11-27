package frontend

import (
	"reflect"
	"testing"
)

func horseNullRichFixture(shape int) *HomepageContent {
	switch shape {
	case 0:
		return nil
	case 1:
		return &HomepageContent{Template: "original", Values: nil, Lists: nil}
	case 2:
		return &HomepageContent{Template: "original", Values: map[string]string{}, Lists: map[string][]HomepageItem{}}
	default:
		return &HomepageContent{
			Template: "original", Values: map[string]string{"v": "original-value"},
			Lists: map[string][]HomepageItem{
				"nil": nil, "empty": {}, "populated": {{Label: "original-item"}},
			},
		}
	}
}

func horseNullContextFixture(shape int) PageContext {
	if shape == 0 {
		return PageContext{}
	}
	p := PageContext{
		SiteID: "1000", ClassID: "42", Lang: "0", SiteName: "original-site",
		Navigation: &NativeAccountNavigation{},
		Header: &NativeHeaderPresentation{
			Search: &NativeHeaderSearch{}, GuestAccountLabels: &NativeHeaderGuestAccountLabels{},
			Member: &NativeHeaderMemberPresentation{Avatar: &MyFileDisplayImage{}, Nickname: &MyFileDisplayContent{}, UI0: &MyFileDisplayContent{}, UI2: &MyFileDisplayContent{}},
		},
		Footer: &NativeFooterPresentation{},
	}
	if shape == 1 {
		return p
	}
	p.Stylesheets, p.InlineCSS, p.Breadcrumbs = []string{}, []string{}, []NativeBreadcrumbItem{}
	p.Header.Menu, p.Header.ThirdParty = []NativeHeaderLink{}, []NativeHeaderThirdParty{}
	p.Header.Member.QuickLinks = []MyFileLink{}
	p.Header.Member.Nickname.Parts, p.Header.Member.UI0.Parts, p.Header.Member.UI2.Parts = []MyFileDisplayPart{}, []MyFileDisplayPart{}, []MyFileDisplayPart{}
	p.Footer.PartnerTools, p.Footer.Partners, p.Footer.Links, p.Footer.Copyright = []NativePublicDisplayLink{}, []NativePublicDisplayLink{}, []NativePublicDisplayLink{}, []NativeFooterPart{}
	if shape == 2 {
		return p
	}
	p.Stylesheets, p.InlineCSS = []string{"original-css"}, []string{"original-inline"}
	p.Breadcrumbs = []NativeBreadcrumbItem{{Label: "original-crumb"}}
	p.Header.Menu = []NativeHeaderLink{{Label: "original-menu"}}
	p.Header.ThirdParty = []NativeHeaderThirdParty{{Label: "original-third"}}
	p.Header.Member.QuickLinks = []MyFileLink{{Label: "original-quick"}}
	p.Header.Member.Nickname.Parts = []MyFileDisplayPart{{Text: "original-nickname", Image: &MyFileDisplayImage{Alt: "original-image"}}}
	p.Header.Member.UI0.Parts = nil
	p.Header.Member.UI2.Parts = []MyFileDisplayPart{}
	p.Footer.PartnerTools = []NativePublicDisplayLink{{Label: "original-tool"}}
	p.Footer.Partners = nil
	p.Footer.Links = []NativePublicDisplayLink{}
	p.Footer.Copyright = []NativeFooterPart{{Text: "original-copyright", Link: &NativePublicDisplayLink{Label: "original-link"}}}
	return p
}

// An independent fixture, never a clone of source, is the mutation oracle.
// Mutate all owned mutable paths, including map values' populated slices.
func horseNullMutateOwned(x reflect.Value) {
	if !x.IsValid() {
		return
	}
	switch x.Kind() {
	case reflect.Pointer:
		if !x.IsNil() {
			horseNullMutateOwned(x.Elem())
		}
	case reflect.Struct:
		for i := 0; i < x.NumField(); i++ {
			horseNullMutateOwned(x.Field(i))
		}
	case reflect.Map:
		if !x.IsNil() {
			for _, key := range x.MapKeys() {
				horseNullMutateOwned(x.MapIndex(key))
			}
			x.SetMapIndex(reflect.ValueOf("__horse_owned_marker"), reflect.Zero(x.Type().Elem()))
		}
	case reflect.Slice, reflect.Array:
		for i := 0; i < x.Len(); i++ {
			horseNullMutateOwned(x.Index(i))
		}
	case reflect.String:
		if x.CanSet() {
			x.SetString("mutated-owned-value")
		}
	}
}

func TestHorseNullShapeRichMapsAndListEntries(t *testing.T) {
	for shape := 0; shape < 4; shape++ {
		source, expected := horseNullRichFixture(shape), horseNullRichFixture(shape)
		owned := horseCloneContent(source)
		if !reflect.DeepEqual(source, owned) || !reflect.DeepEqual(source, expected) {
			t.Fatal("Horse content clone changed original null/empty shape", shape)
		}
		if source != nil && source == owned {
			t.Fatal("Horse content clone retained source pointer")
		}
		horseNullMutateOwned(reflect.ValueOf(owned))
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("Horse content clone aliased original maps/items", shape)
		}
	}
}

func TestHorseNullShapeContextIncludesAllNestedCollections(t *testing.T) {
	for shape := 0; shape < 4; shape++ {
		source, expected := horseNullContextFixture(shape), horseNullContextFixture(shape)
		owned := horseClonePageContext(source)
		if !reflect.DeepEqual(source, owned) {
			t.Fatal("Horse context clone changed null/empty nested shape", shape)
		}
		horseNullMutateOwned(reflect.ValueOf(&owned))
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("Horse context clone aliased original presentation", shape)
		}
	}
}

func horseNullAllPayloadFixture(shape int) HorsePageView {
	v := HorsePageView{
		PageContext: horseNullContextFixture(shape), Error: horseNullRichFixture(shape), VersionSwitch: horseNullRichFixture(shape),
		CustomLayout: &NativePageLayout{Template: "original-custom"},
		Index:        &HorseIndexPage{AdTop: horseNullRichFixture(shape), AdDown: horseNullRichFixture(shape), Last: &HorseLastDraw{Result: "original-last"}},
		Doit:         &HorseDoitPage{Choice: "original-choice"}, Info: &HorseInfoPage{Minutes: "original-time"},
		History: &HorseHistoryPage{Pagination: horseNullRichFixture(shape)},
		Bets:    &HorseBetsPage{Pagination: horseNullRichFixture(shape)}, Config: &HorseConfigPage{},
	}
	if shape == 2 {
		v.Index.ChatRows, v.History.Rows, v.Bets.Rows = []HorseChatRow{}, []HorseHistoryRow{}, []HorseBetRow{}
	} else if shape == 3 {
		v.Index.ChatRows = []HorseChatRow{{Nickname: horseNullRichFixture(shape), Content: horseNullRichFixture(shape)}}
		v.History.Rows = []HorseHistoryRow{{Result: "original-history"}}
		v.Bets.Rows = []HorseBetRow{{Nickname: horseNullRichFixture(shape), TypesName: "original-bet"}}
		checkAll := "original-checkall"
		v.Config.CheckAll = &checkAll
	}
	return v
}

func TestHorseNullShapeAllPayloadsEqualOriginalWithoutAliases(t *testing.T) {
	// Clone itself does not validate page selection; this fixture deliberately
	// exercises every nullable payload and rich projection in one independent DTO.
	for shape := 0; shape < 4; shape++ {
		source, expected := horseNullAllPayloadFixture(shape), horseNullAllPayloadFixture(shape)
		owned := CloneHorsePageView(source)
		if !reflect.DeepEqual(source, owned) {
			t.Fatal("Horse page clone changed original source shape", shape)
		}
		horseNullMutateOwned(reflect.ValueOf(&owned))
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("Horse page clone aliased an original mutable projection", shape)
		}
	}
	zero := HorsePageView{}
	if !reflect.DeepEqual(zero, CloneHorsePageView(zero)) {
		t.Fatal("zero page clone fabricated nullable payloads")
	}
}

func horseNullTerminalFixture(shape int) HorseTerminalView {
	v := HorseTerminalView{PageContext: horseNullContextFixture(shape), Content: horseNullRichFixture(shape), CustomLayout: &NativePageLayout{Template: "original-custom"}}
	if shape != 0 {
		v.Password = &HorsePasswordForm{ActionURL: "original-action"}
		if shape == 2 {
			v.Password.QueryFields = []NativeHiddenField{}
		} else if shape == 3 {
			v.Password.QueryFields = []NativeHiddenField{{Name: "siteid", Value: "1000"}}
		}
	}
	return v
}

func TestHorseNullShapeTerminalEqualsOriginalWithoutAliases(t *testing.T) {
	for shape := 0; shape < 4; shape++ {
		source, expected := horseNullTerminalFixture(shape), horseNullTerminalFixture(shape)
		owned := CloneHorseTerminalView(source)
		if !reflect.DeepEqual(source, owned) {
			t.Fatal("Horse terminal clone changed original source shape", shape)
		}
		horseNullMutateOwned(reflect.ValueOf(&owned))
		if !reflect.DeepEqual(source, expected) {
			t.Fatal("Horse terminal clone aliased original fields", shape)
		}
	}
	zero := HorseTerminalView{}
	if !reflect.DeepEqual(zero, CloneHorseTerminalView(zero)) {
		t.Fatal("zero terminal clone fabricated nullable fields")
	}
}

func TestHorseNullShapeEmptyCollectionsOwnTheirBackingStorage(t *testing.T) {
	richStorage := []HomepageItem{{Label: "source-rich"}}
	content := &HomepageContent{Lists: map[string][]HomepageItem{"empty": richStorage[:0]}}
	ownedRich := horseCloneContent(content)
	ownedRich.Lists["empty"] = append(ownedRich.Lists["empty"], HomepageItem{Label: "owned-rich"})
	if richStorage[0].Label != "source-rich" {
		t.Fatal("empty rich list retained original backing storage")
	}
	chatStorage, historyStorage, betStorage := []HorseChatRow{{Time: "source-chat"}}, []HorseHistoryRow{{Result: "source-history"}}, []HorseBetRow{{Number: "source-bet"}}
	page := HorsePageView{Index: &HorseIndexPage{ChatRows: chatStorage[:0]}, History: &HorseHistoryPage{Rows: historyStorage[:0]}, Bets: &HorseBetsPage{Rows: betStorage[:0]}}
	ownedPage := CloneHorsePageView(page)
	ownedPage.Index.ChatRows = append(ownedPage.Index.ChatRows, HorseChatRow{Time: "owned-chat"})
	ownedPage.History.Rows = append(ownedPage.History.Rows, HorseHistoryRow{Result: "owned-history"})
	ownedPage.Bets.Rows = append(ownedPage.Bets.Rows, HorseBetRow{Number: "owned-bet"})
	if chatStorage[0].Time != "source-chat" || historyStorage[0].Result != "source-history" || betStorage[0].Number != "source-bet" {
		t.Fatal("empty page lists retained original backing storage")
	}
	fieldStorage := []NativeHiddenField{{Name: "source-field"}}
	terminal := HorseTerminalView{Password: &HorsePasswordForm{QueryFields: fieldStorage[:0]}}
	ownedTerminal := CloneHorseTerminalView(terminal)
	ownedTerminal.Password.QueryFields = append(ownedTerminal.Password.QueryFields, NativeHiddenField{Name: "owned-field"})
	if fieldStorage[0].Name != "source-field" {
		t.Fatal("empty terminal fields retained original backing storage")
	}
	cssStorage, menuStorage, partnerStorage := []string{"source-css"}, []NativeHeaderLink{{Label: "source-menu"}}, []NativePublicDisplayLink{{Label: "source-partner"}}
	p := PageContext{Stylesheets: cssStorage[:0], Header: &NativeHeaderPresentation{Menu: menuStorage[:0]}, Footer: &NativeFooterPresentation{Partners: partnerStorage[:0]}}
	ownedContext := horseClonePageContext(p)
	ownedContext.Stylesheets = append(ownedContext.Stylesheets, "owned-css")
	ownedContext.Header.Menu = append(ownedContext.Header.Menu, NativeHeaderLink{Label: "owned-menu"})
	ownedContext.Footer.Partners = append(ownedContext.Footer.Partners, NativePublicDisplayLink{Label: "owned-partner"})
	if cssStorage[0] != "source-css" || menuStorage[0].Label != "source-menu" || partnerStorage[0].Label != "source-partner" {
		t.Fatal("empty nested context lists retained original backing storage")
	}
}
