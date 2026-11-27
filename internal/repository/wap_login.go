package repository

import (
	"context"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/legacy"
)

func (b *WAPUserBLL) FindWAPByID(ctx context.Context, site, user int64) (*auth.Account, error) {
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return scanWAP(conn.QueryRowContext(ctx, wapByID, user, site))
}

func (b *WAPUserBLL) FindWAPByName(ctx context.Context, site int64, username legacy.Text) (*auth.Account, error) {
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	return queryWAPByName(ctx, conn, site, username)
}

func (b *WAPUserBLL) SetLoginSID(ctx context.Context, site, user int64, digest legacy.Text) error {
	if b == nil || b.dal == nil {
		return legacy.ErrCLRNullString
	}
	if b.dal.connection == nil || b.dal.connection.CommandDB == nil {
		return bllPending("saved login command connection")
	}
	conn, err := b.dal.connection.CommandDB.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	ctx, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	if err := guardWAPLoginSIDWrite(ctx, conn); err != nil {
		return err
	}
	result, err := conn.ExecContext(ctx, setSID, digest.String(), site, user)
	if err != nil {
		return err
	}
	_, err = adminLayoutTipRowsAffected(result)
	return err
}

// The original UA constructor has its own static/DAL owner. Resolve it only
// after the SID write, and retain that connection for the ensuing query.
type WAPMobileUABLL struct{ connection *WAPBLLConnection }

func (r *WAPBLLRuntime) NewMobileUABLL(instance legacy.Text) (*WAPMobileUABLL, error) {
	if r == nil {
		return nil, bllPending("UA connection provider")
	}
	r.mobileUALast.Store(&instance)
	if r.Resolve == nil {
		return nil, bllPending("UA connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPMobileUABLL{connection: connection}, nil
}

func (b *WAPMobileUABLL) FindMobileUA(ctx context.Context, id int64) (*auth.MobileUA, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	if b.connection == nil || b.connection.Users.DB == nil {
		return nil, bllPending("saved UA database")
	}
	return (MobileUAs{DB: b.connection.Users.DB, Timeout: b.connection.Users.Timeout}).FindMobileUA(ctx, id)
}
