package frontend

import "testing"

func TestClanMainTitleUsesActualSelectedClassNotSite(t *testing.T) {
	v := ClanPageView{PageContext: PageContext{SiteName: "global site"}, Kind: ClanMain, Main: &ClanMainPage{ClassName: "actual selected class"}}
	if got := clanTitle(v); got != "actual selected class" {
		t.Fatalf("main selected classVo.classname changed: %q", got)
	}
}

func TestClanMainEmptyClassNameNeverFallsBackToSiteName(t *testing.T) {
	v := ClanPageView{PageContext: PageContext{SiteName: "must not be substituted"}, Kind: ClanMain, Main: &ClanMainPage{ClassName: ""}}
	if got := clanTitle(v); got != "" {
		t.Fatalf("original empty/null classname was replaced: %q", got)
	}
}
