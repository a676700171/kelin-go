package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"os"
	"strconv"
	"sync"
	"time"

	"kelin-go/internal/config"

	"github.com/go-sql-driver/mysql"
)

var legacyCommandMatchedPools sync.Map
var registrationBoundedIOPools sync.Map

// This records the actual ordinary connector's qualified 3/5/5-second I/O
// settings. SQL variables and an application context cannot prove them.
func RegistrationUsesBoundedIO(db *sql.DB) bool {
	_, ok := registrationBoundedIOPools.Load(db)
	return ok
}

func registrationBoundedIOConfig(d *mysql.Config) bool {
	return d != nil && d.Net == "tcp" && d.Timeout == 3*time.Second &&
		d.ReadTimeout == 5*time.Second && d.WriteTimeout == 5*time.Second &&
		!d.MultiStatements && !d.InterpolateParams && !d.ParseTime
}

// The handshake capability is not observable through SQL session variables.
func LegacyCommandUsesMatchedRows(db *sql.DB) bool {
	_, ok := legacyCommandMatchedPools.Load(db)
	return ok
}

// Open initializes a lazy pool. Only Ping proves a reachable, authenticated database.
// No CREATE, ALTER, auto-migration, seed data or replacement schema is executed.
func Open(c config.MySQL) (*sql.DB, error) {
	return openPool(c, false, nil, nil)
}

// Original DbHelperSQL sets SELECT's 120-second or ExecuteQuery's default
// 30-second command timeout after Open.
// A shorter socket timeout must not preempt that command-specific deadline.
// Keep this separate from the existing query pool and its configured limits.
func OpenLegacyCommandPool(c config.MySQL) (*sql.DB, error) {
	return openPool(c, true, nil, nil)
}

// Guard checks the actual MySQL connection without replacing its connector or
// handshake. This opt-in boundary is used by isolated compatibility replays.
func OpenGuardedLegacyCommandPool(c config.MySQL, guard LegacyCommandGuard, observers ...LegacyCommandObserver) (*sql.DB, error) {
	if guard == nil {
		return nil, errors.New("legacy command guard is required")
	}
	if len(observers) > 1 {
		return nil, errors.New("only one legacy command observer is supported")
	}
	var observer LegacyCommandObserver
	if len(observers) == 1 {
		observer = observers[0]
	}
	return openPool(c, true, guard, observer)
}

func openPool(c config.MySQL, legacyCommand bool, guard LegacyCommandGuard, observer LegacyCommandObserver) (*sql.DB, error) {
	password, ok := os.LookupEnv(c.PasswordEnv)
	if !ok {
		return nil, errors.New("MySQL password environment variable is not set")
	}
	d := DriverConfig(c, password)
	if legacyCommand {
		d = LegacyCommandDriverConfig(c, password)
	}
	connector, err := mysql.NewConnector(d)
	if err != nil {
		return nil, errors.New("invalid MySQL driver configuration")
	}
	var owner driver.Connector = connector
	if guard != nil {
		owner = &guardedLegacyConnector{inner: connector, guard: guard, observer: observer}
	}
	if legacyCommand {
		owner = &legacyIdentityConnector{inner: owner}
	}
	db := sql.OpenDB(owner)
	if !legacyCommand && registrationBoundedIOConfig(d) {
		registrationBoundedIOPools.Store(db, struct{}{})
	}
	if legacyCommand && d.ClientFoundRows {
		legacyCommandMatchedPools.Store(db, struct{}{})
	}
	db.SetMaxOpenConns(c.MaxOpenConnections)
	db.SetMaxIdleConns(c.MaxIdleConnections)
	// Restart the pool after offline privilege-scope changes: MySQL may retain
	// database-level grants on existing sessions until their next USE/reconnect.
	db.SetConnMaxLifetime(c.ConnectionMaxLifetime)
	return db, nil
}

func LegacyCommandDriverConfig(c config.MySQL, password string) *mysql.Config {
	d := DriverConfig(c, password)
	d.ReadTimeout, d.WriteTimeout = 0, 0
	return d
}

func DriverConfig(c config.MySQL, password string) *mysql.Config {
	d := mysql.NewConfig()
	d.Net = "tcp"
	d.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	d.User, d.Passwd, d.DBName = c.Username, password, c.Database
	d.TLSConfig = c.TLS
	// NewConnector takes Config directly: Params["charset"] would issue invalid
	// SET charset=... instead of the driver's SET NAMES ... COLLATE ... option.
	_ = d.Apply(mysql.Charset(c.Charset, c.Collation))
	d.Timeout, d.ReadTimeout, d.WriteTimeout = c.ConnectTimeout, c.ReadTimeout, c.WriteTimeout
	// Keep legacy date values raw; time-zone and zero-date conversion is not inferred.
	d.ParseTime = false
	// SQL Server ExecuteNonQuery counts matched UPDATE rows, including NULL
	// counters that stay NULL. MySQL's changed-row default would return zero.
	d.ClientFoundRows = true
	d.MultiStatements = false
	d.InterpolateParams = false
	return d
}

func Ping(ctx context.Context, db *sql.DB, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return db.PingContext(ctx)
}
