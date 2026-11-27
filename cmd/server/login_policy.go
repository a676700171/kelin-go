package main

import (
	"math"

	"kelin-go/internal/legacy"
)

func configuredLoginLimit(settings *legacy.AppSettings) (int, error) {
	if settings == nil {
		return 0, nil
	}
	value, err := settings.GetAppString(legacy.TextFromString("KL_LoginTime"))
	if err != nil {
		return 0, err
	}
	limit, err := legacy.ParseCLRInt64ZhCN(value)
	if err != nil {
		return 0, err
	}
	if limit < math.MinInt32 || limit > math.MaxInt32 {
		return 0, legacy.ErrCLROverflow
	}
	return int(limit), nil
}
