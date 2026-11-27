package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrNativeAdminDomainValidation = errors.New("native admin domain value is invalid")

type NativeAdminDomainChange struct {
	SiteID, UserID int64
	Domain         legacy.Text
	Existing       int32
}

type NativeAdminDomainRepository struct {
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
	Cache    *auth.WAPCacheRuntime
}

func (r NativeAdminDomainRepository) domain(ctx context.Context) (*WAPDomainBLL, error) {
	if r.Runtime == nil || r.Instance == nil {
		return nil, domainStoragePending("native domain runtime/instance")
	}
	return r.Runtime.NewDomainBLL(ctx, r.Instance)
}

func (r NativeAdminDomainRepository) Root(ctx context.Context) (*auth.WAPAdminDomainModel, error) {
	b, err := r.domain(ctx)
	if err != nil {
		return nil, err
	}
	return b.GetModelID(1)
}

func (r NativeAdminDomainRepository) Site(ctx context.Context, siteID int64) (*auth.WAPAdminDomainModel, error) {
	if siteID <= 0 {
		return nil, ErrNativeAdminDomainValidation
	}
	b, err := r.domain(ctx)
	if err != nil {
		return nil, err
	}
	return b.GetModelWhere(legacy.TextFromString(" id<>1 and siteid=" + strconv.FormatInt(siteID, 10)))
}

func (r NativeAdminDomainRepository) Count(ctx context.Context, siteID int64) (int32, error) {
	if siteID <= 0 {
		return 0, ErrNativeAdminDomainValidation
	}
	b, err := r.domain(ctx)
	if err != nil {
		return 0, err
	}
	return b.GetListCount(legacy.TextFromString(" id<>1 and siteid=" + strconv.FormatInt(siteID, 10)))
}

func (r NativeAdminDomainRepository) Conflict(ctx context.Context, siteID int64, domain legacy.Text) (bool, error) {
	if r.Cache == nil || siteID <= 0 {
		return false, domainStoragePending("native domain conflict cache/site")
	}
	return auth.WAPDomainIsExistBinDomain(legacy.TextFromString(strconv.FormatInt(siteID, 10)), domain, r.Cache.DomainConflictSteps(ctx))
}

// Preserve SQL Server's default English style-0 GETDATE-to-NVARCHAR rendering,
// including its DATETIME rounding carry into the next minute. The value is
// derived from the database clock, not a synthesized application timestamp.
const nativeAdminDomainClockText = "CONCAT(ELT(MONTH(d),'Jan','Feb','Mar','Apr','May','Jun','Jul','Aug','Sep','Oct','Nov','Dec'),' ',LPAD(DAYOFMONTH(d),2,' '),' ',LPAD(YEAR(d),4,'0'),' ',LPAD(IF(MOD(HOUR(d),12)=0,12,MOD(HOUR(d),12)),2,' '),':',LPAD(MINUTE(d),2,'0'),IF(HOUR(d)<12,'AM','PM'))"
const nativeAdminDomainInsertSQL = "INSERT INTO `domainname` (`domain`,`realpath`,`title`,`siteimg`,`siteid`) SELECT ?,?,?," + nativeAdminDomainClockText + ",? FROM (SELECT DATE_ADD(CURRENT_TIMESTAMP(6),INTERVAL 1666 MICROSECOND) AS d) AS source_clock"

