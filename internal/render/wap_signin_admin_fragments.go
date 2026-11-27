package render

// Original F literal slots; no HTML encoding or normalized form markup.
func signinAdminFormFragments(raw bool, mod string) []string {
	if raw {
		switch mod {
		case "InfoSet":
			return []string{
				"\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e<br />\u7ad9\u70b9\u540d\u79f0\uff1a<br /><input type=\"text\" name=\"Sitename\" value=\"",
				"\" /><br />\u8868\u60c5\u8bbe\u7f6e\uff1a<br /><input type=\"text\" name=\"face\" value=\"",
				"\" /><br/>(\u683c\u5f0f:\u8bf4\u660e1|\u8bf4\u660e2_\u56fe\u72471|\u56fe\u72472)<br />\u968f\u673a\u663e\u793a\u95ee\u5019\u8bed(\" | \"\u5206\u9694)\uff1a<br /><input type=\"text\" name=\"Greetings\" value=\"",
				"\" /><br /><br />\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br /><input type=\"password\" name=\"password\" value=\"\" /><br /><anchor><go href=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\" accept-charset=\"utf-8\"><postfield name=\"Sitename\" value=\"$(Sitename)\" /><postfield name=\"face\" value=\"$(face)\" /><postfield name=\"Greetings\" value=\"$(Greetings)\" /><postfield name=\"DLLKEY\" value=\"888\" /><postfield name=\"password\" value=\"$(password)\" /><postfield name=\"Mod\" value=\"",
				"\" /></go>\u63d0\u4ea4\u4fee\u6539</anchor><br />----------",
			}
		case "CoinSet":
			return []string{
				"\u7b7e\u5230\u9001\u5e01\u8bbe\u7f6e<br />\u5956\u52b1\u5e01\u521d\u59cb\u503c\uff1a<br /><input type=\"text\" name=\"coin\" value=\"",
				"\" format=\"*N\" /><br />\u5956\u52b1\u7ecf\u9a8c\u521d\u59cb\u503c\uff1a<br /><input type=\"text\" name=\"experience\" value=\"",
				"\" format=\"*N\" /><br />\u6bcf\u65e5\u9001\u5e01\u9012\u589e\u7684\u500d\u6570\uff1a<br /><input type=\"text\" name=\"CoinIncrease\" value=\"",
				"\" /><br />\u6bcf\u65e5\u7ecf\u9a8c\u9012\u589e\u7684\u500d\u6570\uff1a<br /><input type=\"text\" name=\"ExperienceIncrease\" value=\"",
				"\" /><br />\u6700\u9ad8\u9012\u589e\u5929\u6570\uff1a<br /><input type=\"text\" name=\"ALLCoinIncrease\" value=\"",
				"\" format=\"*N\" /><br />\u9996\u6b21\u7b7e\u5230\u9001\u51e0\u500d\u5e01\uff1a<br /><input type=\"text\" name=\"FirstSigninCoin\" value=\"",
				"\" format=\"*N\" /><br />\u9996\u6b21\u7b7e\u5230\u9001\u51e0\u500d\u7ecf\u9a8c\uff1a<br /><input type=\"text\" name=\"FirstSigninExperience\" value=\"",
				"\" format=\"*N\" /><br />\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u9001\u51e0\u500d\u5e01\uff1a<br /><input type=\"text\" name=\"ALLFirstSigninCoin\" value=\"",
				"\" format=\"*N\" /><br />\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u9001\u51e0\u500d\u7ecf\u9a8c\uff1a<br /><input type=\"text\" name=\"ALLFirstSigninExperience\" value=\"",
				"\" format=\"*N\" /><br />\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br /><input type=\"password\" name=\"password\" value=\"\" /><br /><anchor><go href=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\" accept-charset=\"utf-8\"><postfield name=\"coin\" value=\"$(coin)\" /><postfield name=\"experience\" value=\"$(experience)\" /><postfield name=\"CoinIncrease\" value=\"$(CoinIncrease)\" /><postfield name=\"ExperienceIncrease\" value=\"$(ExperienceIncrease)\" /><postfield name=\"ALLCoinIncrease\" value=\"$(ALLCoinIncrease)\" /><postfield name=\"FirstSigninCoin\" value=\"$(FirstSigninCoin)\" /><postfield name=\"FirstSigninExperience\" value=\"$(FirstSigninExperience)\" /><postfield name=\"ALLFirstSigninCoin\" value=\"$(ALLFirstSigninCoin)\" /><postfield name=\"ALLFirstSigninExperience\" value=\"$(ALLFirstSigninExperience)\" /><postfield name=\"password\" value=\"$(password)\" /><postfield name=\"Mod\" value=\"",
				"\" /></go>\u63d0\u4ea4\u4fee\u6539</anchor><br />----------",
			}
		case "OtherSet":
			return []string{
				"\u5176\u4ed6\u5c5e\u6027\u8bbe\u7f6e<br />\u53d1\u8868\u5fc3\u60c5\u5b57\u6570\u4e0a\u9650\uff1a<br /><input type=\"text\" name=\"SigninCap\" value=\"",
				"\"  format=\"*N\" /><br />\u53d1\u8868\u5fc3\u60c5\u5b57\u6570\u4e0b\u9650\uff1a<br /><input type=\"text\" name=\"SigninFloor\" value=\"",
				"\" format=\"*N\" /><br />\u9996\u9875\u5c55\u793a\u6700\u65b0\u7b7e\u5230\u6570\u91cf\uff1a<br /><input type=\"text\" name=\"NewSigninTop\" value=\"",
				"\" format=\"*N\" /><br />\u9996\u9875\u5c55\u793a\u7b7e\u5230\u6392\u884c\u6570\u91cf\uff1a<br /><input type=\"text\" name=\"StarSigninTop\" value=\"",
				"\" format=\"*N\" /><br />\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br /><input type=\"password\" name=\"password\" value=\"\" /><br /><anchor><go href=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\" accept-charset=\"utf-8\"><postfield name=\"SigninCap\" value=\"$(SigninCap)\" /><postfield name=\"SigninFloor\" value=\"$(SigninFloor)\" /><postfield name=\"NewSigninTop\" value=\"$(NewSigninTop)\" /><postfield name=\"StarSigninTop\" value=\"$(StarSigninTop)\" /><postfield name=\"password\" value=\"$(password)\" /><postfield name=\"Mod\" value=\"",
				"\" /></go>\u63d0\u4ea4\u4fee\u6539</anchor><br />----------",
			}
		case "index":
			return []string{
				"\u53c2\u6570\u8bbe\u7f6e<br /><a href=\"Signin.aspx?Action=Admin&amp;Mod=InfoSet&amp;siteid=",
				"&amp;sid=",
				"\">\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e</a><br /><a href=\"Signin.aspx?Action=Admin&amp;Mod=CoinSet&amp;siteid=",
				"&amp;sid=",
				"\">\u7b7e\u5230\u9001\u5e01\u8bbe\u7f6e</a><br /><a href=\"Signin.aspx?Action=Admin&amp;Mod=OtherSet&amp;siteid=",
				"&amp;sid=",
				"\">\u5176\u4ed6\u5c5e\u6027\u8bbe\u7f6e</a><br />----------",
			}
		}
	} else {
		switch mod {
		case "InfoSet":
			return []string{
				"<div class=\"title\">\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e</div><div class=\"content\"><form name=\"f\" action=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\">\u7ad9\u70b9\u540d\u79f0\uff1a<br/><input type=\"text\" name=\"Sitename\" value=\"",
				"\" /><br/>\u8868\u60c5\u8bbe\u7f6e\uff1a<br/><input type=\"text\" name=\"face\" value=\"",
				"\" /><br/>(\u683c\u5f0f:\u8bf4\u660e1|\u8bf4\u660e2_\u56fe\u72471|\u56fe\u72472)<br/>\u968f\u673a\u663e\u793a\u95ee\u5019\u8bed(\" | \"\u5206\u9694)\uff1a<br/><input type=\"text\" name=\"Greetings\" value=\"",
				"\" /><br/><input type=\"hidden\" name=\"DLLKEY\" value=\"888\" /><br/>\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br/><input type=\"password\" name=\"password\" value=\"\" /><br/><input type=\"hidden\" name=\"Mod\" value=\"",
				"\"/><input type=\"submit\" name=\"submit\" value=\"\u63d0\u4ea4\u4fee\u6539\" /></form></div>",
			}
		case "CoinSet":
			return []string{
				"<div class=\"title\">\u7b7e\u5230\u9001\u5e01\u8bbe\u7f6e</div><div class=\"content\"><form name=\"f\" action=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\">\u5956\u52b1\u5e01\u521d\u59cb\u503c\uff1a<br/><input type=\"text\" name=\"coin\" value=\"",
				"\" /><br/>\u5956\u52b1\u7ecf\u9a8c\u521d\u59cb\u503c\uff1a<br/><input type=\"text\" name=\"experience\" value=\"",
				"\" /><br/>\u6bcf\u65e5\u9001\u5e01\u9012\u589e\u7684\u500d\u6570\uff1a<br/><input type=\"text\" name=\"CoinIncrease\" value=\"",
				"\" /><br/>\u6bcf\u65e5\u7ecf\u9a8c\u9012\u589e\u7684\u500d\u6570\uff1a<br/><input type=\"text\" name=\"ExperienceIncrease\" value=\"",
				"\" /><br/>\u6700\u9ad8\u9012\u589e\u5929\u6570\uff1a<br/><input type=\"text\" name=\"ALLCoinIncrease\" value=\"",
				"\" /><br/>\u9996\u6b21\u7b7e\u5230\u9001\u51e0\u500d\u5e01\uff1a<br/><input type=\"text\" name=\"FirstSigninCoin\" value=\"",
				"\" /><br/>\u9996\u6b21\u7b7e\u5230\u9001\u51e0\u500d\u7ecf\u9a8c\uff1a<br/><input type=\"text\" name=\"FirstSigninExperience\" value=\"",
				"\" /><br/>\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u9001\u51e0\u500d\u5e01\uff1a<br/><input type=\"text\" name=\"ALLFirstSigninCoin\" value=\"",
				"\" /><br/>\u6bcf\u65e5\u7b2c\u4e00\u4e2a\u7b7e\u5230\u9001\u51e0\u500d\u7ecf\u9a8c\uff1a<br/><input type=\"text\" name=\"ALLFirstSigninExperience\" value=\"",
				"\" /><br/>\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br/><input type=\"password\" name=\"password\" value=\"\" /><br/><input type=\"hidden\" name=\"Mod\" value=\"",
				"\"/><input type=\"submit\" name=\"submit\" value=\"\u63d0\u4ea4\u4fee\u6539\" /></form></div>",
			}
		case "OtherSet":
			return []string{
				"<div class=\"title\">\u5176\u4ed6\u5c5e\u6027\u8bbe\u7f6e</div><div class=\"content\"><form name=\"f\" action=\"Signin.aspx?Action=Admin&amp;Mod=",
				"&amp;siteid=",
				"&amp;sid=",
				"\" method=\"post\">\u53d1\u8868\u5fc3\u60c5\u5b57\u6570\u4e0a\u9650\uff1a<br/><input type=\"text\" name=\"SigninCap\" value=\"",
				"\" /><br/>\u53d1\u8868\u5fc3\u60c5\u5b57\u6570\u4e0b\u9650\uff1a<br/><input type=\"text\" name=\"SigninFloor\" value=\"",
				"\" /><br/>\u9996\u9875\u5c55\u793a\u6700\u65b0\u7b7e\u5230\u6570\u91cf\uff1a<br/><input type=\"text\" name=\"NewSigninTop\" value=\"",
				"\" /><br/>\u9996\u9875\u5c55\u793a\u7b7e\u5230\u6392\u884c\u6570\u91cf\uff1a<br/><input type=\"text\" name=\"StarSigninTop\" value=\"",
				"\" /><br/>\u8bf7\u8f93\u5165\u60a8\u7684\u5bc6\u7801<br/><input type=\"password\" name=\"password\" value=\"\" /><br/><input type=\"hidden\" name=\"Mod\" value=\"",
				"\"/><input type=\"submit\" name=\"submit\" value=\"\u63d0\u4ea4\u4fee\u6539\" /></form></div>",
			}
		case "index":
			return []string{
				"<div class=\"title\">\u53c2\u6570\u8bbe\u7f6e</div><div class=\"content\"><a href=\"Signin.aspx?Action=Admin&amp;Mod=InfoSet&amp;siteid=",
				"&amp;sid=",
				"\">\u57fa\u672c\u4fe1\u606f\u8bbe\u7f6e</a><br/><a href=\"Signin.aspx?Action=Admin&amp;Mod=CoinSet&amp;siteid=",
				"&amp;sid=",
				"\">\u7b7e\u5230\u9001\u5e01\u8bbe\u7f6e</a><br/><a href=\"Signin.aspx?Action=Admin&amp;Mod=OtherSet&amp;siteid=",
				"&amp;sid=",
				"\">\u5176\u4ed6\u5c5e\u6027\u8bbe\u7f6e</a></div>",
			}
		}
	}
	return nil
}
