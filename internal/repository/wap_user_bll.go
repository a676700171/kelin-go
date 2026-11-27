package repository

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync/atomic"
	"time"

	"kelin-go/internal/auth"
	"kelin-go/internal/database"
	"kelin-go/internal/legacy"
)

// A connection-provider result, not a newly opened database or authenticated
// member. Original constructors only resolve the connection; queries come later.
type WAPBLLConnection struct {
	Users                   Users
	Identity                legacy.Text
	CommandDB               *sql.DB
	userVisitWriteFoundRows bool
}

type WAPBLLRuntime struct {
	Resolve         func(legacy.Text) (*WAPBLLConnection, error)
	Now             func() time.Time
	last            atomic.Pointer[legacy.Text]
	templateLast    atomic.Pointer[legacy.Text]
	counterLast     atomic.Pointer[legacy.Text]
	bbsLast         atomic.Pointer[legacy.Text]
	bbsReplyLast    atomic.Pointer[legacy.Text]
	bbsVoteLast     atomic.Pointer[legacy.Text]
	adShowLast      atomic.Pointer[legacy.Text]
	mobileUALast    atomic.Pointer[legacy.Text]
	userInfoLast    atomic.Pointer[legacy.Text]
	classLast       atomic.Pointer[legacy.Text]
	messageLast     atomic.Pointer[legacy.Text]
	siteTypeLast    atomic.Pointer[legacy.Text]
	smsRegLast      atomic.Pointer[legacy.Text]
	domainLast      atomic.Pointer[legacy.Text]
	smallTypeLast   atomic.Pointer[legacy.Text]
	pageModelLast   atomic.Pointer[legacy.Text]
	gamesConfigLast atomic.Pointer[legacy.Text]
	signinLast      atomic.Pointer[legacy.Text]
	linkLast        atomic.Pointer[legacy.Text]
	allTypeLast     atomic.Pointer[legacy.Text]

	favoriteDetailLast  atomic.Pointer[legacy.Text]
	favoriteSubjectLast atomic.Pointer[legacy.Text]
}

type wapUserDAL struct {
	instance   legacy.Text
	connection *WAPBLLConnection
}

type WAPUserBLL struct {
	dal     *wapUserDAL
	runtime *WAPBLLRuntime
}

func bllPending(name string) error {
	return fmt.Errorf("%w: %s", auth.ErrWAPBootstrapPending, name)
}

func NewWAPBLLRuntime(users Users, now func() time.Time) *WAPBLLRuntime {
	return NewWAPBLLRuntimeWithCommands(users, users.DB, now)
}

func NewWAPBLLRuntimeWithCommands(users Users, commands *sql.DB, now func() time.Time) *WAPBLLRuntime {
	var cached atomic.Pointer[WAPBLLConnection]
	return &WAPBLLRuntime{Now: now, Resolve: func(instance legacy.Text) (*WAPBLLConnection, error) {
		if !slices.Equal(instance, legacy.TextFromString("kelinkWAP_Check")) {
			return nil, bllPending("named MySQL connection mapping")
		}
		if connection := cached.Load(); connection != nil {
			return connection, nil
		}
		// PubConstant caches the default connection independently of each DAL.
		// Preserve lazy reads/stores without introducing a Go data race.
		cached.Store(&WAPBLLConnection{Users: users, Identity: legacy.TextFromString("kelinkWAP_Check"), CommandDB: commands, userVisitWriteFoundRows: database.LegacyCommandUsesMatchedRows(commands)})
		return cached.Load(), nil
	}}
}

func (r *WAPBLLRuntime) NewUserBLL(instance legacy.Text) (*WAPUserBLL, error) {
	if r == nil {
		return nil, bllPending("user_BLL runtime")
	}
	// The original static assignment precedes DAL/provider construction, even
	// if that construction throws. Keep one runtime owner across page copies.
	r.last.Store(&instance)
	if r.Resolve == nil {
		return nil, bllPending("connection provider")
	}
	connection, err := r.Resolve(instance)
	if err != nil {
		return nil, err
	}
	return &WAPUserBLL{dal: &wapUserDAL{instance: instance, connection: connection}, runtime: r}, nil
}

