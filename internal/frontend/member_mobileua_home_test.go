package frontend

import (
	"strings"
	"testing"
)

func TestMemberMobileUAOriginalZeroClassHomeIsNarrowlyAccepted(t *testing.T) {
	for _, kind := range []MemberMobileUAKind{MemberMobileUAViewKind, MemberMobileUAAddKind} {
		view := memberMobileUAFixture(kind)
		view.Home.URL += "&classid=0"
		if err := ValidateMemberMobileUAView(view); err != nil {
			t.Fatal("actual source homepage zero class was rejected", err)
		}
	}
}
func TestMemberMobileUAHomeStillRejectsOtherClassAndUnknownContext(t *testing.T) {
	for _, suffix := range []string{"&classid=7", "&classid=00", "&classid=0&classid=0", "&siteid=1000", "&sid=foreign", "&backurl=/myfile.html?siteid=1000", "&csrf=fake", "&touserid=1001"} {
		view := memberMobileUAFixture(MemberMobileUAViewKind)
		view.Home.URL += suffix
		if ValidateMemberMobileUAView(view) == nil {
			t.Fatal("UA home boundary widened", suffix)
		}
	}
	view := memberMobileUAFixture(MemberMobileUAViewKind)
	view.Home.URL = strings.Replace(view.Home.URL, HomepagePath, MyFilePath, 1)
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("home native destination widened")
	}
	view = memberMobileUAFixture(MemberMobileUAViewKind)
	view.Home.URL += "&classid=0&sid=" + view.SID
	if ValidateMemberMobileUAView(view) == nil {
		t.Fatal("Home site-only policy was widened to an admitted SID")
	}
}
