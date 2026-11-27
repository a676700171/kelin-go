package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"sync"

	"kelin-go/internal/legacy"
)

var ErrLegacyClientConnectionID = errors.New("legacy client connection identity unavailable")

// The identity belongs to one physical driver connection, not a sql.Conn lease.
// Lazy allocation affects only diagnostics and is retained across pool resets.
type legacyConnectionIdentity struct {
	once   sync.Once
	source io.Reader
	id     string
	err    error
}

func (s *legacyConnectionIdentity) LegacyClientConnectionID() (string, error) {
	if s == nil {
		return "", ErrLegacyClientConnectionID
	}
	s.once.Do(func() {
		var id legacy.SQLGUID
		id, s.err = legacy.NewSQLGUID(s.source)
		if s.err == nil {
			s.id = fmt.Sprintf("%08x-%04x-%04x-%x-%x", binary.LittleEndian.Uint32(id[:4]),
				binary.LittleEndian.Uint16(id[4:6]), binary.LittleEndian.Uint16(id[6:8]), id[8:10], id[10:])
		}
	})
	return s.id, s.err
}

type legacyContextConnection interface {
	driver.Conn
	driver.ConnBeginTx
	driver.ConnPrepareContext
	driver.ExecerContext
	driver.QueryerContext
	driver.NamedValueChecker
	driver.Pinger
	driver.SessionResetter
	driver.Validator
}

type legacyFullConnection interface {
	legacyContextConnection
	driver.Execer
	driver.Queryer
}

type legacyContextIdentityConn struct {
	legacyContextConnection
	*legacyConnectionIdentity
}

type legacyFullIdentityConn struct {
	legacyFullConnection
	*legacyConnectionIdentity
}

type legacyIdentityConnector struct {
	inner  driver.Connector
	source io.Reader
}

func (c *legacyIdentityConnector) Driver() driver.Driver { return c.inner.Driver() }

func (c *legacyIdentityConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	if conn == nil {
		return nil, ErrLegacyClientConnectionID
	}
	identity := &legacyConnectionIdentity{source: c.source}
	if full, ok := conn.(legacyFullConnection); ok {
		return &legacyFullIdentityConn{full, identity}, nil
	}
	// The guard intentionally has no old Exec/Query interface. Do not add one
	// which could bypass its context-aware guard and observer callbacks.
	if guarded, ok := conn.(*guardedLegacyConn); ok {
		return &legacyContextIdentityConn{guarded, identity}, nil
	}
	return nil, errors.Join(ErrLegacyClientConnectionID, conn.Close())
}

// LegacyClientConnectionID copies diagnostic metadata from the currently held
// connection. Missing metadata never causes an extra query or replacement ID.
func LegacyClientConnectionID(conn *sql.Conn) (string, error) {
	if conn == nil {
		return "", ErrLegacyClientConnectionID
	}
	var id string
	var identityErr error
	if err := conn.Raw(func(raw any) error {
		if owner, ok := raw.(interface{ LegacyClientConnectionID() (string, error) }); ok {
			id, identityErr = owner.LegacyClientConnectionID()
		} else {
			identityErr = ErrLegacyClientConnectionID
		}
		// A diagnostic error must not be interpreted as driver.ErrBadConn by Raw.
		return nil
	}); err != nil {
		return "", err
	}
	if identityErr != nil {
		return "", identityErr
	}
	if id == "" {
		return "", ErrLegacyClientConnectionID
	}
	return id, nil
}
