package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/meshery/meshkit/errors"
)

func writeConfigFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	const fileYAML = "meshery:\n  url: https://file.example:9081\nlog:\n  level: warn\n"

	tests := []struct {
		name      string
		envURL    string
		envToken  string
		envLevel  string
		fileYAML  string // "" = no config file
		path      string // explicit path; overrides fileYAML
		wantURL   string
		wantToken Secret
		wantLevel string
		wantErr   string // expected short description; "" = expect success
	}{
		{name: "defaults only", wantURL: defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "env overrides default", envURL: "https://env.example", envToken: "env-token", envLevel: "debug",
			wantURL: "https://env.example", wantToken: "env-token", wantLevel: LogLevelDebug},
		{name: "file only", fileYAML: fileYAML,
			wantURL: "https://file.example:9081", wantLevel: LogLevelWarn},
		{name: "empty YAML stream", fileYAML: "# defaults only\n",
			wantURL: defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "explicit YAML document markers", fileYAML: "---\n" + fileYAML + "...\n# end\n",
			wantURL: "https://file.example:9081", wantLevel: LogLevelWarn},
		{name: "second YAML document with toolset filter", fileYAML: fileYAML + "---\ntools: {toolsets: [models]}\n",
			wantErr: "Unable to read the config file"},
		{name: "malformed second YAML document", fileYAML: fileYAML + "---\ninvalid: [\n",
			wantErr: "Unable to read the config file"},
		{name: "empty second YAML document", fileYAML: fileYAML + "---\n",
			wantErr: "Unable to read the config file"},
		{name: "env beats file per key", fileYAML: fileYAML, envURL: "https://env.example", envToken: "env-token",
			wantURL: "https://env.example", wantToken: "env-token", wantLevel: LogLevelWarn},
		{name: "log level is case-insensitive", envLevel: " DEBUG ",
			wantURL: defaultMesheryURL, wantLevel: LogLevelDebug},
		{name: "repo config_example.yml loads", path: filepath.Join("..", "..", "config_example.yml"),
			wantURL: defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "invalid scheme", envURL: "ftp://x", wantErr: "Invalid Meshery server URL"},
		{name: "missing scheme", envURL: "localhost:9081", wantErr: "Invalid Meshery server URL"},
		{name: "unparsable URL", envURL: "http://u:p@host:90x81", wantErr: "Invalid Meshery server URL"},
		{name: "hostless http URL with port", envURL: "http://:9081", wantErr: "Invalid Meshery server URL"},
		{name: "hostless https URL with port", envURL: "https://:443", wantErr: "Invalid Meshery server URL"},
		{name: "hostless http URL in file", fileYAML: "meshery:\n  url: http://:9081\n", wantErr: "Invalid Meshery server URL"},
		{name: "empty host http URL", envURL: "http://", wantErr: "Invalid Meshery server URL"},
		{name: "empty host with path", envURL: "http:///path", wantErr: "Invalid Meshery server URL"},
		{name: "valid localhost URL", envURL: "http://localhost:9081",
			wantURL: "http://localhost:9081", wantLevel: LogLevelInfo},
		{name: "valid IPv4 URL", envURL: "http://127.0.0.1:9081",
			wantURL: "http://127.0.0.1:9081", wantLevel: LogLevelInfo},
		{name: "valid IPv6 URL", envURL: "http://[::1]:9081",
			wantURL: "http://[::1]:9081", wantLevel: LogLevelInfo},
		{name: "valid domain URL", envURL: "https://example.com:443",
			wantURL: "https://example.com:443", wantLevel: LogLevelInfo},
		{name: "URL whitespace from env is trimmed", envURL: " \thttps://env.example:9081\r\n",
			wantURL: "https://env.example:9081", wantLevel: LogLevelInfo},
		{name: "URL whitespace from file is trimmed", fileYAML: "meshery:\n  url: \"  https://file.example:9081 \"\n",
			wantURL: "https://file.example:9081", wantLevel: LogLevelInfo},
		{name: "whitespace-only URL from env falls back to the default", envURL: " \n",
			wantURL: defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "whitespace-only URL in file falls back to the default", fileYAML: "meshery:\n  url: \"   \"\n",
			wantURL: defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "invalid log level", envLevel: "verbose", wantErr: "Invalid log level"},
		{name: "missing file", path: filepath.Join(t.TempDir(), "nope.yaml"), wantErr: "Unable to read the config file"},

		// Token
		{name: "token from the environment", envToken: "env-token",
			wantURL: defaultMesheryURL, wantToken: "env-token", wantLevel: LogLevelInfo},
		{name: "token whitespace is trimmed", envToken: " env-token\r\n", //nolint:gosec // G101: test fixture, not a credential
			wantURL: defaultMesheryURL, wantToken: "env-token", wantLevel: LogLevelInfo},
		{name: "whitespace-only token counts as unset", envToken: "   \n\t ",
			wantURL: defaultMesheryURL, wantToken: "", wantLevel: LogLevelInfo},
		{name: "token under meshery in file", fileYAML: "meshery:\n  token: file-token\n",
			wantErr: "Token is not allowed in the config file"},
		{name: "token under auth in file", fileYAML: "auth:\n  token: file-token\n",
			wantErr: "Token is not allowed in the config file"},
		{name: "misspelled key in file", fileYAML: "meshery:\n  ur1: https://file.example:9081\n",
			wantErr: "Unknown key in the config file"},
		{name: "misspelled nested key in file", fileYAML: "log:\n  levle: debug\n",
			wantErr: "Unknown key in the config file"},
		{name: "unknown section in file", fileYAML: "server:\n  url: https://file.example:9081\n",
			wantErr: "Unknown key in the config file"},
		{name: "known sections with every setting commented out",
			fileYAML: "meshery:\n  # url: https://file.example:9081\ntransport:\nlog:\n  # level: warn\ntools:\n",
			wantURL:  defaultMesheryURL, wantLevel: LogLevelInfo},
		{name: "empty section next to a set one", fileYAML: "meshery:\nlog:\n  level: warn\n",
			wantURL: defaultMesheryURL, wantLevel: LogLevelWarn},
		{name: "empty unknown section in file", fileYAML: "server:\n",
			wantErr: "Unknown key in the config file"},
		{name: "scalar in place of a section", fileYAML: "transport: http\n",
			wantErr: "Unknown key in the config file"},
		{name: "every documented key in file", fileYAML: "meshery:\n  url: https://file.example:9081\n" +
			"transport:\n  mode: stdio\n  host: 127.0.0.1\n  port: 8080\nlog:\n  level: warn\n  format: json\n" +
			"tools:\n  toolsets: [models]\n",
			wantURL: "https://file.example:9081", wantLevel: "warn"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Always set all: an empty value counts as unset.
			t.Setenv(envMesheryURL, tt.envURL)
			t.Setenv(envMesheryToken, tt.envToken)
			t.Setenv(envLogLevel, tt.envLevel)
			t.Setenv(envLogFormat, "")
			clearTransportEnv(t)

			path := tt.path
			if path == "" && tt.fileYAML != "" {
				path = writeConfigFile(t, tt.fileYAML)
			}

			cfg, err := Load(path, Flags{})
			if tt.wantErr != "" {
				if err == nil || errors.GetSDescription(err) != tt.wantErr {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Meshery.URL != tt.wantURL {
				t.Errorf("URL = %q, want %q", cfg.Meshery.URL, tt.wantURL)
			}
			if cfg.Auth.Token != tt.wantToken {
				t.Errorf("Auth.Token = %q, want %q", string(cfg.Auth.Token), string(tt.wantToken))
			}
			if cfg.Log.Level != tt.wantLevel {
				t.Errorf("Log.Level = %q, want %q", cfg.Log.Level, tt.wantLevel)
			}
		})
	}
}

