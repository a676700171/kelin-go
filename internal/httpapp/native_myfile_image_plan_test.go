package httpapp

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativePresentationTextClasses struct {
	site  int64
	user  legacy.Text
	allow bool
}

func (s *nativePresentationTextClasses) IsNativeMyFileClassAdminText(_ context.Context, site int64, user legacy.Text) (bool, error) {
	s.site, s.user = site, append(legacy.Text{}, user...)
	return s.allow, nil
}

func TestNativeMyFileTextAdministratorPreservesSealedIdentity(t *testing.T) {
	producer, page, counts, numeric := nativePresentationFixture(t, "02")
	token, err := legacy.EncodeSIDPayload("1000_8_01001_unused_" + page.User.SIDTimeOut)
	if err != nil {
		t.Fatal(err)
	}
	record := page.Identity.Record()
	verified, err := (auth.NativeMemberIdentityService{Store: nativePresentationIdentityStore{record}}).Verify(context.Background(), 1000, legacy.TextFromString(token))
	if err != nil || verified.Member == nil {
		t.Fatalf("sealed textual identity: %v", err)
	}
	page.Identity = verified.Member
	page.Context.SID = token + "-2-0-0-0-320"
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); !errors.Is(err, ErrNativeMyFilePresentationPending) || numeric.calls != 0 {
		t.Fatalf("numeric source silently normalized identity: %v %#v", err, numeric)
	}
	text := &nativePresentationTextClasses{allow: true}
	producer.ClassAdmins, producer.ClassAdminsText = nil, text
	targets := &nativePresentationTargetSource{}
	producer.Targets = targets
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || text.site != 1000 || text.user.String() != "01001" || !strings.Contains(view.Member.Permission, "\u680f\u76ee") {
		t.Fatalf("text source scope: %#v %#v %v", text, view, err)
	}
	for _, target := range targets.requests {
		if target.UserIDText != "01001" {
			t.Fatalf("target discarded text: %#v", target)
		}
		if target.Key == "space" && target.Parameters.Get("touserid") != "01001" {
			t.Fatalf("space normalized identity: %#v", target)
		}
	}
	producer.ClassAdmins = numeric
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err == nil {
		t.Fatal("ambiguous double sources accepted")
	}
}

func TestNativeMyFileThreeImagesAndMoreFromActualConfiguration(t *testing.T) {
	producer, page, counts, _ := nativePresentationFixture(t, "02")
	page.User.IDName = "NetImages/vip.gif#red"
	page.Site.LvlNumer = "-1_[img]/title.png[/img]_[img]/level.png[/img]"
	page.User.MoneyName = "a|b|c|d|e|f|g"
	targets := &nativePresentationTargetSource{active: map[string]string{"medal-more": "/bbs/viewXunZhangALL.html"}}
	producer.Targets = targets
	view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil {
		t.Fatal(err)
	}
	if view.Member.Identity != "" || view.Member.Level != "" || view.Member.Title != "" ||
		view.Member.IdentityImage.URL != "/NetImages/vip.gif" || view.Member.LevelImage.URL != "/level.png" ||
		view.Member.TitleImage.URL != "/title.png" || len(view.Medals) != 6 || view.MedalMoreLink == nil ||
		view.MedalMoreLink.URL != "/bbs/viewXunZhangALL.html?siteid=1000&touserid=1001" {
		t.Fatalf("actual typed slots: %#v", view)
	}
	if err := frontend.ValidateMyFileView(view); err != nil {
		t.Fatalf("preflight: %v", err)
	}
	delete(targets.active, "medal-more")
	view, err = producer.PrepareNativeMyFileView(context.Background(), page, counts)
	if err != nil || view.MedalMoreLink == nil || view.MedalMoreLink.URL != "" || view.MedalMoreLink.PendingReason == "" {
		t.Fatalf("unregistered more not explicit: %#v %v", view.MedalMoreLink, err)
	}
}

func TestNativeMyFileImagePlanMixedRankAndCloneBoundaries(t *testing.T) {
	producer, page, counts, _ := nativePresentationFixture(t, "02")
	for _, rank := range []string{"prefix[img]/a.png[/img]", "[img]/a.png[/img][img]/b.png[/img]"} {
		page.Site.LvlNumer = "-1_" + rank + "_1"
		if view, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); err != nil || view.Member.TitleContent == nil {
			t.Fatalf("ordered rank %q was lost: %#v %v", rank, view, err)
		}
	}
	page.Site.LvlNumer = "-1_[img]javascript:alert(1)[/img]_1"
	if _, err := producer.PrepareNativeMyFileView(context.Background(), page, counts); !errors.Is(err, ErrNativeMyFilePresentationPending) {
		t.Fatalf("unsafe rank was accepted: %v", err)
	}
	view := frontend.MyFileView{Member: frontend.MyFileMember{
		IdentityImage: &frontend.MyFileDisplayImage{URL: "/i.png", Alt: "i"},
		LevelImage:    &frontend.MyFileDisplayImage{URL: "/l.png", Alt: "l"},
		TitleImage:    &frontend.MyFileDisplayImage{URL: "/t.png", Alt: "t"}},
		MedalMoreLink: &frontend.MyFileLink{Key: "medal-more", Label: "more", PendingReason: "not registered"}}
	clone := cloneNativeMyFileView(view)
	clone.Member.IdentityImage.URL, clone.Member.LevelImage.URL, clone.Member.TitleImage.URL = "/changed", "/changed", "/changed"
	clone.MedalMoreLink.Label = "changed"
	if reflect.DeepEqual(view, clone) || view.Member.IdentityImage.URL != "/i.png" || view.Member.LevelImage.URL != "/l.png" ||
		view.Member.TitleImage.URL != "/t.png" || view.MedalMoreLink.Label != "more" {
		t.Fatal("new fields share mutable pointers")
	}
}
