package httpapp

import (
	"context"
	"errors"
	"testing"

	"kelin-go/internal/frontend"
)

func TestNativeMemberPagesSidebarUsesAdmittedProfileAndClonesHeader(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	fixture.profile.HeadImg, fixture.profile.Sex = "avatar.gif", 1
	reader := &nativeChromeTestReader{plan: NativeMemberChromePlan{
		Header: nativeChromeTestTypedHeader("1000"), DownSource: nativeFooterCapturedDown(t),
	}}
	pages.Chrome = reader
	pages.Sidebar = &NativeMemberSidebarSource{HTTPStart: "/", Matching: pages.Matching}
	r, values := nativePageRequest(t, frontend.MyFilePath, true, "")
	page, err := pages.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if err != nil {
		t.Fatal(err)
	}
	member := page.Context.Header.Member
	if member == nil {
		t.Fatal("admitted profile produced no member sidebar")
	}
	if member.Avatar == nil || member.Avatar.URL != "/bbs/head/avatar.gif" ||
		member.Nickname.Parts[0].Text != fixture.profile.Nickname || member.UI0.Parts[0].Text != "01001" ||
		len(member.QuickLinks) != 5 || fixture.profileReads != 1 {
		t.Fatalf("admitted profile sidebar mismatch: avatar=%+v nickname=%+v ui0=%+v reads=%d", member.Avatar, member.Nickname, member.UI0, fixture.profileReads)
	}
	if reader.plan.Header.Member != nil {
		t.Fatal("request-private sidebar mutated the shared chrome source")
	}
	member.Nickname.Parts[0].Text = "changed result"
	if fixture.profile.Nickname == "changed result" || reader.plan.Header.Member != nil {
		t.Fatal("returned member content aliases the profile or shared chrome")
	}
}

func TestNativeMemberPagesSidebarGuestKeepsPublicChromeWithoutProfileRead(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	pages.Chrome = &nativeChromeTestReader{plan: NativeMemberChromePlan{
		Header: nativeChromeTestTypedHeader("1000"), DownSource: nativeFooterCapturedDown(t),
	}}
	pages.Sidebar = &NativeMemberSidebarSource{HTTPStart: "/", Matching: pages.Matching}
	r, values := nativePageRequest(t, frontend.GeneralLoginPath, false, "")
	page, err := pages.PrepareNativeMemberLoginPage(context.Background(), r, values, session)
	if err != nil || page.Header == nil || page.Header.Member != nil || fixture.profileReads != 0 ||
		page.Navigation == nil || page.Navigation.State != frontend.NativeAccountGuest {
		t.Fatal("guest obtained a private sidebar or lost public chrome", page, err, fixture.profileReads)
	}
}

func TestNativeMemberPagesSidebarAlteredSourceDoesNotReturnPrivatePage(t *testing.T) {
	pages, fixture, _, session := nativePageTestSource(t)
	fixture.profile.HeadImg = "avatar.gif"
	pages.Chrome = &nativeChromeTestReader{plan: NativeMemberChromePlan{
		Header: nativeChromeTestTypedHeader("1000"), DownSource: "[logins]different source[/logins]",
	}}
	pages.Sidebar = &NativeMemberSidebarSource{HTTPStart: "/", Matching: pages.Matching}
	r, values := nativePageRequest(t, frontend.MyFilePath, true, "")
	page, err := pages.PrepareNativeMyFilePage(context.Background(), r, values, session)
	if !errors.Is(err, ErrNativeMemberSidebarPending) || page.User != nil || page.Identity != nil {
		t.Fatal("unverified member source returned a partial private page", page, err)
	}
}
