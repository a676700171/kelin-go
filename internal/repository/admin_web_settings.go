package repository

import (
	"context"
	"errors"
	"fmt"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

var ErrAdminWebSettingsValidation = errors.New("desktop WEB settings validation failed")

// Images are retained by not assigning them. No request may select a domain ID.
const adminWebSettingsTextSQL = "UPDATE `domainname` SET `title`=?,`email`=?,`tel`=?,`copyright`=?,`siteid`=? WHERE `ID`=1"

type AdminWebSettingsText struct {
	Title, Email, Tel, Copyright legacy.Text
	SiteID                       int64
}

type AdminWebSettingsRepository struct {
	Runtime *WAPBLLRuntime
	Config  func(legacy.Text) (legacy.Text, error)
}

func (r AdminWebSettingsRepository) domain(ctx context.Context) (*WAPDomainBLL, error) {
	if r.Config == nil {
		return nil, domainStoragePending("WEB settings InstanceName getter")
	}
	instance, err := r.Config(legacy.TextFromString("InstanceName"))
	if err != nil {
		return nil, err
	}
	return r.Runtime.NewDomainBLL(ctx, instance)
}

func (r AdminWebSettingsRepository) Load(ctx context.Context) (*auth.WAPAdminDomainModel, error) {
	b, err := r.domain(ctx)
	if err != nil {
		return nil, err
	}
	m, err := b.GetModelID(1)
	if err == nil && m != nil && m.ID != 1 {
		return nil, domainStoragePending("WEB settings fixed root model")
	}
	return m, err
}

func planAdminWebSettingsText(v AdminWebSettingsText) ([]any, int64, error) {
	args := make([]any, 0, 5)
	packet := int64(4096)
	for _, field := range []struct {
		name  string
		value legacy.Text
		limit int
	}{{"title", v.Title, 255}, {"email", v.Email, 255}, {"tel", v.Tel, 50}, {"copyright", v.Copyright, 4000}} {
		if field.value == nil || len(field.value) > field.limit || !replyAddWellFormed(field.value) {
			return nil, 0, fmt.Errorf("%w: %s NVARCHAR storage domain", ErrAdminWebSettingsValidation, field.name)
		}
		args = append(args, field.value.String())
		packet += int64(len(field.value.String()))*2 + 32
	}
	args = append(args, v.SiteID)
	return args, packet, nil
}

func (r AdminWebSettingsRepository) SaveText(ctx context.Context, v AdminWebSettingsText) error {
	args, packet, err := planAdminWebSettingsText(v)
	if err != nil {
		return err
	}
	b, err := r.domain(ctx)
	if err != nil {
		return err
	}
	if b.connection == nil || !b.connection.userVisitWriteFoundRows {
		return domainStoragePending("WEB settings matched-row connector profile")
	}
	conn, command, cancel, err := domainOpen(ctx, b.connection)
	defer cancel()
	if err != nil {
		return err
	}
	defer conn.Close()
	// Reuse the existing protected metadata/profile guard, not a new DDL or hash protocol.
	if err := guardWAPDomainWrite(command, conn, packet); err != nil {
		return err
	}
	result, err := conn.ExecContext(command, adminWebSettingsTextSQL, args...)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("WEB settings may have been written; RowsAffected unavailable: %w", err)
	}
	if count != 1 {
		return fmt.Errorf("WEB settings write not confirmed: matched %d rows", count)
	}
	return nil
}
