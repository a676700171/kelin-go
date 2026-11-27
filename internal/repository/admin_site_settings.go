package repository

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrAdminSiteSettingsValidation = errors.New("invalid desktop site settings")

// The desktop forms reuse the witnessed mobile storage plans, not generic SQL.
type AdminSiteSettingsRepository struct {
	Users    Users
	Runtime  *WAPBLLRuntime
	Instance legacy.Text
	Now      func() time.Time
}

func (r AdminSiteSettingsRepository) Site(ctx context.Context, siteID int64) (*auth.WAPUserModel, error) {
	if r.Users.DB == nil || r.Now == nil {
		return nil, ErrWAPBaseSiteInfoStoragePending
	}
	site, err := r.Users.GetWAPSiteInfo(ctx, siteID, r.Now())
	if err != nil || site == nil {
		return site, err
	}
	// getSiteInfo omits isCheckSite; the full owner projection supplies it.
	owner, err := r.Users.FindAdminByID(ctx, siteID)
	if err != nil {
		return nil, err
	}
	if owner == nil || owner.Profile == nil || owner.Profile.UserID != siteID || owner.Profile.SiteID != siteID {
		return nil, ErrWAPBaseSiteInfoStoragePending
	}
	site.IsCheckSite = owner.Profile.IsCheckSite
	return site, nil
}

func (r AdminSiteSettingsRepository) SiteTypes(ctx context.Context) (*auth.WAPSiteTypeList, error) {
	if r.Runtime == nil {
		return nil, ErrWAPBaseSiteInfoStoragePending
	}
	bll, err := r.Runtime.NewSiteTypeBLL(ctx, r.Instance)
	if err != nil {
		return nil, err
	}
	return bll.GetListVoALL()
}

func ValidateAdminSiteInfo(siteID int64, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) error {
	p, err := planWAPBaseSiteInfo(command, source, parameters)
	if err != nil {
		return fmt.Errorf("%w: information fields", ErrAdminSiteSettingsValidation)
	}
	if id, ok := p.args[11].(int64); !ok || id != siteID || siteID <= 0 {
		return fmt.Errorf("%w: site target", ErrAdminSiteSettingsValidation)
	}
	return nil
}

func (r AdminSiteSettingsRepository) SaveInfo(ctx context.Context, siteID int64, command int32, source legacy.Text, parameters []*auth.WAPBaseSiteModifyWMLInfoParameter) error {
	if err := ValidateAdminSiteInfo(siteID, command, source, parameters); err != nil {
		return err
	}
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return ErrWAPBaseSiteInfoStoragePending
	}
	p, err := planWAPBaseSiteInfo(command, source, parameters)
	if err != nil {
		return err
	}
	return r.executeDesktopSettings(ctx, siteID, p.query, p.args, p.packetBytes, 120*time.Second)
}

func ValidateAdminSiteDefaults(siteID int64, source legacy.Text) error {
	args, _, err := planWAPSiteSetDefaultWrite(source)
	if err != nil {
		return fmt.Errorf("%w: default parameter storage domain", ErrAdminSiteSettingsValidation)
	}
	if id, ok := args[1].(int64); !ok || id != siteID || siteID <= 0 {
		return fmt.Errorf("%w: site target", ErrAdminSiteSettingsValidation)
	}
	return nil
}

func (r AdminSiteSettingsRepository) SaveDefaults(ctx context.Context, siteID int64, source legacy.Text) error {
	if err := ValidateAdminSiteDefaults(siteID, source); err != nil {
		return err
	}
	args, packet, err := planWAPSiteSetDefaultWrite(source)
	if err != nil {
		return err
	}
	return r.executeDesktopSettings(ctx, siteID, "UPDATE `user` SET `version`=? WHERE `userid`=?", args, packet, 30*time.Second)
}

// Accept the original schema and the independently captured active layout
// schema. Only the changing identity counter is normalized; old mobile guards
// remain unchanged. The new schema witness is retained in testdata.
func adminSiteSettingsDDLProven(ddl string) bool {
	if userVisitWriteDDLProven(ddl) {
		return true
	}
	lines := strings.Split(ddl, "\n")
	lines[len(lines)-1] = visitWriteDDLIdentityLine(lines[len(lines)-1])
	return fmt.Sprintf("%X", sha256.Sum256([]byte(strings.Join(lines, "\n")))) == "F341A7D6FDA66110AC7BD054CD3FDC02686AAD24934A624CCEDD8C5801EDFF6D"
}

func (r AdminSiteSettingsRepository) executeDesktopSettings(ctx context.Context, siteID int64, query string, args []any, packet int64, timeout time.Duration) error {
	if r.Runtime == nil || r.Runtime.Resolve == nil {
		return ErrWAPBaseSiteInfoStoragePending
	}
	connection, err := r.Runtime.Resolve(r.Instance)
	if err != nil {
		return err
	}
	if connection == nil || connection.CommandDB == nil || !connection.userVisitWriteFoundRows {
		return ErrWAPBaseSiteInfoStoragePending
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := connection.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := guardWAPUserPersonalWithDDL(ctx, conn, packet, adminSiteSettingsDDLProven); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, query+" AND `siteid`=?", append(args, siteID)...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("desktop settings write may be partial: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("desktop settings matched %d owners, expected one", count)
	}
	return nil
}
