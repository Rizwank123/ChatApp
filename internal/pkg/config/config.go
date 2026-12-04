package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/viper"
)

const SourceKey = "CONFIG_SOURCE"
const SourceEnv = "ENVIRONMENT"

// secretFileEnv maps a config environment variable to the environment variable
// that holds the path to a Docker secret file (mounted at /run/secrets/).
// When both are set, the secret file value takes precedence.
var secretFileEnv = map[string]string{
	"DB_PASSWORD":          "DB_PASSWORD_FILE",
	"SWAGGER_PASSWORD":     "SWAGGER_PASSWORD_FILE",
	"AUTH_SECRET":          "AUTH_SECRET_FILE",
	"MINIO_SECRET_KEY":     "MINIO_SECRET_KEY_FILE",
}

// readSecretFile reads a Docker secret file and returns its trimmed contents.
func readSecretFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read secret file %q: %w", path, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// applySecretFiles overlays config values from Docker secret files when the
// corresponding *_FILE environment variable points at an existing file.
func applySecretFiles() error {
	for envVar, fileEnvVar := range secretFileEnv {
		filePath := os.Getenv(fileEnvVar)
		if filePath == "" {
			continue
		}
		value, err := readSecretFile(filePath)
		if err != nil {
			return err
		}
		viper.Set(envVar, value)
	}
	return nil
}

type ChatApiConfig struct {
	AppName string `mapstructure:"APP_NAME"`
	AppEnv  string `mapstructure:"APP_ENV"`
	AppPort int    `mapstructure:"APP_PORT"`

	DatabaseHost     string `mapstructure:"DB_HOST"`
	DatabasePort     string `mapstructure:"DB_PORT"`
	DatabaseUsername string `mapstructure:"DB_USERNAME"`
	DatabasePassword string `mapstructure:"DB_PASSWORD"`
	DatabaseName     string `mapstructure:"DB_DATABASE_NAME"`

	SwaggerHostUrl    string `mapstructure:"SWAGGER_HOST_URL"`
	SwaggerHostScheme string `mapstructure:"SWAGGER_HOST_SCHEME"`
	SwaggerUsername   string `mapstructure:"SWAGGER_USERNAME"`
	SwaggerPassword   string `mapstructure:"SWAGGER_PASSWORD"`

	AuthSecret       string `mapstructure:"AUTH_SECRET"`
	AuthExpiryPeriod int    `mapstructure:"AUTH_EXPIRY_PERIOD"`

	StorageProvider string `mapstructure:"STORAGE_PROVIDER"`
	MinIOEndpoint   string `mapstructure:"MINIO_ENDPOINT"`
	MinIOAccessKey  string `mapstructure:"MINIO_ACCESS_KEY"`
	MinIOSecretKey  string `mapstructure:"MINIO_SECRET_KEY"`
	MinIOBucket     string `mapstructure:"MINIO_BUCKET"`
	MinIOUseSSL     bool   `mapstructure:"MINIO_USE_SSL"`
	MinIORegion     string `mapstructure:"MINIO_REGION"`
	MinIOPublicURL  string `mapstructure:"MINIO_PUBLIC_URL"`
}

type Options struct {
	ConfigFile       string
	ConfigFileSource string
}

func NewConfig(opt Options) (ChatApiConfig, error) {
	return NewFromEnvironmentVariable(opt)
}

func NewFromEnvironmentVariable(opt Options) (cfg ChatApiConfig, err error) {
	viper.SetConfigFile(opt.ConfigFile)
	viper.SetConfigType("env")

	// Read config file if present (.env). Production containers typically pass
	// configuration via environment variables instead (docker --env-file / -e).
	if _, statErr := os.Stat(opt.ConfigFile); statErr == nil {
		if err := viper.ReadInConfig(); err != nil {
			return cfg, fmt.Errorf("failed to read config file: %v", err)
		}
	}

	// Allow environment variables (e.g. from docker --env-file) to override
	// or supply config values when no .env file is present.
	viper.AutomaticEnv()

	// Overlay values from Docker secret files (mounted at /run/secrets/).
	if err := applySecretFiles(); err != nil {
		return cfg, err
	}

	cfg = ChatApiConfig{}
	err = viper.Unmarshal(&cfg)
	if err != nil {
		return cfg, fmt.Errorf("failed to load configuration: %v", err)
	}

	return cfg, nil

}
