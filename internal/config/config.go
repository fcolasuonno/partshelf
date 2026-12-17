package config

import (
	"os"
	"path/filepath"
	"strings"
)

// Config holds application runtime configuration loaded from environment variables.
type Config struct {
	Port               string
	DataDir            string
	DBPath             string
	MediaDir           string
	AuthUser           string
	AuthPass           string
	APIToken           string
	MCPToken           string
	OAuthClientID      string
	OAuthClientSecret  string
	TrustedProxyHeader string
	BaseURL            string
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	dataDir := getEnv("DATA_DIR", "/data")
	baseURL := strings.TrimRight(getEnv("BASE_URL", "http://localhost:8080"), "/")
	apiToken := getEnv("API_TOKEN", "")
	mcpToken := getEnv("MCP_TOKEN", apiToken)
	if apiToken == "" {
		apiToken = mcpToken
	}

	return Config{
		Port:               getEnv("PORT", "8080"),
		DataDir:            dataDir,
		DBPath:             filepath.Join(dataDir, "inventory.db"),
		MediaDir:           filepath.Join(dataDir, "media"),
		AuthUser:           getEnv("AUTH_USER", ""),
		AuthPass:           getEnv("AUTH_PASS", ""),
		APIToken:           apiToken,
		MCPToken:           mcpToken,
		OAuthClientID:      getEnv("OAUTH_CLIENT_ID", ""),
		OAuthClientSecret:  getEnv("OAUTH_CLIENT_SECRET", ""),
		TrustedProxyHeader: getEnv("TRUSTED_PROXY_HEADER", ""),
		BaseURL:            baseURL,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
