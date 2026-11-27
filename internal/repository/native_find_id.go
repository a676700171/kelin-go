package repository

import (
	"context"
	"errors"
	"slices"
)

var ErrNativeFindIDRepository = errors.New("native FindID read dependencies or row data invalid")

// This is the user's new site-local mailbox lookup, not the original mutating
// password recovery matcher. There is deliberately no command pool or mailer.
type NativeFindIDRepository struct {
	Users Users
}

const nativeFindIDQuery = "SELECT `userid` FROM `user` WHERE `siteid`=? AND `email`=? ORDER BY `userid` ASC"

func NewNativeFindIDRepository(users Users) (NativeFindIDRepository, error) {
	if users.DB == nil || users.Timeout <= 0 {
		return NativeFindIDRepository{}, ErrNativeFindIDRepository
	}
	return NativeFindIDRepository{Users: users}, nil
}

func (r NativeFindIDRepository) FindNativeMemberIDs(ctx context.Context, siteID int64, email string) (ids []int64, err error) {
	if ctx == nil || siteID <= 0 || email == "" || r.Users.DB == nil || r.Users.Timeout <= 0 {
		return nil, ErrNativeFindIDRepository
	}
	bounded, cancel := context.WithTimeout(ctx, r.Users.Timeout)
	defer cancel()
	rows, err := r.Users.DB.QueryContext(bounded, nativeFindIDQuery, siteID, email)
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, rows.Close())
		if err != nil {
			ids = nil
		}
	}()
	for rows.Next() {
		var id int64
		if err = rows.Scan(&id); err != nil {
			return nil, err
		}
		if id <= 0 {
			return nil, ErrNativeFindIDRepository
		}
		ids = append(ids, id)
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}
	if err = bounded.Err(); err != nil {
		return nil, err
	}
	// Retain every returned row, without a cap, LIMIT, DISTINCT or deduplication.
	// Numeric ordering is explicit even if a test driver returns unsorted rows.
	slices.Sort(ids)
	return ids, nil
}