func planNativeAdminDomain(v NativeAdminDomainChange) (string, []any, int64, error) {
	if v.SiteID <= 0 || v.UserID <= 0 || v.Existing < 0 || v.Domain == nil {
		return "", nil, 0, ErrNativeAdminDomainValidation
	}
	// The original raw SQL used non-N literals; retain their text conversion,
	// but pass the result as parameters rather than interpolating user input.
	domain, err := legacy.SQLVarCharCP936(v.Domain)
	if err != nil || len(domain) > 100 || !replyAddWellFormed(domain) {
		return "", nil, 0, ErrNativeAdminDomainValidation
	}
	if len(domain) == 0 {
		return domainDeleteQuery, []any{v.SiteID}, 4096, nil
	}
	realpath := "http://" + domain.String() + "/?siteid=" + strconv.FormatInt(v.SiteID, 10)
	if len(legacy.TextFromString(realpath)) > 255 {
		return "", nil, 0, ErrNativeAdminDomainValidation
	}
	args := []any{domain.String(), realpath, strconv.FormatInt(v.UserID, 10), v.SiteID}
	packet := int64(4096 + len(domain.String())*2 + len(realpath)*2 + 128)
	if v.Existing > 0 {
		return domainUpdateQuery, args, packet, nil
	}
	return nativeAdminDomainInsertSQL, args, packet, nil
}

func (r NativeAdminDomainRepository) Save(ctx context.Context, v NativeAdminDomainChange) error {
	query, args, packet, err := planNativeAdminDomain(v)
	if err != nil {
		return err
	}
	b, err := r.domain(ctx)
	if err != nil {
		return err
	}
	if b.connection == nil || query == domainUpdateQuery && !b.connection.userVisitWriteFoundRows {
		return domainStoragePending("native domain matched-row connector")
	}
	conn, command, cancel, err := domainOpen(ctx, b.connection)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	// Do not relax the existing mobile writer or its exact metadata guard.
	if err := guardWAPDomainWriteWithDDL(command, conn, packet, nativeAdminDomainDDLProven); err != nil {
		return err
	}
	result, err := conn.ExecContext(command, query, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("native domain write may have committed; affected rows unavailable: %w", err)
	}
	if count < 0 || count > math.MaxInt32 {
		return errors.New("native domain write may have committed; affected rows outside original range")
	}
	if query != domainDeleteQuery && count < 1 {
		return errors.New("native domain write not confirmed: no matched row")
	}
	if query == nativeAdminDomainInsertSQL && count != 1 {
		return errors.New("native domain insert not confirmed: unexpected affected row count")
	}
	return nil
}

// Check every site row, not just the first row displayed by GetModelWhere.
// The historical table permits more than one domain row per site.
func (r NativeAdminDomainRepository) Confirm(ctx context.Context, v NativeAdminDomainChange) (bool, error) {
	_, args, _, err := planNativeAdminDomain(v)
	if err != nil {
		return false, err
	}
	b, err := r.domain(ctx)
	if err != nil {
		return false, err
	}
	conn, command, cancel, err := domainOpen(ctx, b.connection)
	defer cancel()
	if err != nil {
		return false, err
	}
	defer conn.Close()
	if len(v.Domain) == 0 {
		var count int64
		err := conn.QueryRowContext(command, domainCountSiteQuery, v.SiteID).Scan(&count)
		return count == 0, err
	}
	var total, matched int64
	err = conn.QueryRowContext(command, nativeAdminDomainConfirmSQL, args...).Scan(&total, &matched)
	if err != nil {
		return false, err
	}
	if v.Existing == 0 {
		return total == 1 && matched == total, nil
	}
	return total == int64(v.Existing) && matched == total, nil
}

const nativeAdminDomainConfirmSQL = "SELECT COUNT(`ID`),COALESCE(SUM(CASE WHEN BINARY `domain`=BINARY ? AND BINARY `realpath`=BINARY ? AND BINARY `title`=BINARY ? THEN 1 ELSE 0 END),0) FROM `domainname` WHERE `ID`<>1 AND `siteid`=?"

// Only this native adapter additionally accepts the captured runtime schema.
// The original mobile writer's metadata contract remains unchanged.
func nativeAdminDomainDDLProven(ddl string) bool {
	if domainWriteDDLProven(ddl) {
		return true
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "1405D86EB6898D44466B2FFC3FFE6C5D5DAFF624F0511A363603236BAAF0EAFE"
}
