package config

import (
	"testing"

	"github.com/jackc/pgx/v5"
	amqp "github.com/rabbitmq/amqp091-go"
)

func TestLoadRequiresSecrets(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("POSTGRES_PASSWORD", "")
	t.Setenv("POSTGRES_DB", "")
	t.Setenv("REDIS_HOST", "")
	t.Setenv("REDIS_PASSWORD", "")
	t.Setenv("RABBITMQ_HOST", "")
	t.Setenv("RABBITMQ_USER", "")
	t.Setenv("RABBITMQ_PASSWORD", "")
	t.Setenv("MINIO_ENDPOINT", "")
	t.Setenv("MINIO_ROOT_USER", "")
	t.Setenv("MINIO_ROOT_PASSWORD", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("ENCRYPTION_KEY", "")

	_, err := Load()
	if err == nil {
		t.Fatal("expected missing environment variables to fail")
	}
}

func TestLoadSucceedsWithRequiredVars(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_USER", "bugcodeshield")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	t.Setenv("POSTGRES_DB", "bugcodeshield")
	t.Setenv("REDIS_HOST", "redis")
	t.Setenv("REDIS_PASSWORD", "secret")
	t.Setenv("RABBITMQ_HOST", "rabbitmq")
	t.Setenv("RABBITMQ_USER", "bugcodeshield")
	t.Setenv("RABBITMQ_PASSWORD", "secret")
	t.Setenv("MINIO_ENDPOINT", "minio:9000")
	t.Setenv("MINIO_ROOT_USER", "bugcodeshield")
	t.Setenv("MINIO_ROOT_PASSWORD", "secret-secret")
	t.Setenv("JWT_SECRET", "test-jwt-secret-which-is-long-enough")
	t.Setenv("ENCRYPTION_KEY", "8f1d0c6a5b7e4f3291a0c4d8e2b6f7135c9a8e7d6b5f4c3a2918070605f4e3d2")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.HTTPAddr != ":3000" {
		t.Fatalf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.RedisAddr() != "redis:6379" {
		t.Fatalf("RedisAddr = %q", cfg.RedisAddr())
	}
}

func TestGetenvBoolRejectsGarbage(t *testing.T) {
	t.Setenv("MINIO_USE_SSL", "not-a-bool")
	t.Setenv("POSTGRES_HOST", "postgres")
	t.Setenv("POSTGRES_USER", "bugcodeshield")
	t.Setenv("POSTGRES_PASSWORD", "secret")
	t.Setenv("POSTGRES_DB", "bugcodeshield")
	t.Setenv("REDIS_HOST", "redis")
	t.Setenv("REDIS_PASSWORD", "secret")
	t.Setenv("RABBITMQ_HOST", "rabbitmq")
	t.Setenv("RABBITMQ_USER", "bugcodeshield")
	t.Setenv("RABBITMQ_PASSWORD", "secret")
	t.Setenv("MINIO_ENDPOINT", "minio:9000")
	t.Setenv("MINIO_ROOT_USER", "bugcodeshield")
	t.Setenv("MINIO_ROOT_PASSWORD", "secret-secret")
	t.Setenv("JWT_SECRET", "test-jwt-secret-which-is-long-enough")
	t.Setenv("ENCRYPTION_KEY", "8f1d0c6a5b7e4f3291a0c4d8e2b6f7135c9a8e7d6b5f4c3a2918070605f4e3d2")

	_, err := Load()
	if err == nil {
		t.Fatal("expected invalid boolean to fail")
	}
}

func TestCheckSecretsRejectsPublishedValues(t *testing.T) {
	good := Config{JWTSecret: "test-jwt-secret-which-is-long-enough", EncryptionKey: "anything-else"}
	if err := good.checkSecrets(); err != nil {
		t.Fatal(err)
	}
	for name, change := range map[string]func(*Config){
		"example jwt":   func(c *Config) { c.JWTSecret = "change-me-jwt-secret-please-use-setup-script" },
		"short jwt":     func(c *Config) { c.JWTSecret = "short" },
		"example key":   func(c *Config) { c.EncryptionKey = publishedEncryptionKey },
		"example agent": func(c *Config) { c.AgentToken = "change-me-agent-token" },
	} {
		cfg := good
		change(&cfg)
		if cfg.checkSecrets() == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestConnectionURLsEscapePasswords(t *testing.T) {
	c := Config{
		PostgresUser: "u", PostgresPassword: "p@ss/w:rd?", PostgresHost: "db", PostgresPort: 5432, PostgresDB: "app", PostgresSSLMode: "disable",
		RabbitMQUser: "u", RabbitMQPassword: "p@ss/w:rd?", RabbitMQHost: "mq", RabbitMQPort: 5672, RabbitMQVHost: "/",
	}
	pg, err := pgx.ParseConfig(c.PostgresDSN())
	if err != nil || pg.Password != c.PostgresPassword || pg.Host != "db" || pg.Database != "app" {
		t.Fatalf("postgres: %v %+v", err, pg)
	}
	for vhost, want := range map[string]string{"/": "/", "jobs": "jobs"} {
		c.RabbitMQVHost = vhost
		mq, err := amqp.ParseURI(c.RabbitMQURL())
		if err != nil || mq.Password != c.RabbitMQPassword || mq.Vhost != want {
			t.Fatalf("rabbitmq %s: %v %+v", vhost, err, mq)
		}
	}
}
