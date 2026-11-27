package httpapp

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/frontend"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

func nativeClanVersionSlot(version string, index int) string {
	parts := strings.Split(version+strings.Repeat("|", 38), "|")
	if index < 0 || index >= len(parts) {
		return "0"
	}
	return parts[index]
}

func nativeClanRobElapsed(now, updated time.Time) (int64, error) {
	n, err := nativeClanCivilDateTime(now, 2)
	if err != nil {
		return 0, err
	}
	u, err := nativeClanCivilDateTime(updated, 0)
	if err != nil {
		return 0, err
	}
	ticks, err := legacy.CLRDateTimeSubtract(n, u)
	if err != nil {
		return 0, err
	}
	// Framework TotalSeconds is a double multiply, then zh-CN G15 and Split('.').
	text := strconv.FormatFloat(float64(ticks)*1e-7, 'g', 15, 64)
	return legacy.ParseCLRInt64ZhCN(legacy.TextFromString(strings.Split(text, ".")[0]))
}

func (s *NativeClanService) chatRob(ctx context.Context, r *http.Request, view frontend.ClanPageView, page nativeMemberResolvedPage, session *ASPNETSession, values legacy.RequestValues, read func(string) (legacy.Text, error), lease *repository.NativeClanLease, receipts *[]repository.NativeClanReceipt) (source string, err error) {
	names := strings.Split(nativeClanVersionSlot(page.envelope.Site.Version, 39), ",")
	rewards := strings.Split(nativeClanVersionSlot(page.envelope.Site.Version, 40), ",")
	periodText := nativeClanVersionSlot(page.envelope.Site.Version, 41)
	numeric, err := auth.NativeMemberRelationsIsNumeric(legacy.TextFromString(periodText))
	if err != nil {
		return "", err
	}
	if !numeric || periodText == "0" {
		periodText = "300"
	}
	site := page.envelope.Site.SiteID
	if nativeClanVersionSlot(page.envelope.Site.Version, 39) == "" || periodText == "" || len(names) != len(rewards) {
		admin, e := s.Pages.setting("KL_Admin_Path")
		if e != nil || admin == nil {
			return "", ErrNativeClanTerminalSource
		}
		path := "/" + strings.Trim(admin.String(), "/") + "/sitesetdefault.html"
		source = "\u53c2\u6570\u8fd8\u6ca1\u6709\u914d\u7f6e\uff0c<a href=\"" + path + "?siteid=" + view.SiteID + "\">\u70b9\u51fb\u6b64\u914d\u7f6e[39,40,41]</a>"
	} else {
		config, e := lease.ChatRobConfig(site)
		if e != nil {
			return "", e
		}
		if config == nil {
			config = &repository.NativeClanChatRobConfig{SiteID: site, GameEn: "chatGames", GameCn: "\u62a2\u5e01", Config: ""}
			config.UpdateTime, e = s.now()
			if e != nil {
				return "", e
			}
			config.AddTime, e = s.now()
			if e != nil {
				return "", e
			}
			receipt, e := lease.SaveChatRobConfig(*config, true)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return "", e
			}
		}
		now, e := s.now()
		if e != nil {
			return "", e
		}
		elapsed, e := nativeClanRobElapsed(now, config.UpdateTime)
		if e != nil {
			return "", e
		}
		period, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(periodText))
		if e != nil {
			return "", e
		}
		left := period - elapsed
		if left > 5 {
			source = page.display.MoneyName.String() + "\u6b63\u5728\u751f\u6210\u4e2d,\u8fd8\u6709" + nativeClanInt(left) + "\u79d2..."
		} else if left < 0 {
			config.UpdateTime, e = s.now()
			if e != nil {
				return "", e
			}
			receipt, e := lease.SaveChatRobConfig(*config, false)
			*receipts = append(*receipts, receipt)
			if e != nil {
				return "", e
			}
			source = page.display.MoneyName.String() + "\u6b63\u5728\u751f\u6210\u4e2d,\u8fd8\u6709" + periodText + "\u79d2..."
		} else {
			if page.sourceNonce == "" {
				return "", ErrNativeClanTerminalSource
			}
			for i, label := range names {
				token, e := nativeClanToken(session, page, view, "rob", true)
				if e != nil {
					return "", e
				}
				link := s.link(nativeClanPath(view.Kind), view.PageContext, url.Values{"rob": {nativeClanInt(int64(i))}, "id": {view.ID}, "r": {page.sourceNonce}, "csrf": {token}})
				source += `<a href="` + link.URL + `">` + label + `</a> `
			}
		}
	}
	rob, err := read("rob")
	if err != nil {
		return source, err
	}
	numeric, err = auth.NativeMemberRelationsIsNumeric(rob)
	if err != nil || !numeric {
		return source, err
	}
	clan := int64(0)
	if view.Kind == frontend.ClanChat {
		clan, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(view.ID))
		if err != nil {
			return source, err
		}
	}
	identity := nativeClanPasswordIdentity(page)
	if identity == nil {
		return source, repository.ErrNativeClan
	}
	seconds, err := lease.ChatRobElapsed(site, clan, identity.UserID)
	if err != nil {
		return source, err
	}
	period, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(periodText))
	if err != nil {
		return source, err
	}
	threshold := period + 60
	if view.Kind == frontend.ClanChat {
		threshold = period*2 + 60
	}
	// The original constructs Random here but never samples it; do not add odds.
	if seconds == 0 || seconds > threshold {
		if err = nativeClanContinuationToken(session, page, view, "rob", values); err != nil {
			return source, err
		}
		index, e := legacy.ParseCLRInt32(rob)
		if e != nil {
			return source, e
		}
		if index < 0 || int(index) >= len(rewards) {
			return source, auth.ErrNativeClanArithmetic
		}
		reward, e := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(rewards[index]))
		if e != nil {
			return source, e
		}
		if err = nativeClanConsumeToken(session, page, view, "rob"); err != nil {
			return source, err
		}
		receipt, e := lease.ChangePurchaseMoney(site, identity.UserID, reward)
		*receipts = append(*receipts, receipt)
		if e != nil {
			return source, e
		}
		if int(index) >= len(names) {
			return source, auth.ErrNativeClanArithmetic
		}
		label := names[index]
		receipt, e = lease.RemainingBankLog(site, identity.UserID, "\u804a\u5929\u5ba4\u62a2\u5e01", rewards[index], site, "\u7cfb\u7edf\u6d88\u606f", "\u62a2\u4e2d["+label+"]", page.ip)
		*receipts = append(*receipts, receipt)
		if e != nil {
			return source, e
		}
		message := "\u6211\u62a2\u4e2d(" + label + ")\uff0c\u5f97" + rewards[index] + page.display.MoneyName.String()
		receipt, e = lease.AddPKMessage(site, identity.UserID, 0, 5, page.nickname.String(), "\u5927\u5bb6", message, &clan, true)
		*receipts = append(*receipts, receipt)
		if e != nil {
			return source, e
		}
	} else {
		index, e := legacy.ParseCLRInt32(rob)
		if e != nil || index < 0 || int(index) >= len(names) {
			return source, auth.ErrNativeClanArithmetic
		}
		source += "<br/>\u5012\u9709\uff0c\u6ca1\u62a2\u4e2d" + names[index] + "\uff0c\u7b49\u4f1a\u518d\u6765\u8bd5\u8bd5\u624b\u6c14\uff01"
	}
	return source, nil
}
