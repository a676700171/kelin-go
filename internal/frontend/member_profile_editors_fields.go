package frontend

import "strconv"

type memberEditorOption struct{ Value, Label string }
type memberEditorField struct {
	Name, Label, Type, Value, Suffix, Hint, Class string
	MaxLength, Rows                               int
	BreakBefore                                   bool
	Options                                       []memberEditorOption
}

func memberEditorInput(name, label, value string, max int) memberEditorField {
	return memberEditorField{Name: name, Label: label, Type: "text", Value: value, MaxLength: max}
}
func memberEditorSelect(name, label, current, suffix string, options ...string) memberEditorField {
	field := memberEditorField{Name: name, Label: label, Suffix: suffix, Options: []memberEditorOption{{current, current}}}
	for _, option := range options {
		field.Options = append(field.Options, memberEditorOption{option, option})
	}
	return field
}
func memberEditorFields(kind MemberProfileEditorKind, form *MemberProfileEditorForm, text bool) []memberEditorField {
	switch kind {
	case MemberEditorPassword:
		return []memberEditorField{
			{Name: "txtoldPW", Label: "\u539f\u5bc6\u7801\uff1a", Type: "password", MaxLength: 50, Class: "txt", BreakBefore: true},
			{Name: "txtnewPW", Label: "\u65b0\u5bc6\u7801\uff1a", Type: "password", MaxLength: 50, Class: "txt", BreakBefore: true},
			{Name: "txtrePW", Label: "\u786e\u8ba4\u65b0\u5bc6\u7801\uff1a", Type: "password", MaxLength: 50, Class: "txt", BreakBefore: true},
		}
	case MemberEditorNickname:
		return []memberEditorField{{Name: "tonickname", Label: "\u65b0\u6635\u79f0\uff1a", Type: "text", Value: form.Nickname.Nickname, MaxLength: 50, Class: "txt", BreakBefore: true, Hint: "(1-" + strconv.Itoa(form.Nickname.MaxCharacters) + "\u5b57\u5185)"}}
	case MemberEditorSignature:
		return []memberEditorField{{Name: "remark", Label: "\u6211\u7684\u4e2a\u6027\u7b7e\u540d\uff1a", Type: "text", Value: form.Signature.Remark, Class: "txt", BreakBefore: true, Hint: "(0-" + strconv.Itoa(form.Signature.MaxCharacters) + "\u5b57\u5185)"}}
	case MemberEditorCard:
		v := form.Card
		maxCompany, maxSale := 150, 50
		if text {
			maxCompany, maxSale = 100, 0
		}
		fields := []memberEditorField{
			memberEditorInput("ltd", "\u516c\u53f8\u5168\u79f0\uff1a", v.Company, maxCompany),
			memberEditorInput("realname", "\u59d3\u540d\uff1a", v.RealName, 50),
			memberEditorInput("zhiye", "\u804c\u52a1\uff1a", v.Occupation, 50),
			memberEditorInput("mobile", "\u624b\u673a\uff1a", v.Mobile, 50),
			memberEditorInput("tel", "\u7535\u8bdd\uff1a", v.Telephone, 50),
			memberEditorInput("email", "Email\uff1a", v.Email, 50),
			memberEditorInput("website", "\u7f51\u5740\uff1a", v.Website, 50),
			memberEditorInput("address", "\u5730\u5740\uff1a", v.Address, 50),
			memberEditorInput("post", "\u90ae\u7f16\uff1a", v.PostalCode, 50),
			memberEditorInput("sale", "\u7ecf\u8425\u8303\u56f4\uff1a", v.BusinessScope, maxSale),
			memberEditorInput("nameid", "\u8eab\u4efd\u8bc1\u53f7\u7801\uff1a", v.IdentityNumber, 50),
			memberEditorInput("bank", "\u5f00\u6237\u94f6\u884c\uff1a", v.Bank, 50),
			memberEditorInput("cardnum", "\u94f6\u884c\u5e10\u53f7\uff1a", v.CardNumber, 50),
		}
		visibility := memberEditorSelect("ishidden", "\u662f\u5426\u516c\u5f00:", v.Hidden, "")
		visibility.Options = append(visibility.Options, memberEditorOption{"0", "0_\u662f"}, memberEditorOption{"1", "1_\u5426"})
		return append(fields, visibility)
	case MemberEditorFriends:
		v := form.Friends
		fields := []memberEditorField{
			memberEditorSelect("purpost", "\u4ea4\u53cb\u76ee\u7684:", v.Purpose, "", "\u6c42\u5e78\u798f", "\u6c42\u75bc\u7231", "\u6c42\u4ea4\u5f80", "\u6c42\u5e05\u54e5", "\u6c42\u7f8e\u5973", "\u6c42\u901b\u8857", "\u6c42\u5173\u6ce8", "\u6c42\u6253\u51fb", "\u6c42\u5173\u6ce8", "\u6c42\u7c89\u4e1d", "\u6c42\u540c\u57ce", "\u6c42\u7ea6\u4f1a", "\u6c42\u804a\u5929"),
			memberEditorInput("name", "\u59d3\u540d:", v.Name, 0),
			memberEditorSelect("sex", "\u6027\u522b:", v.Sex, "", "\u7f8e\u5973", "\u5e05\u54e5"),
			memberEditorInput("age", "\u5e74\u9f84:", v.Age, 0),
			memberEditorInput("cm", "\u8eab\u9ad8(CM):", v.Height, 0),
			memberEditorInput("kg", "\u4f53\u91cd(KG):", v.Weight, 0),
			memberEditorInput("city", "\u57ce\u5e02:", v.City, 0),
		}
		year := memberEditorSelect("Y", "\u751f\u65e5:", v.Year, "")
		for i := 2011; i > 1960; i-- {
			year.Options = append(year.Options, memberEditorOption{strconv.Itoa(i), strconv.Itoa(i)})
		}
		month := memberEditorSelect("M", "", v.Month, "\u6708")
		for i := 1; i < 13; i++ {
			month.Options = append(month.Options, memberEditorOption{strconv.Itoa(i), strconv.Itoa(i)})
		}
		day := memberEditorSelect("D", "", v.Day, "\u65e5")
		for i := 1; i < 32; i++ {
			day.Options = append(day.Options, memberEditorOption{strconv.Itoa(i), strconv.Itoa(i)})
		}
		fields = append(fields, year, month, day,
			memberEditorSelect("nation", "\u6c11\u65cf:", v.Nation, "", "\u6c49\u65cf", "\u58ee\u65cf", "\u6ee1\u65cf", "\u56de\u65cf", "\u82d7\u65cf", "\u5176\u4ed6\u6c11\u65cf"),
			memberEditorSelect("star", "\u661f\u5ea7:", v.Star, "\u5ea7", "\u6c34\u74f6", "\u53cc\u9c7c", "\u767d\u7f8a", "\u53cc\u5b50", "\u5de8\u87f9", "\u72ee\u5b50", "\u91d1\u725b", "\u5904\u5973", "\u5929\u79e4", "\u5929\u874e", "\u5c04\u624b", "\u6469\u7faf"),
			memberEditorSelect("blood", "\u8840\u578b:", v.Blood, "\u578b", "A", "B", "O", "AB", "\u672a\u77e5"),
			memberEditorSelect("education", "\u5b66\u5386:", v.Education, "", "\u5c0f\u5b66", "\u521d\u4e2d", "\u9ad8\u4e2d", "\u4e2d\u4e13", "\u5927\u4e13", "\u672c\u79d1", "\u672c\u79d1\u4ee5\u4e0a"),
			memberEditorSelect("profession", "\u804c\u4e1a:", v.Profession, "", "\u5728\u6821\u5b66\u751f", "\u81ea\u7531\u804c\u4e1a\u8005", "\u751f\u4ea7/\u52a0\u5de5/\u5236\u9020", "\u673a\u68b0/\u5316\u5de5/\u80fd\u6e90", "\u9500\u552e/\u5546\u52a1/\u91c7\u8d2d", "\u6b66\u8b66/\u8b66\u5bdf/\u519b\u4eba", "\u9910\u996e/\u65c5\u6e38", "\u533b\u7597/\u4fdd\u5065/\u7f8e\u5bb9", "\u8ba1\u7b97\u673a/\u901a\u4fe1/\u7535\u5b50", "\u4ed3\u50a8/\u7269\u6d41", "\u79c1\u8425\u4e1a\u4e3b", "\u5ba2\u6237\u670d\u52a1", "\u4eba\u4e8b/\u884c\u653f/\u8d22\u4f1a", "\u6587\u827a/\u4f53\u80b2/\u4f20\u5a92", "\u91d1\u878d/\u8bc1\u5238/\u4fdd\u9669", "\u519c/\u6797/\u7267/\u6e14\u4e1a", "\u6559\u80b2/\u79d1\u7814/\u6cd5\u5f8b", "\u521b\u610f/\u6587\u5b66/\u7ffb\u8bd1", "\u516c\u52a1\u5458/\u56fd\u5bb6\u5e72\u90e8", "\u822a\u7a7a\u670d\u52a1\u4e1a", "\u5f85\u4e1a/\u65e0\u4e1a/\u5931\u4e1a"),
			memberEditorSelect("monthpay", "\u6708\u85aa:", v.MonthlyPay, "", "1500\u4ee5\u4e0b", "1500-3000", "3000-5000", "5000-8000", "8000-10000", "10000\u4ee5\u4e0a"),
			memberEditorSelect("religion", "\u5b97\u6559:", v.Religion, "", "\u65e0\u795e\u8bba", "\u4f5b\u6559", "\u4f0a\u65af\u5170\u6559", "\u57fa\u7763\u6559", "\u9053\u6559", "\u5929\u4e3b\u6559", "\u5176\u4ed6\u5b97\u6559"),
			memberEditorInput("love", "\u7231\u597d:", v.Hobbies, 0),
			memberEditorSelect("nature", "\u6027\u683c:", v.Nature, "", "\u70ed\u60c5\u9633\u5149", "\u591a\u6101\u5584\u611f", "\u6210\u719f\u7a33\u91cd", "\u6e29\u67d4\u611f\u6027", "\u5e7d\u9ed8\u5f00\u6717", "\u5916\u51b7\u5185\u70ed", "\u6d3b\u6cfc\u53ef\u7231", "\u5c0f\u5b69\u5b50\u6c14"),
			memberEditorSelect("looks", "\u5916\u8c8c:", v.Looks, "", "\u7709\u6e05\u76ee\u79c0", "\u864e\u80cc\u718a\u8170", "\u5e05(\u7f8e)\u5f97\u4e0d\u660e\u663e", "\u9752\u6625\u65e0\u654c", "\u660e\u7738\u7693\u9f7f", "\u7350\u5934\u9f20\u76ee", "\u7a88\u7a95\u6dd1\u5973", "\u62ab\u5934\u6563\u53d1"),
			memberEditorSelect("marriage", "\u5a5a\u59fb\u72b6\u51b5:", v.Marriage, "", "\u672a\u5a5a", "\u5df2\u5a5a", "\u79bb\u5f02", "\u4e27\u5076"),
			memberEditorInput("qq", "QQ:", v.QQ, 0), memberEditorInput("email", "\u90ae\u7bb1:", v.Email, 0),
			memberEditorInput("speciality", "\u7279\u957f:", v.Speciality, 0), memberEditorInput("condition", "\u62e9\u53cb\u6761\u4ef6:", v.Conditions, 0),
			memberEditorInput("aphorism", "\u4eba\u751f\u683c\u8a00:", v.Aphorism, 0), memberEditorInput("loveclothes", "\u559c\u6b22\u670d\u9970:", v.Clothes, 0),
			memberEditorInput("lovestar", "\u559c\u6b22\u660e\u661f:", v.Celebrity, 0), memberEditorInput("loveanimal", "\u559c\u6b22\u52a8\u7269:", v.Animal, 0),
			memberEditorInput("lovefood", "\u559c\u6b22\u98df\u7269:", v.Food, 0), memberEditorInput("lovecolor", "\u559c\u6b22\u989c\u8272:", v.Color, 0),
			memberEditorInput("lovemusic", "\u559c\u6b22\u97f3\u4e50:", v.Music, 0),
			memberEditorField{Name: "other", Label: "\u5176\u5b83(\u652f\u6301UBB):", Type: "textarea", Value: v.Other, Rows: 5, BreakBefore: true},
		)
		return fields
	}
	return nil
}