func clearTransportEnv(t *testing.T) {
	t.Helper()
	t.Setenv(envTransportMode, "")
	t.Setenv(envTransportHost, "")
	t.Setenv(envTransportPort, "")
	t.Setenv(envAccessKey, "")
}

func TestLoad_Transport(t *testing.T) {
	str := func(s string) *string { return &s }
	num := func(n int) *int { return &n }
	key := Secret(strings.Repeat("k", MinAccessKeyLength))

	tests := []struct {
		name     string
		envMode  string
		envHost  string
		envPort  string
		envKey   Secret
		fileYAML string
		flags    Flags
		want     TransportConfig
		wantErr  string
	}{
		{name: "defaults to stdio",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "default stdio ignores service port URL", envPort: "tcp://127.0.0.1:8080",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "stdio accepts numeric port environment variable", envPort: "8080",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "stdio flag overrides HTTP mode with service port URL", envMode: "http", envPort: "tcp://127.0.0.1:8080",
			flags: Flags{Transport: str("stdio")},
			want:  TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "http rejects service port URL", envMode: "http", envPort: "tcp://127.0.0.1:8080", envKey: key,
			wantErr: "Unable to decode configuration"},
		{name: "http from env", envMode: "HTTP", envPort: "9000", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 9000, AccessKey: key}},
		{name: "padded decimal port from env", envMode: "http", envPort: "05000", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 5000, AccessKey: key}},
		{name: "padded port containing eight", envMode: "http", envPort: "08080", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8080, AccessKey: key}},
		{name: "padded port out of range", envMode: "http", envPort: "065536", envKey: key,
			wantErr: "Invalid port"},
		{name: "port with trailing newline from env", envMode: "http", envPort: "9000\n", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 9000, AccessKey: key}},
		{name: "port with surrounding whitespace from env", envMode: "http", envPort: " \t08080\r\n", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8080, AccessKey: key}},
		{name: "quoted YAML port with surrounding spaces", fileYAML: "transport:\n  mode: http\n  port: \" 7000 \"\n", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 7000, AccessKey: key}},
		{name: "whitespace-only port", envMode: "http", envPort: " \n", envKey: key,
			wantErr: "Unable to decode configuration"},
		{name: "port with inner whitespace", envMode: "http", envPort: "80 80", envKey: key,
			wantErr: "Unable to decode configuration"},
		{name: "port flag overrides invalid environment port", envMode: "http", envPort: "invalid", envKey: key,
			flags: Flags{Port: num(8181)},
			want:  TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8181, AccessKey: key}},
		{name: "http from file", fileYAML: "transport:\n  mode: http\n  host: localhost\n  port: 7000\n", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: "localhost", Port: 7000, AccessKey: key}},
		{name: "integer YAML port", fileYAML: "transport:\n  mode: http\n  port: 8080\n", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8080, AccessKey: key}},
		{name: "true YAML port", fileYAML: "transport:\n  mode: http\n  port: true\n", envKey: key,
			wantErr: "Invalid port"},
		{name: "false YAML port", fileYAML: "transport:\n  mode: http\n  port: false\n", envKey: key,
			wantErr: "Invalid port"},
		{name: "true YAML port ignored in stdio", fileYAML: "transport:\n  mode: stdio\n  port: true\n",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "false YAML port ignored in stdio", fileYAML: "transport:\n  mode: stdio\n  port: false\n",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "environment port overrides boolean YAML port", fileYAML: "transport:\n  mode: http\n  port: true\n", envPort: "9000", envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 9000, AccessKey: key}},
		{name: "flag port overrides boolean YAML port", fileYAML: "transport:\n  mode: http\n  port: false\n", envKey: key,
			flags: Flags{Port: num(8181)},
			want:  TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8181, AccessKey: key}},
		{name: "fractional YAML port", fileYAML: "transport:\n  mode: http\n  port: 8080.5\n", envKey: key,
			wantErr: "Invalid port"},
		{name: "fractional YAML port ignored in stdio", fileYAML: "transport:\n  mode: stdio\n  port: 8080.5\n",
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: 8080}},
		{name: "flags beat env", envMode: "stdio", envPort: "9000", envKey: key,
			flags: Flags{Transport: str("http"), Port: num(8181)},
			want:  TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: 8181, AccessKey: key}},
		{name: "IPv6 loopback", flags: Flags{Transport: str("http"), Host: str("::1")}, envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: "::1", Port: defaultTransportPort, AccessKey: key}},
		{name: "bracketed IPv6 loopback", flags: Flags{Transport: str("http"), Host: str("[::1]")}, envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: "::1", Port: defaultTransportPort, AccessKey: key}},
		{name: "unmatched bracket IPv6 host", flags: Flags{Transport: str("http"), Host: str("[::1")}, envKey: key,
			wantErr: "HTTP transport must listen on a loopback address"},
		{name: "host is lowercased", flags: Flags{Transport: str("http"), Host: str("LocalHost")}, envKey: key,
			want: TransportConfig{Mode: TransportHTTP, Host: "localhost", Port: defaultTransportPort, AccessKey: key}},
		{name: "stdio ignores host", flags: Flags{Host: str("0.0.0.0")},
			want: TransportConfig{Mode: TransportStdio, Host: "0.0.0.0", Port: defaultTransportPort}},
		{name: "stdio does not read the access key", envKey: key,
			want: TransportConfig{Mode: TransportStdio, Host: defaultTransportHost, Port: defaultTransportPort}},
		{name: "http without access key", flags: Flags{Transport: str("http")},
			wantErr: "HTTP access key is required"},
		{name: "http with short access key", flags: Flags{Transport: str("http")}, envKey: "too-short",
			wantErr: "HTTP access key is required"},
		{name: "access key whitespace is trimmed", flags: Flags{Transport: str("http")}, envKey: " " + key + "\n",
			want: TransportConfig{Mode: TransportHTTP, Host: defaultTransportHost, Port: defaultTransportPort, AccessKey: key}},
		{name: "short access key padded with a newline", flags: Flags{Transport: str("http")}, envKey: key[1:] + "\n",
			wantErr: "HTTP access key is required"},
		{name: "access key in file", fileYAML: "transport:\n  access_key: in-file\n",
			wantErr: "Access key is not allowed in the config file"},
		{name: "camelCase access key in file", fileYAML: "transport:\n  accessKey: in-file\n",
			wantErr: "Access key is not allowed in the config file"},
		{name: "non-loopback host", flags: Flags{Transport: str("http"), Host: str("0.0.0.0")}, envKey: key,
			wantErr: "HTTP transport must listen on a loopback address"},
		{name: "hostname that is not localhost", flags: Flags{Transport: str("http"), Host: str("example.com")}, envKey: key,
			wantErr: "HTTP transport must listen on a loopback address"},
		{name: "port out of range", flags: Flags{Transport: str("http"), Port: num(70000)}, envKey: key,
			wantErr: "Invalid port"},
		{name: "port not a number", envMode: "http", envPort: "eighty", envKey: key,
			wantErr: "Unable to decode configuration"},
		{name: "sse is not supported", flags: Flags{Transport: str("sse")},
			wantErr: "Invalid transport"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envMesheryURL, "")
			t.Setenv(envMesheryToken, "")
			t.Setenv(envLogLevel, "")
			t.Setenv(envLogFormat, "")
			t.Setenv(envTransportMode, tt.envMode)
			t.Setenv(envTransportHost, tt.envHost)
			t.Setenv(envTransportPort, tt.envPort)
			t.Setenv(envAccessKey, string(tt.envKey))

			path := ""
			if tt.fileYAML != "" {
				path = writeConfigFile(t, tt.fileYAML)
			}

			cfg, err := Load(path, tt.flags)
			if tt.wantErr != "" {
				if err == nil || errors.GetSDescription(err) != tt.wantErr {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Transport != tt.want {
				t.Errorf("Transport = %+v, want %+v", cfg.Transport, tt.want)
			}
		})
	}
}

