package repository

import (
	"strings"

	"kelin-go/internal/auth"
)

// Original view projections/join predicates from the verified recovered schema.
// No MySQL views or extra business tables are created. Class IDs are deliberately
// joined alone except download, whose attachment/collation adapter is pending.
var titleViewFields = map[string]string{
	"wap_book_view":     "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,sysid,isCheck=1,xi,nu,han,HangBiaoShi,classname,MakerID,smalltype,book_file,book_fileInfo,book_img",
	"wap_bbs_view":      "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_good,book_top,book_re,book_click,book_date,topic=0,sysid,islock=0,isCheck=0,reDate,HangBiaoShi,isVote=0,isdown=0,sendMoney=0,classname,freeMoney,freeLeftMoney,freeRule",
	"wap_adlink_view":   "id,userid,book_classid,book_title,book_author,book_pub,book_content,book_re,book_click,book_date,sendMoney,hasMoney,isCheck=1,HangBiaoShi,classname",
	"wap_picture_view":  "id,userid,book_classid,book_title,book_author,book_content,book_re,book_click,book_date,sysid,isCheck=1,HangBiaoShi,classname,book_ext,book_size,book_img,book_file,money,nextpage,isCheck:Expr1,smalltype,MakerID,book_down,book_fileOri,book_fileInfo",
	"wap_album_view":    "id,userid,book_classid,book_title,book_author,book_ext,book_size,book_img,book_file,book_content,book_re,book_click,book_date,ischeck=1,HangBiaoShi,classname,smalltype,makerid,ischeck:Expr1,ishidden",
	"wap_rizhi_view":    "id,userid,book_classid,book_title,book_author,book_ext,book_size,book_img,book_file,book_content,book_re,book_click,book_date,ischeck=1,HangBiaoShi,classname,smalltype,makerid,ischeck:Expr1,book_type,ishidden",
	"wap_hotel_view":    "id,siteid,classid,name,smallimg,address,city,roomtype,lvl,showMoney,orderMoney,otherroomtype,othershowmoney,otherordermoney,about,istop,isgood,hits,addtime,smalltype,ischeck=1,HangBiaoShi,classname",
	"wap_airplane_view": "id,siteid,classid,planeltd,smallimg,planeNum,planeType,seatType,money,startCity,endCity,startTime,endTime,istop,isgood,hits,addtime,smalltype,ischeck=1,HangBiaoShi,classname,remark,ischeck:Expr1,MakerID",
}

var titleBaseTables = map[string]bool{
	"wap_bbs": true, "wap_book": true, "wap_download": true, "wap_adlink": true,
	"wap_picture": true, "wap_album": true, "wap_room": true, "wap_link": true,
	"wap_wabao": true, "wap_rizhi": true, "wap_hotel": true, "wap_airplane": true,
	"wap_guangbo": true, "wap_yuehui": true,
}

func titleTableSource(table string) (sql string, view bool, err error) {
	if titleBaseTables[table] {
		return "`" + table + "`", false, nil
	}
	switch table {
	case "wap_unknown", "wap_wabao_view", "wap_guangbo_view":
		return "", false, &TitleSQLError{208}
	case "wap_download_view", "wap_link_view":
		// download uses original attachment CI_AS comparisons; link also joins
		// the not-yet-imported wap_vcount_everyDate. Neither is approximated.
		return "", true, auth.ErrWAPTitlePending
	}
	fields, ok := titleViewFields[table]
	if !ok {
		return "", false, auth.ErrWAPTitlePending
	}
	classID := "book_classid"
	if table == "wap_hotel_view" || table == "wap_airplane_view" {
		classID = "classid"
	}
	prefix := "\u5df2\u5220\u9664ID="
	if table == "wap_album_view" || table == "wap_rizhi_view" {
		prefix = "\u5df2\u5220\u9664\u6216\u9ed8\u8ba4ID="
	}
	var projection []string
	for _, field := range strings.Split(fields, ",") {
		switch {
		case field == "classname":
			projection = append(projection, "IFNULL(b.`classname`,CONCAT('"+prefix+"',CAST(a.`"+classID+"` AS CHAR))) AS `classname`")
		case strings.Contains(field, "="):
			pair := strings.Split(field, "=")
			projection = append(projection, "IFNULL(a.`"+pair[0]+"`,"+pair[1]+") AS `"+strings.ToLower(pair[0])+"`")
		case strings.Contains(field, ":"):
			pair := strings.Split(field, ":")
			projection = append(projection, "a.`"+pair[0]+"` AS `"+pair[1]+"`")
		default:
			projection = append(projection, "a.`"+field+"`")
		}
	}
	// Source varchar(16) casts of out-of-range BIGINTs fail, not truncate.
	// Keep the underlying values for an explicit boundary check before returning
	// any DataSet, rather than silently accepting MySQL's unlimited CHAR cast.
	projection = append(projection, "a.`"+classID+"` AS `__title_source_classid`", "(b.`classname` IS NULL) AS `__title_missing_classname`")
	base := strings.TrimSuffix(table, "_view")
	return "(SELECT " + strings.Join(projection, ",") + " FROM `" + base + "` a LEFT JOIN `class` b ON a.`" + classID + "`=b.`classid`) q", true, nil
}
