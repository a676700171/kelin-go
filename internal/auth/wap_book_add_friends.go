package auth

import "kelin-go/internal/legacy"

type WAPBookAddFriendsSteps struct {
	NewBLL     func(legacy.Text) (any, error)
	GetModel   func(any, int64, int64) (*WAPUserInfoModel, error)
	UserNumber func(any, string) (int64, error)
	UserText   func(any, string) (legacy.Text, error)
	InfoText   func(*WAPUserInfoModel, string) (legacy.Text, error)
	IndexOf    WAPCultureIndexOf
}

// The original ignores both method arguments and reads its saved page models
// again after constructing user_Info_BLL. Keep that ordering and title mutation.
func GetWAPBookAddFriends(s *WAPBookAddState, userID, siteID int64, p WAPBookAddFriendsSteps) (result legacy.Text, err error) {
	defer func() {
		if r := recover(); r != nil {
			if failure, ok := r.(wapBookAddFailure); ok {
				result, err = nil, failure.err
			} else {
				panic(r)
			}
		}
	}()
	if s == nil || s.WAPLoadBodyState == nil {
		return nil, legacy.ErrCLRNullString
	}
	if p.NewBLL == nil || p.GetModel == nil || p.UserNumber == nil {
		return nil, wapBookAddPending("getUserInfoFriends BLL/model")
	}
	bll := addMust(p.NewBLL(s.InstanceName))
	userID = addMust(p.UserNumber(s.User, "userid"))
	siteID = addMust(p.UserNumber(s.Site, "siteid"))
	if wapNullModelReference(bll) {
		return nil, legacy.ErrCLRNullString
	}
	model := addMust(p.GetModel(bll, userID, siteID))
	t, cat := legacy.TextFromString, concatWAPGateText
	if model == nil {
		return t("\u8bf7\u5148\u5b8c\u5584\u4ea4\u53cb\u8d44\u6599\uff01"), nil
	}
	text := func(name string) legacy.Text {
		if p.InfoText != nil {
			return addMust(p.InfoText(model, name))
		}
		return addMust(WAPUserInfoModelText(model, name))
	}
	s.BookTitle = cat(text("purpost"), t("\uff3b"), text("name"), t("/"), text("age"), t("/"), text("sex"), t("/"), text("marriage"), t("\uff3d"))
	if p.UserText == nil || p.IndexOf == nil {
		return nil, wapBookAddPending("getUserInfoFriends headimg")
	}
	head := addMust(p.UserText(s.User, "headimg"))
	index := addMust(p.IndexOf(head, t("/")))
	body := legacy.Text{}
	if index < 0 {
		body = cat(t("[img]"), s.HTTPStart, t("bbs/head/"), addMust(p.UserText(s.User, "headimg")), t("[/img]\n"))
	} else {
		body = cat(t("[img]"), s.HTTPStart, addMust(p.UserText(s.User, "headimg")), t("[/img]\n"))
	}
	line := func(label, name, suffix string) { body = cat(body, t(label), text(name), t(suffix)) }
	line("\u3010\u4ea4\u53cb\u76ee\u7684\u3011:", "purpost", "\n")
	line("\u3010\u59d3\u540d\u3011:", "name", "\n")
	line("\u3010\u6027\u522b\u3011:", "sex", "\n")
	line("\u3010\u5e74\u9f84\u3011:", "age", "\n")
	line("\u3010\u8eab\u9ad8\u3011:", "CM", "CM\n")
	line("\u3010\u4f53\u91cd\u3011:", "KG", "KG\n")
	line("\u3010\u57ce\u5e02\u3011:", "city", "\n")
	birthday := splitUnits(cat(text("birthday"), t("---")), '-')
	body = cat(body, t("\u3010\u751f\u65e5\u3011:"), birthday[0], t("-"), birthday[1], t("-"), birthday[2], t("\n"))
	for _, field := range []struct{ label, name, suffix string }{
		{"\u3010\u6c11\u65cf\u3011:", "nation", "\n"}, {"\u3010\u661f\u5ea7\u3011:", "star", "\n"}, {"\u3010\u8840\u578b\u3011:", "blood", "\u578b\n"},
		{"\u3010\u5b66\u5386\u3011:", "education", "\n"}, {"\u3010\u804c\u4e1a\u3011:", "profession", "\n"}, {"\u3010\u6708\u85aa\u3011:", "monthpay", "\n"},
		{"\u3010\u5b97\u6559\u3011:", "religion", "\n"}, {"\u3010\u7231\u597d\u3011:", "love", "\n"}, {"\u3010\u6027\u683c\u3011:", "nature", "\n"},
		{"\u3010\u5916\u8c8c\u3011:", "looks", "\n"}, {"\u3010\u5a5a\u59fb\u3011:", "marriage", "\n"}, {"\u3010QQ\u3011:", "QQ", "\n"},
		{"\u3010\u90ae\u7bb1\u3011:", "Email", "\n"}, {"\u3010\u7279\u957f\u3011:", "speciality", "\n"}, {"\u3010\u62e9\u53cb\u6761\u4ef6\u3011:", "condition", "\n"},
		{"\u3010\u4eba\u751f\u683c\u8a00\u3011:", "aphorism", "\n"}, {"\u3010\u559c\u6b22\u670d\u9970\u3011:", "loveClothes", "\n"}, {"\u3010\u559c\u6b22\u660e\u661f\u3011:", "loveStar", "\n"},
		{"\u3010\u559c\u6b22\u52a8\u7269\u3011:", "loveAnimal", "\n"}, {"\u3010\u559c\u6b22\u98df\u7269\u3011:", "loveFood", "\n"}, {"\u3010\u559c\u6b22\u989c\u8272\u3011:", "loveColor", "\n"},
		{"\u3010\u559c\u6b22\u97f3\u4e50\u3011:", "loveMusic", "\n"}, {"\u3010\u5176\u5b83\u3011:", "other", "\n"},
	} {
		line(field.label, field.name, field.suffix)
	}
	return body, nil
}
