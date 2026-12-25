package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	AppEnv     string
	AppVersion string
	HTTPAddr   string
	LogFormat  string

	PostgresHost     string
	PostgresPort     int
	PostgresUser     string
	PostgresPassword string
	PostgresDB       string
	PostgresSSLMode  string

	RedisHost     string
	RedisPort     int
	RedisPassword string
	RedisDB       int

	RabbitMQHost     string
	RabbitMQPort     int
	RabbitMQUser     string
	RabbitMQPassword string
	RabbitMQVHost    string

	MinIOEndpoint  string
	MinIOAccessKey string
	MinIOSecretKey string
	MinIOUseSSL    bool
	MinIOBucket    string

	JWTSecret          string
	EncryptionKey      string
	ScanWorkspace      string
	ScanHostWorkspace  string
	ScanHostCache      string
	ScanHostHome       string
	ScanContainerHome  string
	ScanSources        string
	ScanHostSources    string
	ScannerNetwork     string
	SonarQubeURL       string
	SonarQubePassword  string
	OpenAIAPIKey       string
	OpenAIBaseURL      string
	OpenAIModel        string
	AgentURL           string
	AgentToken         string
	AgentWorkspace     string
	AgentHostWorkspace string
	OllamaBaseURL      string
	OllamaModel        string
	AgentMaxSteps      int
	AgentMaxRetries    int
}

