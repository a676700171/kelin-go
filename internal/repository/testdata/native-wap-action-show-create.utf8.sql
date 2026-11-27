CREATE TABLE `wap_action` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `siteid` bigint NOT NULL,
  `userid` bigint NOT NULL,
  `issystem` int NOT NULL,
  `actionID` int NOT NULL,
  `actionName` varchar(50) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  `actionPath` varchar(200) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  `num` int NOT NULL,
  `numFinish` int NOT NULL,
  `state` int NOT NULL,
  `per` int NOT NULL,
  `addtime` datetime(3) NOT NULL,
  `HangBiaoShi` int DEFAULT NULL,
  UNIQUE KEY `PK_ID` (`id`),
  KEY `PK_siteid` (`siteid`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin ROW_FORMAT=DYNAMIC