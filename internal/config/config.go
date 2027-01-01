// Package config loads and validates meshery-mcp-server configuration.
//
// Precedence, lowest to highest: defaults < config file < environment
// variables < command-line flags. Secrets (the Meshery token and the HTTP
// access key) are the exception: they are read from the environment only.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/viper"
	"go.yaml.in/yaml/v3"

	"github.com/meshery-extensions/meshery-mcp-server/internal/tools"
)

const (
	keyMesheryURL    = "meshery.url"
	keyTransportMode = "transport.mode"
	keyTransportHost = "transport.host"
	keyTransportPort = "transport.port"
	keyLogLevel      = "log.level"
	keyLogFormat     = "log.format"
	keyToolsToolsets = "tools.toolsets"

	envMesheryURL    = "MESHERY_SERVER_URL"
	envMesheryToken  = "MESHERY_API_TOKEN" //nolint:gosec // G101: env var name, not a credential
	envTransportMode = "MESHERY_MCP_TRANSPORT"
	envTransportHost = "MESHERY_MCP_HOST"
	envTransportPort = "MESHERY_MCP_PORT"
	envAccessKey     = "MESHERY_MCP_ACCESS_KEY" //nolint:gosec // G101: env var name, not a credential
	envLogLevel      = "LOG_LEVEL"
	envLogFormat     = "LOG_FORMAT"
	envToolsToolsets = "MESHERY_MCP_TOOLSETS"

	defaultMesheryURL    = "http://localhost:9081"
	defaultTransportMode = TransportStdio
	defaultTransportHost = "127.0.0.1"
	defaultTransportPort = 8080
	defaultLogLevel      = LogLevelInfo
	defaultLogFormat     = LogFormatText

	// MinAccessKeyLength is the shortest HTTP access key accepted: 32
	// characters, as produced by `openssl rand -hex 16` or longer.
	MinAccessKeyLength = 32
)

// fileTokenKeys and fileAccessKeyKeys are config file keys that must never
// hold a secret. meshery.token was the documented location before the token
// became env-only. Viper lowercases keys, so transport.accessKey is matched
// by transport.accesskey.
var (
	fileTokenKeys     = []string{"meshery.token", "auth.token"}
	fileAccessKeyKeys = []string{"transport.access_key", "transport.accesskey"}

	// fileKeys are the settings a config file may contain. Any other key,
	// such as a misspelled meshery.ur1, is rejected instead of being
	// silently ignored in favour of the default.
	fileKeys = []string{
		keyMesheryURL,
		keyTransportMode,
		keyTransportHost,
		keyTransportPort,
		keyLogLevel,
		keyLogFormat,
		keyToolsToolsets,
	}
)

const (
	LogLevelDebug = "debug"
	LogLevelInfo  = "info"
	LogLevelWarn  = "warn"
	LogLevelError = "error"
)

const (
	// LogFormatText is human-readable key=value lines, for development.
	LogFormatText = "text"
	// LogFormatJSON is one JSON object per line, for log collectors.
	LogFormatJSON = "json"
)

// TransportMode is how MCP clients reach the server.
type TransportMode string

const (
	// TransportStdio serves the one client that started the server, over
	// stdin/stdout.
	TransportStdio TransportMode = "stdio"
	// TransportHTTP serves Streamable HTTP on a loopback address.
	TransportHTTP TransportMode = "http"
)

// Config is the fully resolved, validated configuration.
type Config struct {
	Meshery   MesheryConfig   `mapstructure:"meshery"`
	Auth      AuthConfig      `mapstructure:"auth"`
	Transport TransportConfig `mapstructure:"transport"`
	Log       LogConfig       `mapstructure:"log"`
	Tools     ToolsConfig     `mapstructure:"tools"`
}

// MesheryConfig describes where the Meshery server is. It holds no identity.
type MesheryConfig struct {
	URL string `mapstructure:"url"`
}

// RedactedURL returns the URL with any password replaced by "xxxxx", for logs.
func (m MesheryConfig) RedactedURL() string {
	u, err := url.Parse(m.URL)
	if err != nil {
		return "<unparsable URL>"
	}
	return u.Redacted()
}

// AuthConfig describes who the server calls Meshery as. It is kept apart
// from MesheryConfig so that where Meshery is and whose identity is used
// can change independently.
type AuthConfig struct {
	// Token is the Meshery provider token, read only from MESHERY_API_TOKEN.
	// Empty means requests carry no token, as with Meshery's Local provider.
	Token Secret `mapstructure:"-"`
}

// TransportConfig describes how MCP clients reach the server. Host, Port and
// AccessKey apply to TransportHTTP only.
type TransportConfig struct {
	Mode TransportMode `mapstructure:"mode"`
	Host string        `mapstructure:"host"`
	Port int           `mapstructure:"port"`
	// AccessKey is what HTTP clients must send as a bearer token. It is read
	// from MESHERY_MCP_ACCESS_KEY only, and only for TransportHTTP.
	AccessKey Secret `mapstructure:"-"`
}

