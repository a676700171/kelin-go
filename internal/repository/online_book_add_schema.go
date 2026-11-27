package repository

import (
	"context"
	"database/sql"
)

// The original 31-parameter INSERT supplies both dates explicitly. In the
// restored schema its other omitted columns remain NULL, except myGetMoney=0;
// the identity is still allocated by the database. No GETDATE default is used.
func bookAddDDLProven(ddl string) bool {
	return wapBBSXiNuHanDDLProven(ddl) || onlineBBSViewDDLProven(ddl)
}

// Only the existing post reward UPDATE uses this profile: money and expR keep
// their original signed BIGINT/nullability, and no insert default is evaluated.
// Sharing a complete DDL fingerprint does not admit other financial commands.
func bookAddRewardDDLProven(ddl string) bool {
	return userVisitWriteDDLProven(ddl) || onlineVisitDDLProven("user", ddl)
}

func guardWAPBookAddReward(ctx context.Context, conn *sql.Conn) error {
	return guardWAPVisitWrite(ctx, conn, "user", bookAddRewardDDLProven)
}
