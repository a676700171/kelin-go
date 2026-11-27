package repository

import (
	"errors"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
)

// Keep the native failure inspectable, but do not claim the original SQL error
// or allocator effect. MySQL truncation does not reserve the original burned ID.
type WAPBookViewPurchaseInsertIdentityPending struct {
	Table string
	Cause error
}

func (e *WAPBookViewPurchaseInsertIdentityPending) Error() string {
	return fmt.Sprintf("purchase %s failed INSERT/IDENTITY compatibility pending: %v", e.Table, e.Cause)
}
func (e *WAPBookViewPurchaseInsertIdentityPending) Unwrap() error { return e.Cause }
func (*WAPBookViewPurchaseInsertIdentityPending) Is(target error) bool {
	return target == auth.ErrWAPUserVisitDALPending
}

func wapBookViewPurchaseInsertIdentityFailure(table string, cause error) error {
	if table != "wap_banklog" && table != "chinabank_wap_order" {
		return cause
	}
	var native *mysql.MySQLError
	if errors.As(cause, &native) && (native.Number == 1406 || native.Number == 1264 || native.Number == 1048) {
		return &WAPBookViewPurchaseInsertIdentityPending{Table: table, Cause: cause}
	}
	return cause
}
