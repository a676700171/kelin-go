package httpapp

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
)

type nativeSidebarTestTargets struct {
	requests []NativeMyFileTargetRequest
	hook     func(NativeMyFileTargetRequest) (NativeMyFileResolvedTarget, error)
}

func (s *nativeSidebarTestTargets) ResolveNativeMyFileTarget(_ context.Context, request NativeMyFileTargetRequest) (NativeMyFileResolvedTarget, error) {
	copy := request
	copy.Parameters = nativeMemberSidebarValuesCopy(request.Parameters)
	s.requests = append(s.requests, copy)
	if s.hook != nil {
		return s.hook(request)
	}
	if request.Key == "posts" {
		return NativeMyFileResolvedTarget{URL: frontend.BookListPath + "?" + request.Parameters.Encode()}, nil
	}
	return NativeMyFileResolvedTarget{PendingReason: "test-only unregistered native route"}, nil
}

func nativeSidebarTestFixture(t *testing.T) (NativeMemberSidebarSource, nativeMemberResolvedPage, *nativeSidebarTestTargets) {
	t.Helper()
	_, myfile, _, _ := nativePresentationFixture(t, "02")
	myfile.User.IDName, myfile.User.HeadImg = "", "photo.gif"
	myfile.User.EndTime = time.Date(1, 1, 1, 0, 0, 0, 0, legacy.Shanghai())
	page := nativeMemberResolvedPage{envelope: NativeMemberRequestEnvelope{Site: myfile.Site,
		Identity:    auth.NativeMemberIdentityResult{Outcome: auth.NativeMemberIdentityConfirmed, Member: myfile.Identity},
		RequestTime: time.Date(2026, 11, 16, 12, 0, 0, 0, legacy.Shanghai())},
		user: myfile.User, context: myfile.Context, access: NativeMemberLoginAllowed,
		display: auth.NativeMemberDisplay{Ver: legacy.TextFromString("5")},
		class:   &auth.ClassInfo{UserID: 1000, ClassID: 7}, chrome: NativeMemberChromePlan{DownSource: nativeFooterCapturedDown(t)}}
	page.context.Header = nativeChromeTestTypedHeader("1000")
	page.context.SID = myfile.Identity.SID1().String() + "-5-0-0-0-320"
	var err error
	page.context.Navigation, err = PlanNativeMemberNavigation(page.context, true)
	if err != nil {
		t.Fatal(err)
	}
	targets := &nativeSidebarTestTargets{}
	return NativeMemberSidebarSource{Targets: targets, HTTPStart: "/", Matching: nativeChromeTestMatching()}, page, targets
}