func (r *WAPBLLRuntime) LastInstance() legacy.Text {
	if r == nil || r.last.Load() == nil {
		return legacy.TextFromString("")
	}
	return *r.last.Load()
}

func (b *WAPUserBLL) database() (Users, error) {
	if b == nil || b.dal == nil {
		return Users{}, legacy.ErrCLRNullString
	}
	if b.dal.connection == nil || b.dal.connection.Users.DB == nil {
		return Users{}, bllPending("DAL database connection")
	}
	return b.dal.connection.Users, nil
}

func (b *WAPUserBLL) clock() (time.Time, error) {
	if b.runtime == nil || b.runtime.Now == nil {
		return time.Time{}, bllPending("GETDATE clock")
	}
	return b.runtime.Now(), nil
}

type WAPBLLParameterError struct {
	Parameter string
	Cause     error
}

func (e *WAPBLLParameterError) Error() string {
	return "original BLL parameter conversion failed at " + e.Parameter
}
func (e *WAPBLLParameterError) Unwrap() error { return e.Cause }

func bllID(name string, value legacy.Text) (*int64, error) {
	n, err := legacy.CoerceSQLBigInt(value)
	if err != nil {
		return nil, &WAPBLLParameterError{Parameter: name, Cause: err}
	}
	return n, nil
}

func (b *WAPUserBLL) open(ctx context.Context) (*sql.Conn, context.Context, context.CancelFunc, error) {
	r, err := b.database()
	if err != nil {
		return nil, ctx, func() {}, err
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	// Original ExecuteDataset(string, ...) opens SqlConnection before attaching
	// and coercing parameters. A failed open must precede malformed IDs.
	conn, err := r.DB.Conn(ctx)
	return conn, ctx, cancel, err
}

func (b *WAPUserBLL) GetSiteInfo(ctx context.Context, site legacy.Text) (*auth.WAPUserModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	id, err := bllID("@siteid", site)
	if err != nil {
		return nil, err
	}
	at, err := b.clock()
	if err != nil {
		return nil, err
	}
	// Original DbHelperSQL changes a null parameter Value to DBNull before
	// SqlClient coercion. database/sql encodes a nil *int64 as SQL NULL.
	return scanWAPSiteInfo(conn.QueryRowContext(ctx, siteInfoByID, siteLookupDay(at), id))
}

func (b *WAPUserBLL) GetUserInfo(ctx context.Context, user, site legacy.Text) (*auth.WAPUserModel, error) {
	if b == nil {
		return nil, legacy.ErrCLRNullString
	}
	conn, ctx, cancel, err := b.open(ctx)
	defer cancel()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// SqlClient visits the @siteid parameter before @userid, not argument order.
	sid, err := bllID("@siteid", site)
	if err != nil {
		return nil, err
	}
	uid, err := bllID("@userid", user)
	if err != nil {
		return nil, err
	}
	at, err := b.clock()
	if err != nil {
		return nil, err
	}
	return scanWAPUserInfo(conn.QueryRowContext(ctx, userInfoByID, siteLookupDay(at), sid, uid), uid, sid)
}

func (r *WAPBLLRuntime) BindHomepage(ctx context.Context, p auth.WAPHomepageSteps) auth.WAPHomepageSteps {
	p.Bootstrap.NewBLL = func(instance legacy.Text) (any, error) {
		b, err := r.NewUserBLL(instance)
		if err != nil {
			return nil, err
		}
		return b, nil
	}
	model := func(v any) (*WAPUserBLL, error) {
		if v == nil {
			return nil, legacy.ErrCLRNullString
		}
		b, ok := v.(*WAPUserBLL)
		if !ok {
			return nil, bllPending("user_BLL receiver")
		}
		return b, nil
	}
	p.Defaults.LookupSite = func(v any, site legacy.Text) (any, error) {
		b, err := model(v)
		if err != nil {
			return nil, err
		}
		m, err := b.GetSiteInfo(ctx, site)
		if m == nil {
			return nil, err
		}
		return m, err
	}
	p.Body.User.LookupUser = func(v any, user, site legacy.Text) (any, error) {
		b, err := model(v)
		if err != nil {
			return nil, err
		}
		m, err := b.GetUserInfo(ctx, user, site)
		if m == nil {
			return nil, err
		}
		return m, err
	}
	return p
}