func TestAccessKeyErrorsDoNotLeakKey(t *testing.T) {
	clearTransportEnv(t)
	t.Setenv(envMesheryURL, "")
	t.Setenv(envMesheryToken, "")
	t.Setenv(envLogLevel, "")
	t.Setenv(envLogFormat, "")
	http := "http"

	t.Run("too short", func(t *testing.T) {
		t.Setenv(envAccessKey, "short-secret")
		_, err := Load("", Flags{Transport: &http})
		if err == nil || strings.Contains(err.Error(), "short-secret") {
			t.Errorf("want an error without the key, got %v", err)
		}
	})
	t.Run("in config file", func(t *testing.T) {
		_, err := Load(writeConfigFile(t, "transport:\n  access_key: file-secret\n"), Flags{})
		if err == nil || strings.Contains(err.Error(), "file-secret") {
			t.Errorf("want an error without the key, got %v", err)
		}
	})
}

func TestInvalidURLErrorDoesNotLeakCredentials(t *testing.T) {
	t.Setenv(envMesheryToken, "")
	t.Setenv(envLogLevel, "")
	t.Setenv(envLogFormat, "")
	clearTransportEnv(t)
	for _, raw := range []string{"http://admin:s3cret@host:90x81", "ftp://admin:s3cret@host"} {
		t.Setenv(envMesheryURL, raw)
		_, err := Load("", Flags{})
		if err == nil {
			t.Fatalf("%s: expected an error", raw)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("password leaked into error: %v", err)
		}
	}
}