func TestNativeMemberSidebarCapturedSourceActualFieldsAndFiveOriginalSelectors(t *testing.T) {
	s, page, targets := nativeSidebarTestFixture(t)
	beforeUser, beforeContext := *page.user, frontend.ClonePageContext(page.context)
	value, err := s.ReadNativeMemberSidebar(context.Background(), page)
	if err != nil || value == nil || value.Avatar == nil || value.Avatar.URL != "/bbs/head/photo.gif" || value.Avatar.Alt != "\u5934\u50cf" ||
		value.Nickname.Parts[0].Text != "Alice" || value.UI0.Parts[0].Text != "1001" || value.UI2.Parts[0].Text != "\u7537" {
		t.Fatal("admitted original UI values changed", value, err)
	}
	keys := []string{"space", "posts", "weibo", "album", "mail"}
	labels := []string{"\u7a7a\u95f4", "\u5e16\u5b50", "\u5fae\u535a", "\u76f8\u518c", "\u4fe1\u7bb1"}
	if len(value.QuickLinks) != 5 || len(targets.requests) != 5 {
		t.Fatal("original shortcuts were hidden or not capability-resolved", value.QuickLinks, targets.requests)
	}
	back := frontend.HomepagePath + "?" + url.Values{"siteid": {"1000"}, "classid": {"7"}}.Encode()
	for i, link := range value.QuickLinks {
		request := targets.requests[i]
		if link.Key != keys[i] || link.Label != labels[i] || request.Key != keys[i] || request.SiteID != 1000 || request.UserID != 1001 ||
			request.UserIDText != "1001" || request.ClassID != "7" || request.Parameters.Get("siteid") != "1000" {
			t.Fatal("original order or admitted identity lost", i, link, request)
		}
		if i == 1 {
			if link.URL == "" || link.PendingReason != "" || request.Parameters.Get("classid") != "0" || request.Parameters.Get("key") != "1001" ||
				request.Parameters.Get("action") != "search" || request.Parameters.Get("type") != "pub" || request.Parameters.Has("backurl") {
				t.Fatal("posts did not preserve original pub search", link, request)
			}
		} else {
			if link.URL != "" || link.PendingReason == "" || request.Parameters.Get("backurl") != back {
				t.Fatal("unregistered original target became clickable or lost return", link, request)
			}
			if i == 4 {
				if request.Parameters.Get("classid") != "7" || request.Parameters.Get("types") != "0" || request.Parameters.Has("touserid") {
					t.Fatal("sidebar mail incorrectly reused MyFile class zero", request)
				}
			} else if request.Parameters.Get("touserid") != "1001" || request.Parameters.Has("classid") {
				t.Fatal("original actor shortcut selectors changed", request)
			}
		}
	}
	if !reflect.DeepEqual(beforeUser, *page.user) || !reflect.DeepEqual(beforeContext, page.context) || page.context.Header.Member != nil {
		t.Fatal("pure producer mutated caller-owned profile or context")
	}
	value.Avatar.Alt, value.Nickname.Parts[0].Text, value.QuickLinks[0].Label = "changed", "changed", "changed"
	again, err := s.ReadNativeMemberSidebar(context.Background(), page)
	if err != nil || again.Avatar.Alt != "\u5934\u50cf" || again.Nickname.Parts[0].Text != "Alice" || again.QuickLinks[0].Label != labels[0] {
		t.Fatal("returned presentation aliases future snapshots", again, err)
	}
}

func TestNativeMemberSidebarUI18UsesOriginalPrefixAndUI2NonzeroSemantics(t *testing.T) {
	for name, test := range map[string]struct {
		head, want string
		sex        int64
	}{
		"bare":  {"custom.gif", "/bbs/head/custom.gif", 0},
		"path":  {"UploadFiles/1000/photo.jpeg", "/UploadFiles/1000/photo.jpeg", 1},
		"http":  {"http://avatar.test/p.png", "http://avatar.test/p.png", 2},
		"https": {"https://avatar.test/p.png", "https://avatar.test/p.png", -1},
	} {
		t.Run(name, func(t *testing.T) {
			s, page, _ := nativeSidebarTestFixture(t)
			page.user.HeadImg, page.user.Sex = test.head, test.sex
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			sex := "\u7537"
			if test.sex == 0 {
				sex = "\u5973"
			}
			if err != nil || value == nil || value.Avatar.URL != test.want || value.UI2.Parts[0].Text != sex {
				t.Fatal("UI18 or UI2 was replaced with MyFile edge rules", value, err)
			}
		})
	}
	s, page, targets := nativeSidebarTestFixture(t)
	page.user.HeadImg = ""
	value, err := s.ReadNativeMemberSidebar(context.Background(), page)
	if err != nil || value == nil || value.Avatar == nil || value.Avatar.URL != "/bbs/head/" || len(targets.requests) != 5 {
		t.Fatal("empty nonnull getUserInfo head image was guessed to be nil or MyFile's default", value, err)
	}
}

func TestNativeMemberSidebarGuestDeniedAndAbsentSourceDoNotProjectPrivateData(t *testing.T) {
	for _, name := range []string{"guest", "denied", "no-source"} {
		t.Run(name, func(t *testing.T) {
			s, page, targets := nativeSidebarTestFixture(t)
			switch name {
			case "guest":
				page.user, page.envelope.Identity = nil, auth.NativeMemberIdentityResult{}
				page.context.Navigation, _ = PlanNativeMemberNavigation(page.context, false)
			case "denied":
				page.access = NativeMemberLoginDenied
			case "no-source":
				page.chrome.DownSource = nativeChromeTestMenu("1000", "public")
			}
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			if err != nil || value != nil || len(targets.requests) != 0 {
				t.Fatal("guest/denied/absent source invented a member or resolved targets", value, targets.requests, err)
			}
		})
	}
}

