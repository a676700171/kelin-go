package repository

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
	"kelin-go/tools/sql80resources"
)

const wapReferenceBookListExtraColumns = "book_img,MarkSixBetID,MarkSixWin"
const wapReferenceBookListTopColumns = wapBBSListTopColumns + "," + wapReferenceBookListExtraColumns

func referenceBookListColumns(fields legacy.Text) ([]string, string, error) {
	// Validate the retained caller's exact field domain before enriching the
	// SELECT. The original procedure argument and its truncation check stay raw.
	columns, projection, err := bbsListColumns(fields)
	if err != nil {
		return nil, "", err
	}
	for _, column := range strings.Split(strings.ToLower(wapReferenceBookListExtraColumns), ",") {
		columns = append(columns, column)
		projection += ",`" + column + "` AS `" + column + "`"
	}
	return columns, projection, nil
}

func referenceBookListViewSource() (string, error) {
	// This opt-in view preserves the old join/default/classname CAST boundary.
	// Do not expand titleViewFields: title and old list callers retain that map.
	fields := titleViewFields["wap_bbs_view"]
	if fields == "" {
		return "", bbsListPending("reference list retained view fields")
	}
	var projection []string
	for _, field := range strings.Split(fields+","+wapReferenceBookListExtraColumns, ",") {
		switch {
		case field == "classname":
			projection = append(projection, "IFNULL(b.`classname`,CONCAT('\u5df2\u5220\u9664ID=',CAST(a.`book_classid` AS CHAR))) AS `classname`")
		case strings.Contains(field, "="):
			pair := strings.Split(field, "=")
			projection = append(projection, "IFNULL(a.`"+pair[0]+"`,"+pair[1]+") AS `"+strings.ToLower(pair[0])+"`")
		default:
			projection = append(projection, "a.`"+field+"`")
		}
	}
	projection = append(projection, "a.`book_classid` AS `__title_source_classid`", "(b.`classname` IS NULL) AS `__title_missing_classname`")
	return "(SELECT " + strings.Join(projection, ",") + " FROM `wap_bbs` a LEFT JOIN `class` b ON a.`book_classid`=b.`classid`) q", nil
}

func referenceBookListCell(column string, value sql.NullString) (any, error) {
	column = strings.ToLower(column)
	if !value.Valid {
		return &auth.WAPCountDBNull{}, nil
	}
	if column == "book_img" {
		if !utf8.ValidString(value.String) {
			return nil, bbsListPending("reference list image UTF-16 mapping")
		}
		return &auth.WAPCountString{Value: legacy.TextFromString(value.String)}, nil
	}
	if column == "marksixwin" {
		n, err := strconv.ParseInt(value.String, 10, 32)
		if err != nil || strconv.FormatInt(n, 10) != value.String {
			return nil, bbsListPending("reference list MarkSixWin INT mapping")
		}
		return &auth.WAPCounterInt32{Value: int32(n)}, nil
	}
	return bbsListCell(column, value)
}

func planWAPReferenceBookListPageWithPubResource(input WAPBBSPageQuery, resource bbsPubResourceSource) (wapBBSListPlan, error) {
	return planWAPBBSListPageProjectionWithPubResource(input, resource, &wapBBSListPageProjection{
		columns: referenceBookListColumns, source: referenceBookListViewSource, cell: referenceBookListCell,
	})
}

func planWAPReferenceBookListTopWithPubResource(source legacy.Text, resource bbsPubResourceSource) (wapBBSListPlan, error) {
	return planWAPBBSListTopProjectionWithPubResource(source, resource, wapReferenceBookListTopColumns, referenceBookListCell)
}

func (c *WAPBLLConnection) queryWAPReferenceBookListPage(ctx context.Context, input WAPBBSPageQuery) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPReferenceBookListPageWithPubResource(input, bbsPubResourceSource{load: sql80resources.OriginalBundle})
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}

func (c *WAPBLLConnection) queryWAPReferenceBookListTop(ctx context.Context, source legacy.Text) (*auth.WAPCounterDataset, error) {
	conn, err := c.bbsListConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	plan, err := planWAPReferenceBookListTopWithPubResource(source, bbsPubResourceSource{load: sql80resources.OriginalBundle})
	if err != nil {
		return nil, err
	}
	return queryWAPBBSListDataset(ctx, conn, plan)
}

// Both methods use the saved DAL/provider and exactly one dataset query. The
// returned collection owns its sidecar, including when the old cache stores it.
func (b *WAPBBSListBLL) GetReferenceListVo(size, index int64, where, fields, order legacy.Text, total int64, direction int32) (*auth.WAPBBSList, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	dataset, err := connection.queryWAPReferenceBookListPage(b.ctx, WAPBBSPageQuery{
		Fields: fields, OrderField: order, Where: where, TotalCount: total, PageSize: size, PageIndex: index, OrderType: direction,
	})
	if err != nil {
		return nil, err
	}
	return auth.MapWAPReferenceBBSListDataset(dataset, false, auth.WAPBBSListDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}

func (b *WAPBBSListBLL) GetReferenceListVoTop(where legacy.Text) (*auth.WAPBBSList, error) {
	connection, err := b.connection()
	if err != nil {
		return nil, err
	}
	source := legacy.TextFromString("select  " + wapReferenceBookListTopColumns + " from wap_bbs where ")
	source = append(source, where...)
	source = append(source, legacy.TextFromString(" order by book_top desc ")...)
	dataset, err := connection.queryWAPReferenceBookListTop(b.ctx, source)
	if err != nil {
		return nil, err
	}
	return auth.MapWAPReferenceBBSListDataset(dataset, true, auth.WAPBBSListDatasetOptions{Formatting: auth.WAPBBSListFormattingZhCN()})
}
