package repository

import "strings"

// Current metadata-only witness 5D2EFB86..., not command/save proof. The parent
// still supplies the exact freshly admitted DDL; runtime guards retain it.
const nativeMemberProfileCardDDL = "CREATE TABLE `wap_card` (\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `ltd` varchar(500) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `realname` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `nameID` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `zhiye` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `tel` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `mobile` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `email` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `website` varchar(100) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `address` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `post` varchar(20) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `sale` varchar(2000) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `bank` varchar(200) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `cardnum` varchar(50) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `addtime` datetime(3) DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  `ishidden` bigint NOT NULL DEFAULT '0',\n" +
	"  PRIMARY KEY (`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const nativeMemberProfileFriendsDDL = "CREATE TABLE `user_info` (\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `purpost` longtext COLLATE utf8mb4_bin,\n" +
	"  `name` longtext COLLATE utf8mb4_bin,\n" +
	"  `sex` longtext COLLATE utf8mb4_bin,\n" +
	"  `age` longtext COLLATE utf8mb4_bin,\n" +
	"  `CM` longtext COLLATE utf8mb4_bin,\n" +
	"  `KG` longtext COLLATE utf8mb4_bin,\n" +
	"  `city` longtext COLLATE utf8mb4_bin,\n" +
	"  `birthday` longtext COLLATE utf8mb4_bin,\n" +
	"  `nation` longtext COLLATE utf8mb4_bin,\n" +
	"  `star` longtext COLLATE utf8mb4_bin,\n" +
	"  `blood` longtext COLLATE utf8mb4_bin,\n" +
	"  `education` longtext COLLATE utf8mb4_bin,\n" +
	"  `profession` longtext COLLATE utf8mb4_bin,\n" +
	"  `monthpay` longtext COLLATE utf8mb4_bin,\n" +
	"  `religion` longtext COLLATE utf8mb4_bin,\n" +
	"  `love` longtext COLLATE utf8mb4_bin,\n" +
	"  `nature` longtext COLLATE utf8mb4_bin,\n" +
	"  `looks` longtext COLLATE utf8mb4_bin,\n" +
	"  `marriage` longtext COLLATE utf8mb4_bin,\n" +
	"  `QQ` longtext COLLATE utf8mb4_bin,\n" +
	"  `Email` longtext COLLATE utf8mb4_bin,\n" +
	"  `speciality` longtext COLLATE utf8mb4_bin,\n" +
	"  `condition` longtext COLLATE utf8mb4_bin,\n" +
	"  `aphorism` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveClothes` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveStar` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveAnimal` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveFood` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveColor` longtext COLLATE utf8mb4_bin,\n" +
	"  `loveMusic` longtext COLLATE utf8mb4_bin,\n" +
	"  `other` longtext COLLATE utf8mb4_bin,\n" +
	"  `bgimage` varchar(100) COLLATE utf8mb4_bin DEFAULT NULL,\n" +
	"  `ding` bigint DEFAULT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  UNIQUE KEY `PK_user_info` (`siteid`,`userid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

// Keep the raw captured schema for exact runtime rereads; only these full
// constructor witnesses admit the actual redundant charset spelling.
func nativeMemberProfileAuxiliaryDDLMatches(kind, observed string) bool {
	var expected string
	switch kind {
	case "card":
		expected = nativeMemberProfileCardDDL
	case "friends":
		expected = nativeMemberProfileFriendsDDL
	default:
		return false
	}
	lines := strings.Split(strings.ReplaceAll(observed, "\r\n", "\n"), "\n")
	for i, line := range lines {
		prefix, suffix, ok := strings.Cut(line, " CHARACTER SET utf8mb4 COLLATE utf8mb4_bin")
		if !ok {
			continue
		}
		allowed := false
		if kind == "card" {
			switch prefix {
			case "  `ltd` varchar(500)", "  `realname` varchar(50)", "  `nameID` varchar(20)",
				"  `zhiye` varchar(50)", "  `tel` varchar(50)", "  `mobile` varchar(50)",
				"  `email` varchar(50)", "  `website` varchar(100)", "  `address` varchar(200)",
				"  `post` varchar(20)", "  `sale` varchar(2000)", "  `bank` varchar(200)",
				"  `cardnum` varchar(50)":
				allowed = true
			}
		} else {
			switch prefix {
			case "  `purpost` longtext", "  `name` longtext", "  `sex` longtext", "  `age` longtext",
				"  `CM` longtext", "  `KG` longtext", "  `city` longtext", "  `birthday` longtext",
				"  `nation` longtext", "  `star` longtext", "  `blood` longtext", "  `education` longtext",
				"  `profession` longtext", "  `monthpay` longtext", "  `religion` longtext", "  `love` longtext",
				"  `nature` longtext", "  `looks` longtext", "  `marriage` longtext", "  `QQ` longtext",
				"  `Email` longtext", "  `speciality` longtext", "  `condition` longtext", "  `aphorism` longtext",
				"  `loveClothes` longtext", "  `loveStar` longtext", "  `loveAnimal` longtext", "  `loveFood` longtext",
				"  `loveColor` longtext", "  `loveMusic` longtext", "  `other` longtext", "  `bgimage` varchar(100)":
				allowed = true
			}
		}
		if allowed {
			lines[i] = prefix + " COLLATE utf8mb4_bin" + suffix
		}
	}
	return strings.Join(lines, "\n") == expected
}
