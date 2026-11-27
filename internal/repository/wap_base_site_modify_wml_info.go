package repository

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrWAPBaseSiteInfoStoragePending = errors.New("original mobile site information storage is pending")

func baseSiteInfoStoragePending(stage string) error {
	return fmt.Errorf("%w: %s", ErrWAPBaseSiteInfoStoragePending, stage)
}

type wapBaseSiteInfoPlan struct {
	query       string
	args        []any
	packetBytes int64
}

var wapBaseSiteInfoNames = []string{"sitename", "MaxPerPage_Default", "MaxPerPage_Content", "MaxFileSize", "UpFileType", "CharFilter", "UAFilter", "MailServer", "MailServerPassWord", "sitemoneyname", "sitetype", "siteid"}

// These are SQL NVARCHAR conversions, not CLR Int64 parsing. The source scalar
// witness includes empty ->0 and rejects tabs, decimals, exponent/fullwidth text.
// Unwitnessed native failures stay pending rather than accepting MySQL's coercion.
func baseSiteInfoInteger(value legacy.Text, low, high int64) (any, error) {
	if value == nil {
		return nil, nil
	}
	input := strings.Trim(value.String(), " ")
	if input == "" {
		return int64(0), nil
	}
	digits := input
	if digits[0] == '+' || digits[0] == '-' {
		digits = digits[1:]
	}
	if digits == "" {
		return nil, baseSiteInfoStoragePending("NVARCHAR numeric conversion")
	}
	for _, digit := range digits {
		if digit < '0' || digit > '9' {
			return nil, baseSiteInfoStoragePending("NVARCHAR numeric conversion domain")
		}
	}
	n, err := strconv.ParseInt(input, 10, 64)
	if err != nil || n < low || n > high {
		return nil, baseSiteInfoStoragePending("native numeric conversion overflow")
	}
	return n, nil
}

func planWAPBaseSiteInfo(command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) (wapBaseSiteInfoPlan, error) {
	p := wapBaseSiteInfoPlan{packetBytes: 4096}
	if command != 1 || !slices.Equal(source, legacy.TextFromString(auth.WAPBaseSiteModifyWMLInfoUpdateSQL)) || len(parameters) != 12 {
		return p, baseSiteInfoStoragePending("original command and twelve string parameters")
	}
	p.args = make([]any, 12)
	limits := []int{50, 0, 0, 0, replyContentUTF16Limit, replyContentUTF16Limit, replyContentUTF16Limit, replyContentUTF16Limit, 10, 10, 0, 0}
	for i, parameter := range parameters {
		if parameter == nil {
			return p, legacy.ErrCLRNullString
		}
		if !slices.Equal(parameter.Name, legacy.TextFromString("@"+wapBaseSiteInfoNames[i])) {
			return p, baseSiteInfoStoragePending("original parameter name/order")
		}
		value := parameter.Value
		if !replyAddWellFormed(value) {
			return p, baseSiteInfoStoragePending("NVARCHAR UTF16 transport")
		}
		p.packetBytes += int64(len(value.String()))*2 + 32
		var err error
		switch i {
		case 1, 2:
			p.args[i], err = baseSiteInfoInteger(value, math.MinInt16, math.MaxInt16)
		case 3, 10:
			p.args[i], err = baseSiteInfoInteger(value, math.MinInt32, math.MaxInt32)
		case 11:
			p.args[i], err = baseSiteInfoInteger(value, math.MinInt64, math.MaxInt64)
		default:
			if value != nil {
				if len(value) > limits[i] {
					return p, baseSiteInfoStoragePending("native text column assignment/length")
				}
				p.args[i] = value.String()
			}
		}
		if err != nil {
			return p, err
		}
	}
	assign := make([]string, 11)
	for i, name := range wapBaseSiteInfoNames[:11] {
		assign[i] = "`" + name + "`=?"
	}
	p.query = "UPDATE `user` SET " + strings.Join(assign, ",") + " WHERE `userid`=?"
	return p, nil
}

// The page resolves this provider freshly through Config/connection mapping.
// Do not turn it into a saved MainBll update, add a siteid predicate or a clock.
func (c *WAPBLLConnection) ExecuteWAPBaseSiteModifyWMLInfo(ctx context.Context, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) (int64, error) {
	if c == nil || c.CommandDB == nil {
		return 0, baseSiteInfoStoragePending("fresh DbHelperSQL CommandDB")
	}
	conn, err := c.CommandDB.Conn(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	p, err := planWAPBaseSiteInfo(command, source, parameters)
	if err != nil {
		return 0, err
	}
	if !c.userVisitWriteFoundRows {
		return 0, baseSiteInfoStoragePending("original matched ExecuteNonQuery result")
	}
	if err := guardWAPUserPersonal(ctx, conn, p.packetBytes); err != nil {
		return 0, fmt.Errorf("%w: %w", ErrWAPBaseSiteInfoStoragePending, err)
	}
	result, err := conn.ExecContext(ctx, p.query, p.args...)
	if err != nil {
		return 0, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n < math.MinInt32 || n > math.MaxInt32 {
		return 0, baseSiteInfoStoragePending("original Int32 ExecuteNonQuery result")
	}
	return n, nil
}
