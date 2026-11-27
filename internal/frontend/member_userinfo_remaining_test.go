package frontend

import (
	"bytes"
	"strings"
	"testing"

	"golang.org/x/net/html"
)

func TestMemberUserInfoRemainingRichIdentityLevelRankAtOriginalRows(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Profile.LevelContent = &BookViewContent{HTML: `<img src="/images/level.png" alt="actual level">`}
	view.Data.Profile.RankContent = &BookViewContent{HTML: `<img src="/images/rank.gif" alt="actual rank">`}
	view.Data.Profile.IdentityContent = &BookViewContent{HTML: `<img src="/images/identity.jpg" alt="actual identity">`}
	view.Data.Profile.Level = "<img src=\"/images/unvalidated.png\">"
	body := memberUserInfoRender(t, view)
	for _, image := range []string{"level.png", "rank.gif", "identity.jpg"} {
		if !strings.Contains(body, image) {
			t.Fatal("rich original projection was flattened", image)
		}
	}
	if strings.Contains(body, "unvalidated.png") || strings.Contains(body, "&lt;img") {
		t.Fatal("unapproved label escaped into rich slot")
	}
	if strings.Index(body, "level.png") < strings.Index(body, `data-userinfo-row="experience"`) || strings.Index(body, "identity.jpg") < strings.Index(body, `data-userinfo-row="identity"`) {
		t.Fatal("rich content moved outside original row")
	}
}

func TestMemberUserInfoRemainingPendingPreviewKeepsTitleImageAndNoAnchor(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Microblogs = []BookListLink{{Key: "microblog-31", Label: "Actual source preview", PendingReason: "detail registrar unbound"}}
	view.Data.Photos = []MemberUserInfoPhoto{{Link: BookListLink{Key: "photo-32", Label: "load...", PendingReason: "album registrar unbound"}, ImageURL: "/images/actual-photo.jpg"}}
	body := memberUserInfoRender(t, view)
	doc, err := html.Parse(strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	for _, preview := range []struct{ key, reason, text, image string }{
		{"microblog-31", "detail registrar unbound", "Actual source previe", ""},
		{"photo-32", "album registrar unbound", "", "/images/actual-photo.jpg"},
	} {
		var slots []*html.Node
		memberUserInfoWalk(doc, func(node *html.Node) {
			if node.Type == html.ElementNode && memberUserInfoAttribute(node, "data-userinfo-operation") == preview.key {
				slots = append(slots, node)
			}
		})
		if len(slots) != 1 || slots[0].Data != "span" ||
			memberUserInfoAttribute(slots[0], "title") != preview.reason ||
			memberUserInfoAttribute(slots[0], "data-pending-reason") != preview.reason {
			t.Fatal("pending preview lost its original inert slot or actual reason", preview.key)
		}
		var text strings.Builder
		var images []*html.Node
		memberUserInfoWalk(slots[0], func(node *html.Node) {
			if node.Type == html.TextNode {
				text.WriteString(node.Data)
			}
			if node.Type == html.ElementNode && node.Data == "a" {
				t.Fatal("pending preview invented an active anchor", preview.key)
			}
			if node.Type == html.ElementNode && node.Data == "img" {
				images = append(images, node)
			}
		})
		if text.String() != preview.text {
			t.Fatal("pending preview differs from original twenty-unit title display", preview.key)
		}
		if preview.image == "" {
			if len(images) != 0 {
				t.Fatal("pending title invented an image")
			}
		} else if len(images) != 1 || memberUserInfoAttribute(images[0], "src") != preview.image ||
			memberUserInfoAttribute(images[0], "alt") != "load..." {
			t.Fatal("pending photo lost its independently validated image")
		}
	}
	if strings.Contains(body, `href=""`) || view.Data.Microblogs[0].Label != "Actual source preview" ||
		view.Data.Photos[0].ImageURL != "/images/actual-photo.jpg" {
		t.Fatal("pending preview invented an empty anchor or mutated source data")
	}
	view.Data.Photos[0].ImageURL = "javascript:alert(1)"
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("pending photo bypassed image validation")
	}
}

func TestMemberUserInfoRemainingPendingPreviewRejectsMissingReasonAtomically(t *testing.T) {
	for _, key := range []string{"microblog", "photo"} {
		for _, reason := range []string{"", "  "} {
			t.Run(key+"/"+reason, func(t *testing.T) {
				view := memberUserInfoFixture()
				view.Data.Microblogs = []BookListLink{{Key: "microblog-31", Label: "Actual source preview", PendingReason: "detail registrar unbound"}}
				view.Data.Photos = []MemberUserInfoPhoto{{Link: BookListLink{Key: "photo-32", Label: "load...", PendingReason: "album registrar unbound"}, ImageURL: "/images/actual-photo.jpg"}}
				if key == "microblog" {
					view.Data.Microblogs[0].PendingReason = reason
				} else {
					view.Data.Photos[0].Link.PendingReason = reason
				}
				var out bytes.Buffer
				if RenderMemberUserInfo(&out, view) == nil || out.Len() != 0 {
					t.Fatal("unconfirmed pending preview wrote output without an actual reason")
				}
			})
		}
	}
}

func TestMemberUserInfoRemainingPendingFormHasNoActionTokenOrControls(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.GuestbookForm = nil
	view.Data.GuestbookFormPendingReason = "actual guestbook owner unbound"
	body := memberUserInfoRender(t, view)
	if !strings.Contains(body, "actual guestbook owner unbound") || strings.Contains(body, `name="f5"`) || strings.Contains(body, `name="content"`) {
		t.Fatal("pending original form invented controls")
	}
	view.Data.GuestbookForm = memberUserInfoFixture().Data.GuestbookForm
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("active and pending form admitted together")
	}
}

