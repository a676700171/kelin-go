package config

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"time"

	"kelin-go/internal/legacy"

	"gopkg.in/yaml.v3"
)

type Config struct {
	Server      Server       `yaml:"server"`
	MySQL       MySQL        `yaml:"mysql"`
	Legacy      Legacy       `yaml:"legacy"`
	SelfLicense SelfLicense  `yaml:"self_license"`
	Branding    Branding     `yaml:"branding"`
	AlbumUpload *AlbumUpload `yaml:"album_upload,omitempty"`
}

type Branding struct {
	OfficialDomain string `yaml:"official_domain"`
}

type SelfLicense struct {
	StateFile        string `yaml:"state_file"`
	CanIssue         bool   `yaml:"can_issue"`
	TrustedPublicKey string `yaml:"trusted_public_key"`
}

type Legacy struct {
	AppSettings     map[string]*string `yaml:"app_settings"`
	CultureResource string             `yaml:"culture_resource"`
	AdminCheckCode  string             `yaml:"admin_check_code"`
	CheckIPTime     int64              `yaml:"check_ip_time"`
	SMTPAddress     string             `yaml:"smtp_address"`
	SMTPUID         string             `yaml:"smtp_uid"`
	SMTPPassword    string             `yaml:"smtp_password"`
	SMTPEmail       string             `yaml:"smtp_email"`
}

type Server struct {
	Listen                      string        `yaml:"listen"`
	LayoutVersion               string        `yaml:"layout_version"`
	ReferencePostTemplate       bool          `yaml:"reference_post_template"`
	UnifiedPageStyle            bool          `yaml:"unified_page_style"`
	AllowUnverifiedLocalBookAdd bool          `yaml:"allow_unverified_local_book_add"`
	AllowLocalTitleTieOrder     bool          `yaml:"allow_local_title_tie_order"`
	DiagnosticsListen           string        `yaml:"diagnostics_listen"`
	ReadHeaderTimeout           time.Duration `yaml:"read_header_timeout"`
	ReadTimeout                 time.Duration `yaml:"read_timeout"`
	WriteTimeout                time.Duration `yaml:"write_timeout"`
	IdleTimeout                 time.Duration `yaml:"idle_timeout"`
	ShutdownTimeout             time.Duration `yaml:"shutdown_timeout"`
}

type MySQL struct {
	Host                  string        `yaml:"host"`
	Port                  int           `yaml:"port"`
	Database              string        `yaml:"database"`
	Username              string        `yaml:"username"`
	PasswordEnv           string        `yaml:"password_env"`
	Charset               string        `yaml:"charset"`
	Collation             string        `yaml:"collation"`
	TLS                   string        `yaml:"tls"`
	ConnectTimeout        time.Duration `yaml:"connect_timeout"`
	ReadTimeout           time.Duration `yaml:"read_timeout"`
	WriteTimeout          time.Duration `yaml:"write_timeout"`
	QueryTimeout          time.Duration `yaml:"query_timeout"`
	MaxOpenConnections    int           `yaml:"max_open_connections"`
	MaxIdleConnections    int           `yaml:"max_idle_connections"`
	ConnectionMaxLifetime time.Duration `yaml:"connection_max_lifetime"`
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open configuration: %w", err)
	}
	defer f.Close()
	return Decode(f)
}

func Decode(r io.Reader) (Config, error) {
	var c Config
	d := yaml.NewDecoder(r)
	d.KnownFields(true)
	if err := d.Decode(&c); err != nil {
		return c, fmt.Errorf("decode configuration: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) {
		return c, errors.New("configuration must contain exactly one YAML document")
	}
	return c, c.Validate()
}

func (c Config) Validate() error {
	if c.Server.LayoutVersion != "" && c.Server.LayoutVersion != "2" && c.Server.LayoutVersion != "5" {
		return errors.New("server.layout_version must be 2 or 5 when set")
	}
	if _, err := legacy.NewAppSettings(c.Legacy.AppSettings); err != nil {
		return fmt.Errorf("legacy.app_settings: %w", err)
	}
	if c.Branding.OfficialDomain != "" && (len(c.Branding.OfficialDomain) > 253 || !regexp.MustCompile(`^(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`).MatchString(c.Branding.OfficialDomain)) {
		return errors.New("branding.official_domain must be a bare lowercase DNS hostname")
	}
	if c.SelfLicense.CanIssue && c.SelfLicense.StateFile == "" {
		return errors.New("self_license.state_file is required for issuance")
	}
	if err := address(c.Server.Listen, false); err != nil {
		return fmt.Errorf("server.listen: %w", err)
	}
	if c.Server.AllowUnverifiedLocalBookAdd {
		host, _, _ := net.SplitHostPort(c.Server.Listen)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return errors.New("server.allow_unverified_local_book_add requires a literal loopback server.listen")
		}
		if ip := net.ParseIP(c.MySQL.Host); ip == nil || !ip.IsLoopback() {
			return errors.New("server.allow_unverified_local_book_add requires a literal loopback mysql.host")
		}
	}
	if c.Server.AllowLocalTitleTieOrder {
		host, _, _ := net.SplitHostPort(c.Server.Listen)
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return errors.New("server.allow_local_title_tie_order requires a literal loopback server.listen")
		}
		if ip := net.ParseIP(c.MySQL.Host); ip == nil || !ip.IsLoopback() {
			return errors.New("server.allow_local_title_tie_order requires a literal loopback mysql.host")
		}
	}
	if c.Server.DiagnosticsListen != "" {
		if err := address(c.Server.DiagnosticsListen, true); err != nil {
			return fmt.Errorf("server.diagnostics_listen: %w", err)
		}
		if c.Server.DiagnosticsListen == c.Server.Listen {
			return errors.New("diagnostics and application listeners must differ")
		}
	}
	for _, v := range []time.Duration{c.Server.ReadHeaderTimeout, c.Server.ReadTimeout,
		c.Server.WriteTimeout, c.Server.IdleTimeout, c.Server.ShutdownTimeout,
		c.MySQL.ConnectTimeout, c.MySQL.ReadTimeout, c.MySQL.WriteTimeout,
		c.MySQL.QueryTimeout, c.MySQL.ConnectionMaxLifetime} {
		if v <= 0 {
			return errors.New("all configured timeouts must be positive")
		}
	}
	m := c.MySQL
	if m.Host == "" || m.Port < 1 || m.Port > 65535 || m.Database == "" || m.Username == "" || m.PasswordEnv == "" {
		return errors.New("mysql host, port, database, username and password_env are required")
	}
	if !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(m.Charset) || !regexp.MustCompile(`^[A-Za-z0-9_]+$`).MatchString(m.Collation) {
		return errors.New("mysql charset and collation must be explicit identifier names")
	}
	if m.TLS != "true" && m.TLS != "false" {
		return errors.New("mysql tls must be the quoted string true or false")
	}
	if m.MaxOpenConnections <= 0 || m.MaxIdleConnections < 0 || m.MaxIdleConnections > m.MaxOpenConnections {
		return errors.New("mysql connection pool bounds are invalid")
	}
	if c.AlbumUpload != nil {
		if !c.Server.ReferencePostTemplate {
			return errors.New("album_upload requires server.reference_post_template")
		}
		if err := c.AlbumUpload.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func address(s string, loopbackOnly bool) error {
	host, port, err := net.SplitHostPort(s)
	if err != nil {
		return err
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	if loopbackOnly {
		ip := net.ParseIP(host)
		if ip == nil || !ip.IsLoopback() {
			return errors.New("diagnostics must bind a literal loopback IP")
		}
	}
	return nil
}
