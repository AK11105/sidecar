// Package config reads Sidecar's TOML config, the local access token and
// adapter keys. Keys never live in the config file: an adapter's key is
// "env:NAME" (read from the environment) or "keychain" (read from the
// system keychain, saved there by `sidecar setup`).
package config

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/zalando/go-keyring"
)

// KeyringService is the service name keys are saved under.
const KeyringService = "sidecar"

// DefaultListen is the only address Sidecar listens on unless told otherwise.
const DefaultListen = "127.0.0.1:8788"

// Config is the whole config file.
type Config struct {
	Listen         string                   `toml:"listen"`
	DefaultAdapter string                   `toml:"default_adapter"`
	LogPrompts     bool                     `toml:"log_prompts"`
	Cache          CacheConfig              `toml:"cache"`
	Adapters       map[string]AdapterConfig `toml:"adapters"`
	Presets        map[string]PresetConfig  `toml:"presets"`
}

// CacheConfig is the [cache] table. The cache is used only by requests that
// set use_cache.
type CacheConfig struct {
	// TTL is how long a saved answer stays usable, as a Go duration such as "168h".
	TTL string `toml:"ttl,omitempty"`
}

// CacheTTL parses the cache's TTL; zero means the default.
func (c *Config) CacheTTL() (time.Duration, error) {
	if c.Cache.TTL == "" {
		return 0, nil
	}
	d, err := time.ParseDuration(c.Cache.TTL)
	if err != nil {
		return 0, fmt.Errorf("cache ttl %q: %w", c.Cache.TTL, err)
	}
	return d, nil
}

// AdapterConfig is one [adapters.<name>] table.
type AdapterConfig struct {
	Type         string `toml:"type"` // "claude-code", "codex" or "openai-compatible"
	Path         string `toml:"path,omitempty"`
	BaseURL      string `toml:"base_url,omitempty"`
	Key          string `toml:"key,omitempty"`
	Concurrency  int    `toml:"concurrency,omitempty"`
	NativeSchema *bool  `toml:"native_schema,omitempty"`
	// Warm keeps this many Claude Code processes started and waiting, per
	// model and system prompt, to hide start-up time. 0 turns it off.
	Warm int `toml:"warm,omitempty"`
	// IgnoreUserConfig runs Codex without the user's own Codex settings.
	IgnoreUserConfig bool `toml:"ignore_user_config,omitempty"`
}

// PresetConfig is one [presets.<name>] table.
type PresetConfig struct {
	Model      string `toml:"model"`
	System     string `toml:"system,omitempty"`
	Schema     string `toml:"schema,omitempty"`
	SchemaFile string `toml:"schema_file,omitempty"`
	Retries    *int   `toml:"retries,omitempty"`
}

// Dir is Sidecar's folder: $SIDECAR_HOME, else the user's config folder
// (%AppData%\sidecar on Windows, ~/.config/sidecar on Linux).
func Dir() (string, error) {
	if d := os.Getenv("SIDECAR_HOME"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "sidecar"), nil
}

// Path is the config file's path.
func Path() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "config.toml"), nil
}

// Load reads the config file. A missing file gives an empty config.
func Load() (*Config, error) {
	p, err := Path()
	if err != nil {
		return nil, err
	}
	return LoadFile(p)
}

// LoadFile reads a config file.
func LoadFile(p string) (*Config, error) {
	c := &Config{}
	if _, err := toml.DecodeFile(p, c); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", p, err)
	}
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	if c.Adapters == nil {
		c.Adapters = map[string]AdapterConfig{}
	}
	if c.Presets == nil {
		c.Presets = map[string]PresetConfig{}
	}
	return c, c.Validate()
}

// Validate checks names, types and keys.
func (c *Config) Validate() error {
	for name, a := range c.Adapters {
		if name == "" || name == "preset" || strings.ContainsAny(name, "/ ") {
			return fmt.Errorf("adapter name %q is not allowed", name)
		}
		switch a.Type {
		case "claude-code", "codex":
		case "openai-compatible":
			if a.BaseURL == "" {
				return fmt.Errorf("adapter %q needs base_url", name)
			}
		default:
			return fmt.Errorf("adapter %q has unknown type %q", name, a.Type)
		}
		if a.Key != "" && a.Key != "keychain" && !strings.HasPrefix(a.Key, "env:") {
			return fmt.Errorf(`adapter %q: key must be "keychain" or "env:NAME", never the key itself`, name)
		}
	}
	if _, err := c.CacheTTL(); err != nil {
		return err
	}
	if c.DefaultAdapter != "" {
		if _, ok := c.Adapters[c.DefaultAdapter]; !ok {
			return fmt.Errorf("default_adapter %q is not configured", c.DefaultAdapter)
		}
	}
	for name, p := range c.Presets {
		if p.Model == "" {
			return fmt.Errorf("preset %q needs model", name)
		}
		if p.Schema != "" && p.SchemaFile != "" {
			return fmt.Errorf("preset %q: use schema or schema_file, not both", name)
		}
	}
	return nil
}

// Save writes the config file.
func (c *Config) Save() error {
	p, err := Path()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	return toml.NewEncoder(f).Encode(c)
}

// ResolveKey reads an adapter's key.
func ResolveKey(adapter, spec string) (string, error) {
	switch {
	case spec == "":
		return "", nil
	case spec == "keychain":
		k, err := keyring.Get(KeyringService, adapter)
		if err != nil {
			return "", fmt.Errorf("adapter %q: no key in the system keychain (run `sidecar setup`): %w", adapter, err)
		}
		return k, nil
	case strings.HasPrefix(spec, "env:"):
		name := strings.TrimPrefix(spec, "env:")
		k := os.Getenv(name)
		if k == "" {
			return "", fmt.Errorf("adapter %q: environment variable %s is empty", adapter, name)
		}
		return k, nil
	}
	return "", fmt.Errorf("adapter %q: bad key setting", adapter)
}

// SaveKey stores an adapter's key in the system keychain.
func SaveKey(adapter, key string) error {
	return keyring.Set(KeyringService, adapter, key)
}

// PresetSchema returns a preset's schema as JSON, reading schema_file
// relative to the config folder.
func PresetSchema(p PresetConfig) (json.RawMessage, error) {
	switch {
	case p.Schema != "":
		return json.RawMessage(p.Schema), nil
	case p.SchemaFile != "":
		path := p.SchemaFile
		if !filepath.IsAbs(path) {
			d, err := Dir()
			if err != nil {
				return nil, err
			}
			path = filepath.Join(d, path)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		return json.RawMessage(b), nil
	}
	return nil, nil
}

// Token returns the local access token, making one on first use.
func Token() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	p := filepath.Join(d, "token")
	if b, err := os.ReadFile(p); err == nil {
		if t := strings.TrimSpace(string(b)); t != "" {
			return t, nil
		}
	}
	return RotateToken()
}

// RotateToken replaces the local access token.
func RotateToken() (string, error) {
	d, err := Dir()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	t := "sc-" + hex.EncodeToString(b)
	if err := os.WriteFile(filepath.Join(d, "token"), []byte(t+"\n"), 0o600); err != nil {
		return "", err
	}
	return t, nil
}

// TokenMatches compares tokens in constant time.
func TokenMatches(got, want string) bool {
	return want != "" && subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}