func TestTokenErrorsDoNotLeakToken(t *testing.T) {
	t.Setenv(envMesheryURL, "")
	t.Setenv(envLogLevel, "")
	t.Setenv(envLogFormat, "")
	t.Setenv(envMesheryToken, "super-secret")
	clearTransportEnv(t)

	_, err := Load(writeConfigFile(t, "meshery:\n  token: file-secret\n"), Flags{})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, secret := range []string{"super-secret", "file-secret"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("token leaked into error: %v", err)
		}
	}
}

// urlWithPassword builds a URL that embeds a password. It is built at run
// time so the test holds no URL literal with credentials, which gosec
// reports as hardcoded (G101).
func urlWithPassword(password string) string {
	u := url.URL{Scheme: "https", User: url.UserPassword("admin", password), Host: "meshery.example"}
	return u.String()
}

func TestRedactedURL(t *testing.T) {
	tests := []struct {
		url  string
		want string
	}{
		{url: "http://localhost:9081", want: "http://localhost:9081"},
		{url: urlWithPassword("s3cret"), want: urlWithPassword("xxxxx")},
		{url: "http://u:p@host:90x81", want: "<unparsable URL>"},
	}
	for _, tt := range tests {
		got := MesheryConfig{URL: tt.url}.RedactedURL()
		if got != tt.want {
			t.Errorf("RedactedURL(%q) = %q, want %q", tt.url, got, tt.want)
		}
	}
}

