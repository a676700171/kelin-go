package auth

import (
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"kelin-go/internal/legacy"
)

var ErrNativeForumReply = errors.New("native original reply operation unavailable or unconfirmed")

type NativeForumReplyPolicy struct {
	Minimum, Maximum, RegistrationMinutes                             int64
	Closed, Anonymous, NeedPassword, NeedSecret, FirstNoticeDisabled  bool
	Order, ChargeText, Secret, MinimumText, MaximumText, ShowAjaxText string
}

func NativeForumReplyPart(value string, index int) string {
	parts := strings.Split(value, "|")
	if index < 0 || index >= len(parts) {
		return ""
	}
	return parts[index]
}

func NativeForumReplyNumeric(value string, fallback string) (string, error) {
	ok, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(value))
	if err != nil {
		return "", err
	}
	if !ok {
		return fallback, nil
	}
	return value, nil
}

func NativeForumReplyPolicyFrom(site SiteInfo, column ClassInfo, userid, role string) (NativeForumReplyPolicy, error) {
	var p NativeForumReplyPolicy
	p.Closed = NativeForumReplyPart(column.SmallImg, 3) == "1"
	p.Anonymous = NativeForumReplyPart(column.SmallImg, 12) == "1"
	p.NeedPassword = NativeForumReplyPart(site.Version, 31) == "1"
	p.FirstNoticeDisabled = NativeForumReplyPart(column.SmallImg, 9) == "1"
	// Latest Page_Load passes an EMPTY class-admin string here. Column admins
	// must not acquire a new global role or secret requirement by substitution.
	p.NeedSecret = column.TopicID != "" && column.TopicID != "0" && userid != "0" && strings.Contains("|00|01|03|04|", "|"+role+"|")
	p.Secret = column.TopicID
	p.ChargeText = strings.Split(NativeForumReplyPart(column.SmallImg, 36)+",", ",")[0]
	var err error
	for _, item := range []struct {
		slot   int
		target *int64
	}{{26, &p.Minimum}, {32, &p.Maximum}} {
		text, e := NativeForumReplyNumeric(NativeForumReplyPart(column.SmallImg, item.slot), "0")
		if e != nil {
			return p, e
		}
		if item.slot == 32 {
			p.MaximumText = text
		} else {
			p.MinimumText = text
		}
		*item.target, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
		if err != nil {
			return p, err
		}
	}
	text, err := NativeForumReplyNumeric(NativeForumReplyPart(site.Version, 15), "0")
	if err != nil {
		return p, err
	}
	p.RegistrationMinutes, err = legacy.ParseCLRInt64ZhCN(legacy.TextFromString(text))
	if err != nil {
		return p, err
	}
	p.Order, err = NativeForumReplyNumeric(NativeForumReplyPart(column.SmallImg, 43), "0")
	if err != nil {
		return p, err
	}
	p.ShowAjaxText, err = NativeForumReplyNumeric(NativeForumReplyPart(column.SmallImg, 47), "0")
	return p, err
}

// These decisions retain Trim-only length checks but compare/store the original
// untrimmed filtered CLR units. SQL guards follow later in the original order.
func NativeForumReplyContentDecision(p NativeForumReplyPolicy, content, previous legacy.Text, indexOf WAPCultureIndexOf) (string, error) {
	if content == nil || indexOf == nil {
		return "", ErrNativeForumReply
	}
	length := int64(len(content.Trim()))
	if length < p.Minimum {
		return "NULL", nil
	}
	if (p.Maximum != 0 || p.MaximumText != "" && p.MaximumText != "0") && length > p.Maximum {
		return "TITLEMAX", nil
	}
	index, err := indexOf(content, legacy.TextFromString("$("))
	if err != nil {
		return "", err
	}
	if index >= 0 {
		return "ERR_FORMAT", nil
	}
	if previous != nil && slices.Equal(content, previous) {
		return "REPEAT", nil
	}
	return "", nil
}

type NativeForumReplyGift struct{ Total, ReplyGift int64 }

func NativeForumReplyGiftBeforeInsert(reShow, freeMoney, freeLeft, replyCount int64, rule string, hasToday func() (bool, error)) (NativeForumReplyGift, error) {
	var out NativeForumReplyGift
	if hasToday == nil {
		return out, ErrNativeForumReply
	}
	if reShow > 0 {
		seen, err := hasToday()
		if err != nil {
			return out, err
		}
		if !seen {
			out.Total = reShow
		}
	}
	if freeMoney <= 0 {
		return out, nil
	}
	parts := strings.Split(rule, "_")
	if len(parts) < 2 {
		return out, ErrNativeForumReply
	}
	floors, amounts := strings.Split(parts[0], "|"), strings.Split(parts[1], "|")
	if len(floors) == 1 {
		if freeLeft > 0 {
			seen, err := hasToday()
			if err != nil {
				return out, err
			}
			if !seen {
				amount, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(amounts[0]))
				if err != nil {
					return out, err
				}
				if freeLeft > amount {
					out.ReplyGift = amount
				} else {
					out.ReplyGift = freeLeft
				}
				out.Total += out.ReplyGift
			}
		}
	} else {
		for i, floor := range floors {
			n, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(floor))
			if err != nil {
				return out, err
			}
			if replyCount+1 == n {
				if i >= len(amounts) {
					return out, ErrNativeForumReply
				}
				amount, err := legacy.ParseCLRInt64ZhCN(legacy.TextFromString(amounts[i]))
				if err != nil {
					return out, err
				}
				out.Total += amount
				out.ReplyGift = amount
			}
		}
	}
	return out, nil
}