// LogConfig holds logging settings.
type LogConfig struct {
	Level  string `mapstructure:"level"`  // one of the LogLevel* constants
	Format string `mapstructure:"format"` // one of the LogFormat* constants
}

// ToolsConfig controls which MCP toolsets are exposed. An empty Toolsets slice
// exposes every available toolset.
type ToolsConfig struct {
	Toolsets []string `mapstructure:"toolsets"`
}

// Flags holds command-line overrides. A nil field was not given on the
// command line. Flags take precedence over environment variables.
type Flags struct {
	Transport *string
	Host      *string
	Port      *int
	Toolsets  *string
}

// configDecoders keeps Viper's default decoders for non-YAML formats.
type configDecoders struct{}

func (configDecoders) Decoder(format string) (viper.Decoder, error) {
	switch strings.ToLower(format) {
	case "yaml", "yml":
		return singleDocumentYAML{}, nil
	default:
		return viper.NewCodecRegistry().Decoder(format)
	}
}

type singleDocumentYAML struct{}

func (singleDocumentYAML) Decode(data []byte, dst map[string]any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&dst); err != nil {
		if errors.Is(err, io.EOF) {
			return nil // Empty files use the defaults.
		}
		return err
	}

	// A section with every setting commented out is null in YAML. Left in,
	// it would be reported as an unknown key and could shadow the section's
	// defaults, so drop it. An unknown empty section is kept and rejected.
	for key, value := range dst {
		if value == nil && slices.ContainsFunc(fileKeys, func(k string) bool {
			return strings.HasPrefix(k, strings.ToLower(key)+".")
		}) {
			delete(dst, key)
		}
	}

	// Viper's default YAML decoder silently ignores everything after the first document.
	var extra yaml.Node
	if err := dec.Decode(&extra); err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}
		return err
	}
	return errors.New("configuration must contain only one YAML document")
}

