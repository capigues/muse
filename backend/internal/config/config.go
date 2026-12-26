package config

import "os"

type Config struct {
	Port          string
	DatabaseURL   string
	StorageDriver string
	S3Endpoint    string
	S3Region      string
	S3Bucket      string
	S3AccessKey   string
	S3SecretKey   string
	R2PublicURL   string
	JWTSecret     string
}

func Load() Config {
	endpoint := firstEnv("R2_ENDPOINT", "S3_ENDPOINT")
	driver := os.Getenv("STORAGE_DRIVER")
	if driver == "" {
		if endpoint != "" {
			driver = "s3"
		} else {
			driver = "local"
		}
	}

	return Config{
		Port:          getEnv("PORT", "8080"),
		DatabaseURL:   getEnv("DATABASE_URL", "postgres://muse:muse@localhost:5432/muse?sslmode=disable"),
		StorageDriver: driver,
		S3Endpoint:    defaultIfEmpty(endpoint, "http://localhost:9000"),
		S3Region:      firstEnvDefault("R2_REGION", "S3_REGION", "auto"),
		S3Bucket:      firstEnvDefault("R2_BUCKET", "S3_BUCKET", "muse-media"),
		S3AccessKey:   firstEnvDefault("R2_ACCESS_KEY_ID", "S3_ACCESS_KEY", "minioadmin"),
		S3SecretKey:   firstEnvDefault("R2_SECRET_ACCESS_KEY", "S3_SECRET_KEY", "minioadmin"),
		R2PublicURL:   os.Getenv("R2_PUBLIC_URL"),
		JWTSecret:     getEnv("JWT_SECRET", "dev-secret"),
	}
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func firstEnv(keys ...string) string {
	for _, k := range keys {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return ""
}

func firstEnvDefault(primary, secondary, fallback string) string {
	if v := firstEnv(primary, secondary); v != "" {
		return v
	}
	return fallback
}

func defaultIfEmpty(val, fallback string) string {
	if val != "" {
		return val
	}
	return fallback
}
