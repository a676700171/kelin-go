package httpapp

import (
	"errors"
	"fmt"
	"log/slog"

	"github.com/gin-gonic/gin"
	"github.com/go-sql-driver/mysql"
)

func recordLegacyRequestError(c *gin.Context, route, stage string, failure error) {
	recordLegacyRequestFailure(slog.Default(), c, route, stage, failure, false)
}

func recordLegacyRequestPanic(c *gin.Context, failure any) {
	recordLegacyRequestFailure(slog.Default(), c, "router", "panic-recovery", failure, true)
}

func recordLegacyRequestFailure(logger *slog.Logger, c *gin.Context, route, stage string, failure any, isPanic bool) {
	// Diagnostics must never replace the original response, even if a log handler fails.
	defer func() { _ = recover() }()
	kind := "error"
	if isPanic {
		kind = "panic"
	}
	attrs := []slog.Attr{
		slog.String("route", route),
		slog.String("stage", stage),
		slog.String("failure_kind", kind),
		slog.String("failure_type", fmt.Sprintf("%T", failure)),
		slog.Bool("response_written", c.Writer.Written()),
		slog.Int("http_status", c.Writer.Status()),
	}
	if err, ok := failure.(error); ok && !isPanic {
		var driverError *mysql.MySQLError
		if errors.As(err, &driverError) && driverError != nil {
			attrs = append(attrs, slog.Int("mysql_number", int(driverError.Number)))
		}
	}
	logger.LogAttrs(c.Request.Context(), slog.LevelError, "legacy request failed", attrs...)
}
