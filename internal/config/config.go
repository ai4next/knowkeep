package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds all configuration for the KnowKeep services.
// Values are populated from environment variables with sensible defaults for local dev.
type Config struct {
	ServiceName string
	ServicePort int
	Environment string

	Postgres PostgresConfig
	Redis    RedisConfig
	NATS     NATSConfig
	MinIO    MinIOConfig
	Neo4j    Neo4jConfig
	Milvus   MilvusConfig
}

type PostgresConfig struct {
	Host     string
	Port     int
	Database string
	User     string
	Password string
}

func (c PostgresConfig) DSN() string {
	return fmt.Sprintf("postgres://%s:%s@%s:%d/%s?sslmode=disable",
		c.User, c.Password, c.Host, c.Port, c.Database)
}

type RedisConfig struct {
	Address  string
	Password string
	DB       int
}

type NATSConfig struct {
	URL string
}

type MinIOConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	Bucket    string
	UseSSL    bool
}

type Neo4jConfig struct {
	URI      string
	User     string
	Password string
}

type MilvusConfig struct {
	Address string
}

func Load() *Config {
	return &Config{
		ServiceName: envStr("SERVICE_NAME", "knowkeep"),
		ServicePort: envInt("SERVICE_PORT", 8080),
		Environment: envStr("ENVIRONMENT", "development"),
		Postgres: PostgresConfig{
			Host:     envStr("PGHOST", "localhost"),
			Port:     envInt("PGPORT", 5432),
			Database: envStr("PGDATABASE", "knowkeep"),
			User:     envStr("PGUSER", "knowkeep"),
			Password: envStr("PGPASSWORD", "knowkeep-dev"),
		},
		Redis: RedisConfig{
			Address:  envStr("REDIS_ADDR", "localhost:6379"),
			Password: envStr("REDIS_PASSWORD", ""),
			DB:       envInt("REDIS_DB", 0),
		},
		NATS: NATSConfig{
			URL: envStr("NATS_URL", "nats://localhost:4222"),
		},
		MinIO: MinIOConfig{
			Endpoint:  envStr("MINIO_ENDPOINT", "localhost:9000"),
			AccessKey: envStr("MINIO_ACCESS_KEY", "knowkeep"),
			SecretKey: envStr("MINIO_SECRET_KEY", "knowkeep-dev"),
			Bucket:    envStr("MINIO_BUCKET", "knowkeep"),
			UseSSL:    envBool("MINIO_USE_SSL", false),
		},
		Neo4j: Neo4jConfig{
			URI:      envStr("NEO4J_URI", "bolt://localhost:7687"),
			User:     envStr("NEO4J_USER", "neo4j"),
			Password: envStr("NEO4J_PASSWORD", "knowkeep-dev"),
		},
		Milvus: MilvusConfig{
			Address: envStr("MILVUS_ADDR", "localhost:19530"),
		},
	}
}

func envStr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}