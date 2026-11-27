package repository

import "strconv"

// These private plans are reviewable fixed original-statement migrations, NOT
// an admitted writer. A caller cannot execute them via an exported repository.
// Actual execution still needs the Authorizer, full DDL/effects ACL, snapshots,
// per-step revalidation/readback, and bounded original filesystem policy.
func nativeAdminForumReplyCheckSQL(global bool, siteID, replyID, desired int64) (string, []any, error) {
	if desired != 0 && desired != 1 || !global && siteID <= 0 {
		return "", nil, ErrNativeAdminForumReplies
	}
	query := "UPDATE `wap_bbsre` SET `isCheck`=? WHERE `id`=?"
	args := []any{desired, replyID}
	if !global {
		query += " AND `devid`=?"
		args = append(args, strconv.FormatInt(siteID, 10))
	}
	return query, args, nil
}

func nativeAdminForumReplyAttachmentSQL(global bool, siteID, replyID int64, deleteRows bool) (string, []any, error) {
	if !global && siteID <= 0 {
		return "", nil, ErrNativeAdminForumReplies
	}
	query := "SELECT " + nativeAdminDirectAccountProjection(nativeAdminForumDeleteAttachmentColumns) + " FROM `wap2_attachment` WHERE "
	if deleteRows {
		query = "DELETE FROM `wap2_attachment` WHERE "
	}
	args := []any{}
	if !global {
		query += "`siteid`=? AND "
		args = append(args, siteID)
	}
	query += "`book_type`='bbsre' AND `book_id`=?"
	return query, append(args, replyID), nil
}

func nativeAdminForumReplyDeleteSQL(replyID int64) (string, []any) {
	return "DELETE FROM `wap_bbsre` WHERE `id`=?", []any{replyID}
}

func nativeAdminForumReplyOriginalCounterSQL(global bool, replyID int64) (string, []any) {
	if global {
		return "UPDATE `wap_bbs` SET `book_re`=`book_re`-1 WHERE `id`=(SELECT `bookid` FROM `wap_bbsre` WHERE `id`=? LIMIT 1)", []any{replyID}
	}
	return "UPDATE `wap_book` SET `book_re`=`book_re`-1 WHERE `id`=(SELECT `bookid` FROM `wap_bookre` WHERE `id`=? LIMIT 1)", []any{replyID}
}