func TestMemberUserInfoRemainingLatestGuestbookRejectsInventedToken(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.GuestbookForm.HiddenFields = append(view.Data.GuestbookForm.HiddenFields, NativeHiddenField{Name: "csrf", Value: "invented"})
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("latest tokenless source admitted invented csrf")
	}
	view = memberUserInfoFixture()
	view.Data.GuestbookForm.HiddenFields = append(view.Data.GuestbookForm.HiddenFields, view.Data.GuestbookForm.HiddenFields[0])
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("duplicate original form field admitted")
	}
}

func TestMemberUserInfoRemainingValidatedRawIDsRetainLiteralLinkArguments(t *testing.T) {
	view := memberUserInfoFixture()
	viewer, target := "0101", "0102"
	self := false
	view.Admission.ViewerUserIDText = viewer
	view.Admission.TargetUserIDText = target
	view.Admission.SourceSelf = &self
	rewrite := func(link *BookListLink) {
		link.URL = strings.ReplaceAll(strings.ReplaceAll(link.URL, "102", target), "101", viewer)
	}
	rewrite(&view.Data.Follow)
	rewrite(&view.Data.Message)
	rewrite(&view.Data.NicknameAction)
	for i := range view.Data.Stats {
		rewrite(&view.Data.Stats[i].Link)
	}
	for i := range view.Data.Icons {
		rewrite(&view.Data.Icons[i].Link)
	}
	rewrite(&view.Data.Profile.Rank)
	rewrite(&view.Data.Profile.Transfer)
	rewrite(&view.Data.Profile.Bank)
	rewrite(&view.Data.ActivitiesMore)
	rewrite(&view.Data.MicroblogsMore)
	rewrite(&view.Data.PhotosMore)
	rewrite(&view.Data.GuestbookMore)
	view.Data.GuestbookForm.HiddenFields[1].Value = target
	body := memberUserInfoRender(t, view)
	if !strings.Contains(body, "touserid=0102") || !strings.Contains(body, `name="touserid" value="0102"`) || view.Data.UserID != "102" {
		t.Fatal("raw source IDs were normalized or canonical data changed")
	}
	view.Admission.TargetUserIDText = "0103"
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("raw target mismatch admitted")
	}
}

func TestMemberUserInfoRemainingLiteralNonSelfDoesNotGrantOwnEditor(t *testing.T) {
	view := memberUserInfoFixture()
	self := false
	view.Admission.ViewerUserID = "102"
	view.Admission.ViewerUserIDText = "0102"
	view.Admission.TargetUserIDText = "102"
	view.Admission.SourceSelf = &self
	view.Data.Icons[0].Link.URL = strings.ReplaceAll(view.Data.Icons[0].Link.URL, "101", "0102")
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, "data-userinfo-background-url") || strings.Contains(body, "/bbs/modifynick.html") {
		t.Fatal("numeric-equal literal-nonself granted own editor")
	}
	self = true
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("contradictory literal-self witness admitted")
	}
}

func TestMemberUserInfoRemainingNilGuestbookWitnessDoesNotInventPlaceholder(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.SuppressNilGuestbookPlaceholder = true
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, "(\u6682\u65e0\u7559\u8a00)") {
		t.Fatal("unemitted source placeholder invented")
	}
	view.Data.Guestbook = []BookViewContent{}
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("nil witness contradicted by nonnil source list")
	}
}

func TestMemberUserInfoRemainingEmptyRewardBackURLHasOnlyHome(t *testing.T) {
	view := memberUserInfoFixture()
	view.Outcome = MemberUserInfoRewardNotice
	view.Data = nil
	view.Admission = nil
	view.RewardNotice = &MemberUserInfoRewardReceipt{ViewerUserID: "101", TaskCount: "3", MoneyName: "coins", Money: "10", Experience: "5", Completed: true, ReadBackVerified: true, SourceReturnEmpty: true}
	body := memberUserInfoRender(t, view)
	if strings.Contains(body, `data-userinfo-operation="source"`) || strings.Count(body, `data-userinfo-operation="home"`) != 1 {
		t.Fatal("empty reward source return invented a duplicate link")
	}
	view.ErrorReturn = BookListLink{Key: "source", Label: "fake", URL: HomepagePath + "?siteid=1000"}
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("empty witness admitted a fabricated source return")
	}
}

func TestMemberUserInfoRemainingRichPendingReasonIsEscapedInOriginalSlot(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.PendingSlots = []MemberUserInfoPendingSlot{{Key: "identity", Reason: "actual <script>pending</script>"}}
	body := memberUserInfoRender(t, view)
	if !strings.Contains(body, `data-userinfo-pending-slot="identity"`) || strings.Contains(body, "<script>pending") {
		t.Fatal("rich pending slot moved or executed")
	}
	view.Data.PendingSlots[0].Key = "unknown"
	if ValidateMemberUserInfoView(view) == nil {
		t.Fatal("unknown pending slot admitted")
	}
}

func TestMemberUserInfoRemainingFailureIsAtomicWithUnsafeRichContent(t *testing.T) {
	view := memberUserInfoFixture()
	view.Data.Profile.IdentityContent = &BookViewContent{HTML: `<script>unsafe</script>`}
	var out bytes.Buffer
	if RenderMemberUserInfo(&out, view) == nil || out.Len() != 0 {
		t.Fatal("invalid rich projection wrote partial output")
	}
}