func TestNativeMemberSidebarRequiresSameAdmittedProfileIdentityAndNavigation(t *testing.T) {
	changes := map[string]func(*nativeMemberResolvedPage){
		"no-principal":   func(p *nativeMemberResolvedPage) { p.envelope.Identity.Member = nil },
		"unconfirmed":    func(p *nativeMemberResolvedPage) { p.envelope.Identity.Outcome = "" },
		"no-profile":     func(p *nativeMemberResolvedPage) { p.user = nil },
		"locked":         func(p *nativeMemberResolvedPage) { p.user.LockUser = 1 },
		"wrong-user":     func(p *nativeMemberResolvedPage) { p.user.UserID++ },
		"wrong-site":     func(p *nativeMemberResolvedPage) { p.user.SiteID++ },
		"stale-password": func(p *nativeMemberResolvedPage) { p.user.Password = "changed" },
		"stale-timeout":  func(p *nativeMemberResolvedPage) { p.user.SIDTimeOut = "changed" },
		"wrong-class":    func(p *nativeMemberResolvedPage) { p.class.ClassID++ },
		"nil-navigation": func(p *nativeMemberResolvedPage) { p.context.Navigation = nil },
		"guest-navigation": func(p *nativeMemberResolvedPage) {
			p.context.Navigation, _ = PlanNativeMemberNavigation(p.context, false)
		},
		"changed-token": func(p *nativeMemberResolvedPage) {
			p.context.SID = "another-token-5-0-0-0-320"
			p.context.Navigation, _ = PlanNativeMemberNavigation(p.context, true)
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			s, page, targets := nativeSidebarTestFixture(t)
			change(&page)
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			if err == nil || value != nil || len(targets.requests) != 0 {
				t.Fatal("private projection bypassed admitted identity boundary", value, targets.requests, err)
			}
		})
	}
}

func TestNativeMemberSidebarChangedSourceFailsWithoutPartialOrTargetCalls(t *testing.T) {
	for name, change := range map[string]func(string) string{
		"duplicate":        func(s string) string { return s + "[logins]extra[/logins]" },
		"wrong-ui":         func(s string) string { return strings.Replace(s, "[ui]2[/ui]", "[ui]3[/ui]", 1) },
		"wrong-actor":      func(s string) string { return strings.Replace(s, "touserid=[userid]", "touserid=1000", 1) },
		"wrong-mail-class": func(s string) string { return strings.Replace(s, "classid=[classid]&types=0", "classid=0&types=0", 1) },
		"changed-label":    func(s string) string { return strings.Replace(s, "\u5fae\u535a[/url]", "other[/url]", 1) },
		"script":           func(s string) string { return strings.Replace(s, "[logins]", "[logins]<script>alert(1)</script>", 1) },
	} {
		t.Run(name, func(t *testing.T) {
			s, page, targets := nativeSidebarTestFixture(t)
			page.chrome.DownSource = change(page.chrome.DownSource)
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			if !errors.Is(err, ErrNativeMemberSidebarPending) || value != nil || len(targets.requests) != 0 {
				t.Fatal("changed source was treated as the audited original", value, targets.requests, err)
			}
		})
	}
}

func TestNativeMemberSidebarUnboundTargetsKeepAllFivePending(t *testing.T) {
	s, page, _ := nativeSidebarTestFixture(t)
	s.Targets = nil
	value, err := s.ReadNativeMemberSidebar(context.Background(), page)
	if err != nil || value == nil || len(value.QuickLinks) != 5 {
		t.Fatal("unbound capability source erased original shortcut strip", value, err)
	}
	for _, link := range value.QuickLinks {
		if link.URL != "" || link.PendingReason == "" {
			t.Fatal("unregistered route guessed as active", link)
		}
	}
}

