package repository

// Full parent metadata readbacks, not business rows or command qualification.
// Runtime still rechecks binding, the complete DDL and relevant grants/triggers.
const nativeRelationsActionDDL = "CREATE TABLE `wap_action` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `userid` bigint NOT NULL,\n" +
	"  `issystem` int NOT NULL,\n" +
	"  `actionID` int NOT NULL,\n" +
	"  `actionName` varchar(50) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `actionPath` varchar(200) COLLATE utf8mb4_bin NOT NULL,\n" +
	"  `num` int NOT NULL,\n" +
	"  `numFinish` int NOT NULL,\n" +
	"  `state` int NOT NULL,\n" +
	"  `per` int NOT NULL,\n" +
	"  `addtime` datetime(3) NOT NULL,\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  UNIQUE KEY `PK_ID` (`id`),\n" +
	"  KEY `PK_siteid` (`siteid`)\n" +
	") ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

const nativeRelationsLockDDL = "CREATE TABLE `user_lock` (\n" +
	"  `id` bigint NOT NULL AUTO_INCREMENT,\n" +
	"  `siteid` bigint NOT NULL,\n" +
	"  `lockuserid` bigint NOT NULL,\n" +
	"  `lockdate` bigint NOT NULL,\n" +
	"  `operdate` datetime(3) NOT NULL,\n" +
	"  `operuserid` bigint NOT NULL,\n" +
	"  `classid` bigint DEFAULT '0',\n" +
	"  `HangBiaoShi` int DEFAULT NULL,\n" +
	"  PRIMARY KEY (`id`)\n" +
	") ENGINE=InnoDB AUTO_INCREMENT=2 DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC"

func NativeMemberRelationsWitnessSchema() NativeMemberRelationsSchema {
	return NativeMemberRelationsSchema{ActionDDL: nativeRelationsActionDDL, LockDDL: nativeRelationsLockDDL}
}