// Load builds the configuration. configPath is optional; an empty string
// means no file is read.
func Load(configPath string, flags Flags) (*Config, error) {
	v := viper.NewWithOptions(viper.WithDecoderRegistry(configDecoders{}))
	v.SetDefault(keyMesheryURL, defaultMesheryURL)
	v.SetDefault(keyTransportMode, string(defaultTransportMode))
	v.SetDefault(keyTransportHost, defaultTransportHost)
	v.SetDefault(keyTransportPort, defaultTransportPort)
	v.SetDefault(keyLogLevel, defaultLogLevel)
	v.SetDefault(keyLogFormat, defaultLogFormat)
	v.SetDefault(keyToolsToolsets, []string{})

	if configPath != "" {
		v.SetConfigFile(configPath)
		if err := v.ReadInConfig(); err != nil {
			return nil, ErrReadConfigFile(err, configPath)
		}
		for _, key := range fileTokenKeys {
			if v.IsSet(key) {
				return nil, ErrTokenInConfigFile(key)
			}
		}
		for _, key := range fileAccessKeyKeys {
			if v.IsSet(key) {
				return nil, ErrAccessKeyInConfigFile(key)
			}
		}
		// Only defaults are set so far, and every default is a file key,
		// so any other key came from the file.
		var unknown []string
		for _, key := range v.AllKeys() {
			if !slices.Contains(fileKeys, key) {
				unknown = append(unknown, key)
			}
		}
		if len(unknown) > 0 {
			slices.Sort(unknown)
			return nil, ErrUnknownConfigKeys(unknown, configPath)
		}
	}

	// MustBindEnv only fails when called without a key, which would be a bug
	// here, not something a user can fix; panicking is appropriate.
	v.MustBindEnv(keyMesheryURL, envMesheryURL)
	v.MustBindEnv(keyTransportMode, envTransportMode)
	v.MustBindEnv(keyTransportHost, envTransportHost)
	v.MustBindEnv(keyTransportPort, envTransportPort)
	v.MustBindEnv(keyLogLevel, envLogLevel)
	v.MustBindEnv(keyLogFormat, envLogFormat)
	// Treat whitespace-only MESHERY_MCP_TOOLSETS as unset so it does not
	// override tools.toolsets from the config file.
	if strings.TrimSpace(os.Getenv(envToolsToolsets)) != "" {
		v.MustBindEnv(keyToolsToolsets, envToolsToolsets)
	}

	// Set has the highest precedence in Viper, above environment variables.
	if flags.Transport != nil {
		v.Set(keyTransportMode, *flags.Transport)
	}
	if flags.Host != nil {
		v.Set(keyTransportHost, *flags.Host)
	}
	if flags.Port != nil {
		v.Set(keyTransportPort, *flags.Port)
	}
	if flags.Toolsets != nil {
		v.Set(keyToolsToolsets, *flags.Toolsets)
	}

	mode, _ := v.Get(keyTransportMode).(string)
	switch TransportMode(strings.ToLower(strings.TrimSpace(mode))) {
	case TransportStdio:
		// Stdio has no listener. Keep an unused port (such as a Kubernetes
		// service URL in MESHERY_MCP_PORT) out of the integer decode below.
		v.Set(keyTransportPort, defaultTransportPort)
	case TransportHTTP:
		// Handle these values before Viper's weak integer conversion.
		switch port := v.Get(keyTransportPort).(type) {
		case string:
			// Viper would interpret a leading zero as octal. Trimmed: a port
			// from a file or secret often ends in a newline, as with the
			// other settings.
			n, err := strconv.Atoi(strings.TrimSpace(port))
			if err != nil {
				return nil, ErrDecodeConfig(errors.New("transport.port must be a decimal integer"))
			}
			v.Set(keyTransportPort, n)
		case bool:
			return nil, ErrInvalidPort(port)
		case float64:
			if port != math.Trunc(port) {
				return nil, ErrInvalidPort(port)
			}
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, ErrDecodeConfig(err)
	}
	// Trimmed: a token from a file or secret often ends in a newline,
	// which HTTP headers and cookies cannot send cleanly, and whitespace-only
	// values count as unset.
	cfg.Auth.Token = Secret(strings.TrimSpace(os.Getenv(envMesheryToken)))
	// Trimmed: a URL pasted into an env file or secret often carries a trailing
	// newline or spaces, which url.Parse rejects. Whitespace-only counts as
	// unset, as it does for the token.
	cfg.Meshery.URL = strings.TrimSpace(cfg.Meshery.URL)
	if cfg.Meshery.URL == "" {
		cfg.Meshery.URL = defaultMesheryURL
	}
	cfg.Transport.Mode = TransportMode(strings.ToLower(strings.TrimSpace(string(cfg.Transport.Mode))))
	host := strings.ToLower(strings.TrimSpace(cfg.Transport.Host))
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	cfg.Transport.Host = host
	if cfg.Transport.Mode == TransportHTTP {
		// Trimmed: a key from a file or secret often ends in a newline,
		// which no Authorization header can carry.
		cfg.Transport.AccessKey = Secret(strings.TrimSpace(os.Getenv(envAccessKey)))
	}
	cfg.Log.Level = strings.ToLower(strings.TrimSpace(cfg.Log.Level))
	cfg.Log.Format = strings.ToLower(strings.TrimSpace(cfg.Log.Format))
	cfg.Tools.Toolsets = normalizeToolsets(cfg.Tools.Toolsets)

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// isLoopback reports whether host only accepts connections from this machine.
// Remote HTTP needs MCP authorization (OAuth), which is not implemented, so
// the server must never be reachable from another machine. host is already
// lowercase.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func (c *Config) validate() error {
	u, err := url.Parse(c.Meshery.URL)
	if err != nil {
		return ErrInvalidMesheryURL("The URL could not be parsed")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return ErrInvalidMesheryURL(fmt.Sprintf("Scheme of %v must be http or https", u.Redacted()))
	}
	if u.Hostname() == "" {
		return ErrInvalidMesheryURL(fmt.Sprintf("URL %v has no host", u.Redacted()))
	}

	switch c.Transport.Mode {
	case TransportStdio:
	case TransportHTTP:
		if !isLoopback(c.Transport.Host) {
			return ErrNonLoopbackHost(c.Transport.Host)
		}
		if c.Transport.Port < 1 || c.Transport.Port > 65535 {
			return ErrInvalidPort(c.Transport.Port)
		}
		// Loopback stops other machines, not other users or processes on this
		// one, so every HTTP request must carry the access key.
		if len(c.Transport.AccessKey) < MinAccessKeyLength {
			return ErrAccessKeyRequired()
		}
	default:
		return ErrInvalidTransport(c.Transport.Mode)
	}

	switch c.Log.Level {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		return ErrInvalidLogLevel(c.Log.Level)
	}

	switch c.Log.Format {
	case LogFormatText, LogFormatJSON:
	default:
		return ErrInvalidLogFormat(c.Log.Format)
	}

	known := make(map[string]bool, len(tools.ValidToolsets()))
	for _, ts := range tools.ValidToolsets() {
		known[ts] = true
	}
	for _, ts := range c.Tools.Toolsets {
		if !known[ts] {
			return ErrInvalidToolset(ts)
		}
	}
	return nil
}

func normalizeToolsets(raw []string) []string {
	if len(raw) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		name := strings.ToLower(strings.TrimSpace(item))
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