func TestSecretIsRedacted(t *testing.T) {
	cfg := Config{
		Meshery: MesheryConfig{URL: "http://x"},
		Auth:    AuthConfig{Token: "super-secret"},
	}
	b, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, out := range []string{fmt.Sprint(cfg), fmt.Sprintf("%+v", cfg), string(b)} {
		if strings.Contains(out, "super-secret") {
			t.Errorf("token leaked: %s", out)
		}
	}
}

func TestLoad_LogFormat(t *testing.T) {
	tests := []struct {
		name     string
		env      string
		fileYAML string
		want     string
		wantErr  string
	}{
		{name: "defaults to text", want: LogFormatText},
		{name: "json from env, case-insensitive", env: " JSON ", want: LogFormatJSON},
		{name: "json from file", fileYAML: "log:\n  format: json\n", want: LogFormatJSON},
		{name: "env beats file", env: "text", fileYAML: "log:\n  format: json\n", want: LogFormatText},
		{name: "invalid format", env: "xml", wantErr: "Invalid log format"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envMesheryURL, "")
			t.Setenv(envMesheryToken, "")
			t.Setenv(envLogLevel, "")
			t.Setenv(envLogFormat, "")
			t.Setenv(envLogFormat, tt.env)
			clearTransportEnv(t)

			path := ""
			if tt.fileYAML != "" {
				path = writeConfigFile(t, tt.fileYAML)
			}

			cfg, err := Load(path, Flags{})
			if tt.wantErr != "" {
				if err == nil || errors.GetSDescription(err) != tt.wantErr {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if cfg.Log.Format != tt.want {
				t.Errorf("Log.Format = %q, want %q", cfg.Log.Format, tt.want)
			}
		})
	}
}

