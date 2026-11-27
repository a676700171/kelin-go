package frontend

type loginLabels struct {
	Title, Home, Login, Register, Search, Account, Password, Mode    string
	Automatic, Safe, Recover, RegisterSite, Success, Continue        string
	Explanation, EmptyUsername, EmptyPassword, UnknownUser           string
	WrongPassword, LockedUser, LimitReached                          string
	AutomaticCheckbox, EmailActivation, ConfigHint, QQLogin, WXLogin string
	WeixinUnconfigured, WeixinInstructions                           string
	PendingFeature                                                   string
}

func labelsFor(lang string) (loginLabels, string) {
	switch lang {
	case "0":
		return loginLabels{
			PendingFeature:    "\u6b64\u529f\u80fd\u5f85\u539f\u751f\u8fc1\u79fb",
			AutomaticCheckbox: "\u4e0b\u6b21\u81ea\u52a8\u767b\u5f55",
			EmailActivation:   "\u5982\u679c\u6ce8\u518c\u9700\u8981\u90ae\u7bb1\u9a8c\u8bc1\uff0c\u8bf7\u767b\u5f55\u90ae\u7bb1\u70b9\u51fb\u9a8c\u8bc1\u5730\u5740\u540e\u518d\u6765\u767b\u5f55\u3002",
			ConfigHint:        "\u5982\u679c\u603b\u662f\u8fdb\u5165\u767b\u5f55\u754c\u9762\uff0c\u8bf7\u8054\u7cfb\u7ad9\u957f\u5728\u7f51\u7ad9\u9ed8\u8ba4\u914d\u7f6e\u4e2d\u5c06[55].\u53c2\u6570\u4fdd\u5b58\u65b9\u5f0f\u9009[1]\u3002",
			QQLogin:           "QQ\u5e10\u53f7\u767b\u5f55", WXLogin: "WX\u5fae\u4fe1\u767b\u5f55",
			WeixinUnconfigured: "\u672c\u7ad9\u7ba1\u7406\u5458\u8fd8\u6ca1\u6709\u914d\u7f6e\u5fae\u4fe1\u516c\u5171\u5e10\u53f7\u3002",
			WeixinInstructions: "\u8bf7\u5728\u5fae\u4fe1\u52a0\u672c\u7ad9\u516c\u5171\u5e10\u53f7\uff1a%s \u6216 %s\uff0c\u5173\u6ce8\u540e\u81ea\u52a8\u6ce8\u518c\u6210\u4e3a\u4f1a\u5458\u3002\u66f4\u6539\u5bc6\u7801\u8bf7\u53d1\u9001\u201c\u5bc6\u7801+XXXX\u201d\uff0c\u67e5\u770b\u6ce8\u518c\u4fe1\u606f\u8bf7\u53d1\u9001\u201c\u5e10\u53f7\u201d\u3002",
			Title:              "\u767b\u5f55\u7f51\u7ad9", Home: "\u9996\u9875", Login: "\u767b \u5f55", Register: "\u514d\u8d39\u6ce8\u518c\u4f1a\u5458", Search: "\u641c\u7d22",
			Account: "\u7528\u6237ID / \u7528\u6237\u540d / \u624b\u673a\u53f7\u7801", Password: "\u5bc6\u7801", Mode: "\u767b\u5f55\u65b9\u5f0f",
			Automatic: "[1]\u4e0b\u6b21\u81ea\u52a8\u767b\u5f55(\u79fb\u52a8\u7f51\u7edc)", Safe: "[2]\u5b89\u5168\u767b\u5f55(WLan;\u7f51\u7ebf\u4e0a\u7f51)",
			Recover: "\u53d6\u56de\u5fd8\u8bb0\u5bc6\u7801", RegisterSite: "\u7533\u8bf7\u81ea\u52a9\u5efa\u7ad9", Success: "\u767b\u5f55\u6210\u529f\uff01", Continue: "\u7b49\u4e0d\u53ca\u4e86\uff0c\u9a6c\u4e0a\u8fdb\u5165",
			Explanation:   "\u9996\u6b21\u8bbf\u95ee\u8bf7\u5148\u6ce8\u518c\u3002\u81ea\u52a8\u767b\u5f55\u65b9\u5f0f\u4f1a\u5c06\u767b\u5f55\u4fe1\u606f\u653e\u5728\u5730\u5740\u4e2d\u7684 sid \u53c2\u6570\uff0c\u767b\u5f55\u540e\u53ef\u6536\u85cf\u4e66\u7b7e\uff0c\u8bf7\u52ff\u5411\u4ed6\u4eba\u5206\u4eab\u3002\u7535\u8111\u7248\u8bf7\u9009\u62e9\u5b89\u5168\u767b\u5f55\u3002",
			EmptyUsername: "\u7528\u6237ID/\u7528\u6237\u540d/\u624b\u673a\u53f7\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01", EmptyPassword: "\u5bc6\u7801\u4e0d\u80fd\u4e3a\u7a7a\uff01", UnknownUser: "\u7528\u6237\u4e0d\u5b58\u5728\uff01", WrongPassword: "\u5bc6\u7801\u9519\u8bef\uff01", LockedUser: "\u7528\u6237\u88ab\u9501\u5b9a\uff01", LimitReached: "\u767b\u5f55\u5931\u8d25\u6b21\u6570\u8d85\u8fc7%s\u6b21\uff0c\u8bf7\u660e\u5929\u518d\u6765\u3002",
		}, "zh-CN"
	case "1":
		return loginLabels{
			PendingFeature:    "\u6b64\u529f\u80fd\u5f85\u539f\u751f\u9077\u79fb",
			AutomaticCheckbox: "\u4e0b\u6b21\u81ea\u52d5\u767b\u9304", EmailActivation: "\u82e5\u8a3b\u518a\u9700\u8981\u90f5\u7bb1\u9a57\u8b49\uff0c\u8acb\u5148\u5728\u90f5\u7bb1\u4e2d\u9ede\u64ca\u9a57\u8b49\u5730\u5740\u3002",
			ConfigHint: "\u82e5\u7e3d\u662f\u9032\u5165\u767b\u9304\u754c\u9762\uff0c\u8acb\u806f\u7e6b\u7ad9\u9577\u5c07[55].\u53c3\u6578\u4fdd\u5b58\u65b9\u5f0f\u9078[1]\u3002",
			QQLogin:    "QQ\u5e33\u865f\u767b\u9304", WXLogin: "WX\u5fae\u4fe1\u767b\u9304", WeixinUnconfigured: "\u672c\u7ad9\u9084\u6c92\u6709\u914d\u7f6e\u5fae\u4fe1\u516c\u5171\u5e33\u865f\u3002",
			WeixinInstructions: "\u8acb\u5728\u5fae\u4fe1\u52a0\u672c\u7ad9\u516c\u5171\u5e33\u865f\uff1a%s \u6216 %s\uff0c\u95dc\u6ce8\u5f8c\u81ea\u52d5\u8a3b\u518a\u3002\u66f4\u6539\u5bc6\u78bc\u8acb\u767c\u9001\u300c\u5bc6\u78bc+XXXX\u300d\uff0c\u67e5\u770b\u8cc7\u8a0a\u8acb\u767c\u9001\u300c\u5e33\u865f\u300d\u3002",
			Title:              "\u767b\u9304\u7db2\u7ad9", Home: "\u9996\u9801", Login: "\u767b \u9304", Register: "\u514d\u8cbb\u8a3b\u518a\u6703\u54e1", Search: "\u641c\u5c0b",
			Account: "\u7528\u6236ID / \u7528\u6236\u540d / \u624b\u6a5f\u865f\u78bc", Password: "\u5bc6\u78bc", Mode: "\u767b\u9304\u65b9\u5f0f",
			Automatic: "[1]\u4e0b\u6b21\u81ea\u52d5\u767b\u9304(\u79fb\u52d5\u7db2\u8def)", Safe: "[2]\u5b89\u5168\u767b\u9304(WLan;\u7db2\u7dda\u4e0a\u7db2)",
			Recover: "\u53d6\u56de\u5fd8\u8a18\u5bc6\u78bc", RegisterSite: "\u7533\u8acb\u81ea\u52a9\u5efa\u7ad9", Success: "\u767b\u9304\u6210\u529f\uff01", Continue: "\u7b49\u4e0d\u53ca\u4e86\uff0c\u99ac\u4e0a\u9032\u5165",
			Explanation:   "\u9996\u6b21\u8a2a\u554f\u8acb\u5148\u8a3b\u518a\u3002\u81ea\u52d5\u767b\u9304\u65b9\u5f0f\u6703\u5c07\u767b\u9304\u8cc7\u8a0a\u653e\u5728\u5730\u5740\u4e2d\u7684 sid \u53c3\u6578\uff0c\u767b\u9304\u5f8c\u53ef\u6536\u85cf\u66f8\u7c64\uff0c\u8acb\u52ff\u5411\u4ed6\u4eba\u5206\u4eab\u3002\u96fb\u8166\u7248\u8acb\u9078\u64c7\u5b89\u5168\u767b\u9304\u3002",
			EmptyUsername: "\u7528\u6236ID/\u7528\u6236\u540d/\u624b\u6a5f\u865f\u78bc\u4e0d\u80fd\u70ba\u7a7a\uff01", EmptyPassword: "\u5bc6\u78bc\u4e0d\u80fd\u70ba\u7a7a\uff01", UnknownUser: "\u7528\u6236\u4e0d\u5b58\u5728\uff01", WrongPassword: "\u5bc6\u78bc\u932f\u8aa4\uff01", LockedUser: "\u7528\u6236\u88ab\u9396\u5b9a\uff01", LimitReached: "\u767b\u9304\u5931\u6557\u6b21\u6578\u8d85\u904e%s\u6b21\uff0c\u8acb\u660e\u5929\u518d\u4f86\u3002",
		}, "zh-TW"
	default:
		return loginLabels{
			PendingFeature:    "This feature is awaiting native migration",
			AutomaticCheckbox: "Automatic login next time", EmailActivation: "If email verification is required, activate the account using the link in your email before logging in.",
			ConfigHint: "If this login page keeps appearing, ask the site owner to select [1] for setting [55], parameter storage mode.", QQLogin: "Log in with QQ", WXLogin: "Log in with Weixin",
			WeixinUnconfigured: "The site has not configured a Weixin public account.", WeixinInstructions: "Follow the site's Weixin public account %s or %s to register. Send password+XXXX to change your password or account to view account information.",
			Title: "Log in", Home: "Home", Login: "Log in", Register: "Register", Search: "Search", Account: "User ID / username / mobile number", Password: "Password", Mode: "Login mode",
			Automatic: "[1] Automatic login (mobile network)", Safe: "[2] Secure login (WLAN / wired network)", Recover: "Recover password", RegisterSite: "Apply for a site", Success: "Login successful!", Continue: "Continue now",
			Explanation:   "Register first if this is your first visit. Automatic login includes login information in the sid URL parameter; bookmark it after login and do not share it. Use secure login on desktop.",
			EmptyUsername: "User ID / username / mobile number cannot be empty.", EmptyPassword: "Password cannot be empty.", UnknownUser: "User does not exist.", WrongPassword: "Incorrect password.", LockedUser: "User is locked.", LimitReached: "Login failures exceeded %s; please try tomorrow.",
		}, "en"
	}
}