type NativeForumReplyReward struct{ BaseMoney, BaseExperience, TotalMoney, MoneyPercent, ExperiencePercent, MoneyDelta, ExperienceDelta int64 }

// Called after reply INSERT, post counter and notices, just like latest add.
func NativeForumReplyRewardAfterNotices(site SiteInfo, column ClassInfo, idname string, gift int64) (NativeForumReplyReward, error) {
	var out NativeForumReplyReward
	money, err := NativeForumReplyNumeric(NativeForumReplyPart(site.MoneyRegular, 1), "0")
	if err != nil {
		return out, err
	}
	expr, err := NativeForumReplyNumeric(NativeForumReplyPart(site.LvlRegular, 1), "0")
	if err != nil {
		return out, err
	}
	overrides := strings.Split(NativeForumReplyPart(column.SmallImg, 36)+",", ",")
	for i, target := range []*string{&money, &expr} {
		ok, err := legacy.CLRIsNumericZhCN(legacy.TextFromString(strings.ReplaceAll(overrides[i], "-", "")))
		if err != nil {
			return out, err
		}
		if ok {
			*target = overrides[i]
		}
	}
	parse := func(value string) (int64, error) { return legacy.ParseCLRInt64ZhCN(legacy.TextFromString(value)) }
	out.BaseMoney, err = parse(money)
	if err != nil {
		return out, err
	}
	out.BaseExperience, err = parse(expr)
	if err != nil {
		return out, err
	}
	out.TotalMoney = out.BaseMoney + gift
	percent := strings.Split(idname+"___", "_")
	p0, err := NativeForumReplyNumeric(percent[1], "0")
	if err != nil {
		return out, err
	}
	p1, err := NativeForumReplyNumeric(percent[2], "0")
	if err != nil {
		return out, err
	}
	n0, err := parse(p0)
	if err != nil {
		return out, err
	}
	n1, err := parse(p1)
	if err != nil {
		return out, err
	}
	out.MoneyPercent = out.TotalMoney * n0 / 100
	out.ExperiencePercent = out.BaseExperience * n1 / 100
	c0, err := NativeForumReplyNumeric(NativeForumReplyPart(site.Version, 61), "1000")
	if err != nil {
		return out, err
	}
	c1, err := NativeForumReplyNumeric(NativeForumReplyPart(site.Version, 62), "1000")
	if err != nil {
		return out, err
	}
	cap0, err := parse(c0)
	if err != nil {
		return out, err
	}
	cap1, err := parse(c1)
	if err != nil {
		return out, err
	}
	if out.MoneyPercent > cap0 {
		out.MoneyPercent = cap0
	}
	if out.ExperiencePercent > cap1 {
		out.ExperiencePercent = cap1
	}
	out.MoneyDelta = out.TotalMoney + out.MoneyPercent
	out.ExperienceDelta = out.BaseExperience + out.ExperiencePercent
	return out, nil
}

func NativeForumReplyExpandFaces(content, configuration string) string {
	parts := strings.Split(configuration, "_")
	if len(parts) < 2 {
		return content
	}
	names, images := strings.Split(parts[0], "|"), strings.Split(parts[1], "|")
	// Original catches partial mismatched-array expansion; earlier replacements
	// survive. The standalone face request value is read but never prepended.
	for i, image := range images {
		if i >= len(names) {
			break
		}
		content = strings.ReplaceAll(content, "/"+names[i]+" ", "[img]/bbs/face/"+image+"[/img]")
	}
	return content
}

func NativeForumReplyQuote(content, nickname string, siteid, userid, floor int64) string {
	if end := strings.LastIndex(content, ">"); end > 0 {
		content = content[end+1:]
	}
	return "<div class=\"huifu\">@<a href=\"/bbs/userinfo.html?siteid=" + strconv.FormatInt(siteid, 10) + "&amp;touserid=" + strconv.FormatInt(userid, 10) + "\">" + nickname + "</a>\uff1a" + content + "<span class=\"right\">#" + strconv.FormatInt(floor, 10) + "</span></div>"
}

var NativeForumReplyMentionPattern = regexp.MustCompile(`@([0-9a-zA-Z\x{4e00}-\x{9fa5}_-]+)`)
var nativeForumReplyShowHTML = regexp.MustCompile(`(?s)(\[showhtml\])(.*?)(\[/showhtml\])`)

func NativeForumReplyProtectShowHTML(content string, birth func() error) (string, error) {
	if strings.Index(content, "[/showhtml]") <= 0 {
		return content, nil
	}
	if birth == nil {
		return "", ErrNativeForumReply
	}
	if err := birth(); err != nil {
		return "", err
	}
	matches := nativeForumReplyShowHTML.FindAllStringSubmatch(content, -1)
	for _, match := range matches {
		replacement := strings.NewReplacer("[", "\uff3b", "]", "\uff3d").Replace(match[2])
		replacement = strings.ReplaceAll(replacement, "\uff3bbr\uff3d", "[br]")
		replacement = strings.ReplaceAll(replacement, "\u2019", "'")
		content = NativeForumReplyRegexReplace(nativeForumReplyShowHTML, content, "[showhtml]"+replacement+"[/showhtml]", 1)
	}
	return content + "[next]", nil
}