func TestLoad_Toolsets(t *testing.T) {
	tests := []struct {
		name     string
		env      string
		fileYAML string
		flag     *string
		want     []string
		wantErr  string
	}{
		{name: "defaults to empty (all)", want: nil},
		{name: "env comma-separated with whitespace and duplicates", env: " Models , designs , models ", want: []string{"models", "designs"}},
		{name: "yaml list", fileYAML: "tools:\n  toolsets:\n    - components\n    - relationships\n", want: []string{"components", "relationships"}},
		{name: "env beats file", env: "designs", fileYAML: "tools:\n  toolsets:\n    - models\n", want: []string{"designs"}},
		{name: "flag beats env and file", env: "designs", fileYAML: "tools:\n  toolsets:\n    - models\n", flag: new("clusters"), want: []string{"clusters"}},
		{name: "explicit empty flag resets to all", env: "designs", fileYAML: "tools:\n  toolsets:\n    - models\n", flag: new(""), want: nil},
		{name: "empty env is unset, file applies", env: "", fileYAML: "tools:\n  toolsets:\n    - models\n", want: []string{"models"}},
		{name: "invalid toolset rejected", env: "models,unknown", wantErr: "Invalid MCP toolset"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(envMesheryURL, "")
			t.Setenv(envMesheryToken, "")
			t.Setenv(envLogLevel, "")
			t.Setenv(envLogFormat, "")
			t.Setenv(envToolsToolsets, tt.env)
			clearTransportEnv(t)

			path := ""
			if tt.fileYAML != "" {
				path = writeConfigFile(t, tt.fileYAML)
			}

			cfg, err := Load(path, Flags{Toolsets: tt.flag})
			if tt.wantErr != "" {
				if err == nil || errors.GetSDescription(err) != tt.wantErr {
					t.Fatalf("want error %q, got %v", tt.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(cfg.Tools.Toolsets) != len(tt.want) {
				t.Fatalf("Toolsets = %v, want %v", cfg.Tools.Toolsets, tt.want)
			}
			for i := range tt.want {
				if cfg.Tools.Toolsets[i] != tt.want[i] {
					t.Errorf("Toolsets[%d] = %q, want %q", i, cfg.Tools.Toolsets[i], tt.want[i])
				}
			}
		})
	}
}

func TestConfigErrorCodes_Unique(t *testing.T) {
	codes := []string{
		ErrReadConfigFileCode,
		ErrDecodeConfigCode,
		ErrInvalidMesheryURLCode,
		ErrInvalidLogLevelCode,
		ErrTokenInConfigFileCode,
		ErrInvalidTransportCode,
		ErrNonLoopbackHostCode,
		ErrInvalidPortCode,
		ErrAccessKeyRequiredCode,
		ErrAccessKeyInConfigFileCode,
		ErrInvalidLogFormatCode,
		ErrInvalidToolsetCode,
	}
	seen := make(map[string]bool, len(codes))
	for _, code := range codes {
		if seen[code] {
			t.Errorf("duplicate error code %q", code)
		}
		seen[code] = true
	}
}

func TestLoad_UnknownConfigKeysAreListed(t *testing.T) {
	t.Setenv(envMesheryURL, "")
	t.Setenv(envLogLevel, "")
	clearTransportEnv(t)
	path := writeConfigFile(t, "meshery:\n  ur1: https://file.example:9081\nlog:\n  levle: debug\n  level: info\n")

	_, err := Load(path, Flags{})
	if err == nil {
		t.Fatal("want an error for unknown keys, got nil")
	}
	if got := errors.GetCode(err); got != ErrUnknownConfigKeysCode {
		t.Errorf("code = %q, want %q", got, ErrUnknownConfigKeysCode)
	}
	if ld := errors.GetLDescription(err); !strings.Contains(ld, "log.levle, meshery.ur1") {
		t.Errorf("long description %q does not list the unknown keys in order", ld)
	}
}

// The example config documents every setting, so it must load.
func TestLoad_ExampleConfig(t *testing.T) {
	t.Setenv(envMesheryURL, "")
	t.Setenv(envLogLevel, "")
	t.Setenv(envLogFormat, "")
	t.Setenv(envToolsToolsets, "")
	clearTransportEnv(t)
	if _, err := Load(filepath.Join("..", "..", "config_example.yml"), Flags{}); err != nil {
		t.Fatalf("config_example.yml: %v", err)
	}
}