func Load() (Config, error) {
	cfg := Config{
		AppEnv:     getenv("APP_ENV", "development"),
		AppVersion: getenv("APP_VERSION", "0.1.0"),
		HTTPAddr:   getenv("HTTP_ADDR", ":3000"),
		LogFormat:  getenv("LOG_FORMAT", "json"),

		PostgresHost:     os.Getenv("POSTGRES_HOST"),
		PostgresUser:     os.Getenv("POSTGRES_USER"),
		PostgresPassword: os.Getenv("POSTGRES_PASSWORD"),
		PostgresDB:       os.Getenv("POSTGRES_DB"),
		PostgresSSLMode:  getenv("POSTGRES_SSLMODE", "disable"),

		RedisHost:     os.Getenv("REDIS_HOST"),
		RedisPassword: os.Getenv("REDIS_PASSWORD"),

		RabbitMQHost:     os.Getenv("RABBITMQ_HOST"),
		RabbitMQUser:     os.Getenv("RABBITMQ_USER"),
		RabbitMQPassword: os.Getenv("RABBITMQ_PASSWORD"),
		RabbitMQVHost:    getenv("RABBITMQ_VHOST", "/"),

		MinIOEndpoint:  os.Getenv("MINIO_ENDPOINT"),
		MinIOAccessKey: os.Getenv("MINIO_ROOT_USER"),
		MinIOSecretKey: os.Getenv("MINIO_ROOT_PASSWORD"),
		MinIOBucket:    getenv("MINIO_BUCKET", "bugcodeshield"),

		JWTSecret:          os.Getenv("JWT_SECRET"),
		EncryptionKey:      os.Getenv("ENCRYPTION_KEY"),
		ScanWorkspace:      getenv("SCAN_WORKSPACE", "/var/lib/bugcodeshield/scans"),
		ScanHostWorkspace:  getenv("SCAN_HOST_WORKSPACE", "./data/scans"),
		ScanHostCache:      os.Getenv("SCAN_HOST_CACHE"),
		ScanHostHome:       os.Getenv("SCAN_HOST_HOME"),
		ScanContainerHome:  getenv("SCAN_CONTAINER_HOME", "/host-home"),
		ScanSources:        getenv("SCAN_SOURCES", "/var/lib/bugcodeshield/sources"),
		ScanHostSources:    os.Getenv("SCAN_HOST_SOURCES"),
		ScannerNetwork:     os.Getenv("SCANNER_NETWORK"),
		SonarQubeURL:       os.Getenv("SONARQUBE_URL"),
		SonarQubePassword:  os.Getenv("SONARQUBE_ADMIN_PASSWORD"),
		OpenAIAPIKey:       os.Getenv("OPENAI_API_KEY"),
		OpenAIBaseURL:      getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIModel:        getenv("OPENAI_MODEL", "gpt-4o-mini"),
		AgentURL:           getenv("AGENT_URL", "http://127.0.0.1:8088"),
		AgentToken:         strings.TrimSpace(os.Getenv("AGENT_TOKEN")),
		AgentWorkspace:     getenv("AGENT_WORKSPACE", "/var/lib/bugcodeshield/agent"),
		AgentHostWorkspace: getenv("AGENT_HOST_WORKSPACE", "./data/agent"),
		OllamaBaseURL:      getenv("OLLAMA_BASE_URL", "http://127.0.0.1:11434"),
		OllamaModel:        getenv("OLLAMA_MODEL", "mistral:latest"),
	}

	var err error
	cfg.PostgresPort, err = getenvInt("POSTGRES_PORT", 5432)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisPort, err = getenvInt("REDIS_PORT", 6379)
	if err != nil {
		return Config{}, err
	}
	cfg.RedisDB, err = getenvInt("REDIS_DB", 0)
	if err != nil {
		return Config{}, err
	}
	cfg.RabbitMQPort, err = getenvInt("RABBITMQ_PORT", 5672)
	if err != nil {
		return Config{}, err
	}
	cfg.MinIOUseSSL, err = getenvBool("MINIO_USE_SSL", false)
	if err != nil {
		return Config{}, err
	}
	cfg.AgentMaxSteps, err = getenvInt("AGENT_MAX_STEPS", 20)
	if err != nil {
		return Config{}, err
	}
	cfg.AgentMaxRetries, err = getenvInt("AGENT_MAX_RETRIES", 3)
	if err != nil {
		return Config{}, err
	}

	required := map[string]string{
		"POSTGRES_HOST":       cfg.PostgresHost,
		"POSTGRES_USER":       cfg.PostgresUser,
		"POSTGRES_PASSWORD":   cfg.PostgresPassword,
		"POSTGRES_DB":         cfg.PostgresDB,
		"REDIS_HOST":          cfg.RedisHost,
		"REDIS_PASSWORD":      cfg.RedisPassword,
		"RABBITMQ_HOST":       cfg.RabbitMQHost,
		"RABBITMQ_USER":       cfg.RabbitMQUser,
		"RABBITMQ_PASSWORD":   cfg.RabbitMQPassword,
		"MINIO_ENDPOINT":      cfg.MinIOEndpoint,
		"MINIO_ROOT_USER":     cfg.MinIOAccessKey,
		"MINIO_ROOT_PASSWORD": cfg.MinIOSecretKey,
		"JWT_SECRET":          cfg.JWTSecret,
		"ENCRYPTION_KEY":      cfg.EncryptionKey,
	}
	var missing []string
	for name, value := range required {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return Config{}, fmt.Errorf("missing required environment variables: %s", strings.Join(missing, ", "))
	}

	if err := cfg.checkSecrets(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

// publishedEncryptionKey shipped in .env.example, so anyone can read it.
const publishedEncryptionKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

// checkSecrets refuses the values from .env.example. They are public: with the
// JWT secret anyone can sign a login token for any user.
func (c Config) checkSecrets() error {
	const hint = "run ./scripts/setup.sh to generate a new one"
	if strings.HasPrefix(c.JWTSecret, "change-me") || len(c.JWTSecret) < 32 {
		return fmt.Errorf("JWT_SECRET is a placeholder or shorter than 32 characters; %s", hint)
	}
	if strings.EqualFold(c.EncryptionKey, publishedEncryptionKey) {
		return fmt.Errorf("ENCRYPTION_KEY is the published example value; %s", hint)
	}
	if strings.HasPrefix(c.AgentToken, "change-me") {
		return fmt.Errorf("AGENT_TOKEN is a placeholder; %s", hint)
	}
	return nil
}

func (c Config) PostgresDSN() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.PostgresUser, c.PostgresPassword),
		Host:     net.JoinHostPort(c.PostgresHost, strconv.Itoa(c.PostgresPort)),
		Path:     "/" + c.PostgresDB,
		RawQuery: url.Values{"sslmode": {c.PostgresSSLMode}}.Encode(),
	}
	return u.String()
}

func (c Config) RedisAddr() string {
	return fmt.Sprintf("%s:%d", c.RedisHost, c.RedisPort)
}

func (c Config) RabbitMQURL() string {
	user := url.UserPassword(c.RabbitMQUser, c.RabbitMQPassword)
	host := net.JoinHostPort(c.RabbitMQHost, strconv.Itoa(c.RabbitMQPort))
	return "amqp://" + user.String() + "@" + host + "/" + url.PathEscape(strings.TrimPrefix(c.RabbitMQVHost, "/"))
}

func getenv(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getenvInt(key string, fallback int) (int, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid integer for %s: %q", key, raw)
	}
	return value, nil
}

func getenvBool(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid boolean for %s: %q", key, raw)
	}
	return value, nil
}