func TestNativeMemberSidebarResolverFailuresAndSelectorChangesAreAtomic(t *testing.T) {
	for _, name := range []string{"error", "no-answer", "mixed", "wrong-actor", "wrong-site", "sid-alias", "nested-sid", "legacy", "mutate-parameters"} {
		t.Run(name, func(t *testing.T) {
			s, page, targets := nativeSidebarTestFixture(t)
			failure := errors.New("target capability failure")
			targets.hook = func(request NativeMyFileTargetRequest) (NativeMyFileResolvedTarget, error) {
				if request.Key != "mail" {
					return NativeMyFileResolvedTarget{PendingReason: "test-only pending"}, nil
				}
				if name == "error" {
					return NativeMyFileResolvedTarget{}, failure
				}
				if name == "no-answer" {
					return NativeMyFileResolvedTarget{}, nil
				}
				params := nativeMemberSidebarValuesCopy(request.Parameters)
				switch name {
				case "wrong-actor":
					params.Set("touserid", "9999")
				case "wrong-site":
					params.Set("siteid", "1001")
				case "sid-alias":
					params.Set("SID", page.context.SID)
				case "nested-sid":
					params.Set("backurl", params.Get("backurl")+"&sid=secret")
				case "mutate-parameters":
					request.Parameters.Set("classid", "0")
					params = request.Parameters
				}
				path := "/test-mail.html"
				if name == "legacy" {
					path = "/bbs/messagelist.aspx"
				}
				result := NativeMyFileResolvedTarget{URL: path + "?" + params.Encode()}
				if name == "mixed" {
					result.PendingReason = "mixed"
				}
				return result, nil
			}
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			if err == nil || value != nil || len(targets.requests) != 5 || name == "error" && !errors.Is(err, failure) {
				t.Fatal("late resolver failure returned partial private presentation", value, targets.requests, err)
			}
		})
	}
}

func TestNativeMemberSidebarNicknameOriginalBadgeExpiryAndTypedColor(t *testing.T) {
	for _, name := range []string{"plain", "badge", "expired", "badge-color", "expired-color", "color", "color-version1", "color-version01", "color-short", "color-invalid"} {
		t.Run(name, func(t *testing.T) {
			s, page, targets := nativeSidebarTestFixture(t)
			if name == "badge" || name == "expired" {
				page.user.IDName = "/NetImages/real-vip.gif"
			}
			if name == "badge-color" || name == "expired-color" {
				page.user.IDName = "/NetImages/real-vip.gif#12af90_option"
			}
			if name == "expired" || name == "expired-color" {
				page.user.EndTime = page.envelope.RequestTime.Add(-48 * time.Hour)
			}
			if strings.HasPrefix(name, "color") {
				page.user.IDName = "VIP#12af90_option"
			}
			if name == "color-version1" {
				page.display.Ver = legacy.TextFromString("1")
			}
			if name == "color-version01" {
				page.display.Ver = legacy.TextFromString("01")
			}
			if name == "color-short" {
				page.user.IDName = "VIP#aF0_option#ignored"
			}
			if name == "color-invalid" {
				page.user.IDName = "VIP#red_option"
			}
			value, err := s.ReadNativeMemberSidebar(context.Background(), page)
			if name == "color-invalid" {
				if !errors.Is(err, ErrNativeMemberSidebarPending) || value != nil || len(targets.requests) != 0 {
					t.Fatal("unsupported raw original color was silently discarded or emitted as arbitrary HTML", value, err)
				}
				return
			}
			if err != nil || value == nil {
				t.Fatal(value, err)
			}
			color := ""
			if name == "color" || name == "color-version01" || name == "badge-color" || name == "expired-color" {
				color = "12af90"
			} else if name == "color-short" {
				color = "aF0"
			}
			if value.NicknameColor != color {
				t.Fatal("original literal version or second-segment color split changed", value.NicknameColor, color)
			}
			parts := value.Nickname.Parts
			if name == "badge" || name == "expired" || name == "badge-color" || name == "expired-color" {
				wantURL, wantAlt := "/NetImages/real-vip.gif", "\u56fe"
				if name == "expired" || name == "expired-color" {
					wantURL, wantAlt = "/NetImages/vipx.gif", "\u5df2\u8fc7\u671f-2\u5929"
				}
				if len(parts) != 2 || parts[0].Image == nil || parts[0].Image.URL != wantURL || parts[0].Image.Alt != wantAlt || parts[1].Text != " Alice" {
					t.Fatalf("original badge/text order, space or expiry rounding changed: image=%+v wantURL=%q wantAlt=%q parts=%+v", parts[0].Image, wantURL, wantAlt, parts)
				}
			} else if len(parts) != 1 || parts[0].Text != "Alice" {
				t.Fatal("plain or exact version1 nickname rule changed", parts)
			}
		})
	}
}
