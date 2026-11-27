package httpapp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"

	"github.com/go-sql-driver/mysql"
	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/internal/repository"
)

// Keep diagnostics local and categorical: Error() can contain SQL or credentials.
func observeWAPShareSiteError(ctx context.Context, stage string, err error) {
	if err == nil {
		return
	}
	// Observer failures must not replace the original error or partial response.
	defer func() { _ = recover() }()
	chain := make([]string, 0, 8)
	categoryName := ""
	var databaseError *mysql.MySQLError
	for current := err; current != nil && len(chain) < 8; current = errors.Unwrap(current) {
		chain = append(chain, fmt.Sprintf("%T", current))
		if value, ok := current.(*mysql.MySQLError); ok && value != nil {
			databaseError = value
		}
		if categoryName == "" && reflect.TypeOf(current).Comparable() {
			switch current {
			case auth.ErrWAPShareSitePending:
				categoryName = "share-site"
			case repository.ErrWAPDomainStoragePending:
				categoryName = "domain"
			case repository.ErrWAPShareSiteReferrerPending:
				categoryName = "referrer"
			case legacy.ErrCLRNullString:
				categoryName = "clr-null"
			case ErrWAPHomepageHTTPPending:
				categoryName = "http"
			}
		}
	}
	fields := []any{"error_stage", stage, "error_types", chain}
	if categoryName != "" {
		fields = append(fields, "error_category", categoryName)
	}
	if databaseError != nil {
		fields = append(fields, "mysql_number", databaseError.Number)
		valid := true
		for _, ch := range databaseError.SQLState {
			valid = valid && (ch >= 'A' && ch <= 'Z' || ch >= '0' && ch <= '9')
		}
		if valid {
			fields = append(fields, "mysql_sqlstate", string(databaseError.SQLState[:]))
		}
	}
	slog.WarnContext(ctx, "shareSite returned error", fields...)
}
