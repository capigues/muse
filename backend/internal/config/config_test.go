package config

import "testing"

func TestLoadStorageConfig(t *testing.T) {
	tests := []struct {
		name       string
		env        map[string]string
		wantDriver string
		wantBucket string
		wantKey    string
		wantSecret string
		wantEndpt  string
	}{
		{
			name:       "defaults to local when no endpoint set",
			env:        map[string]string{},
			wantDriver: "local",
			wantBucket: "muse-media",
			wantKey:    "minioadmin",
			wantSecret: "minioadmin",
			wantEndpt:  "http://localhost:9000",
		},
		{
			name: "auto-selects s3 from R2 env vars",
			env: map[string]string{
				"R2_ENDPOINT":          "https://acct.r2.cloudflarestorage.com",
				"R2_BUCKET":            "muse-prod",
				"R2_ACCESS_KEY_ID":     "r2-key",
				"R2_SECRET_ACCESS_KEY": "r2-secret",
			},
			wantDriver: "s3",
			wantBucket: "muse-prod",
			wantKey:    "r2-key",
			wantSecret: "r2-secret",
			wantEndpt:  "https://acct.r2.cloudflarestorage.com",
		},
		{
			name: "honors explicit STORAGE_DRIVER override with S3 fallback",
			env: map[string]string{
				"STORAGE_DRIVER": "local",
				"S3_ENDPOINT":    "http://minio:9000",
				"S3_BUCKET":      "local-bucket",
			},
			wantDriver: "local",
			wantBucket: "local-bucket",
			wantKey:    "minioadmin",
			wantSecret: "minioadmin",
			wantEndpt:  "http://minio:9000",
		},
	}

	keys := []string{
		"STORAGE_DRIVER", "R2_ENDPOINT", "S3_ENDPOINT",
		"R2_BUCKET", "S3_BUCKET", "R2_ACCESS_KEY_ID", "S3_ACCESS_KEY",
		"R2_SECRET_ACCESS_KEY", "S3_SECRET_KEY",
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			for _, k := range keys {
				t.Setenv(k, tc.env[k])
			}
			cfg := Load()
			if cfg.StorageDriver != tc.wantDriver {
				t.Errorf("StorageDriver = %q, want %q", cfg.StorageDriver, tc.wantDriver)
			}
			if cfg.S3Bucket != tc.wantBucket {
				t.Errorf("S3Bucket = %q, want %q", cfg.S3Bucket, tc.wantBucket)
			}
			if cfg.S3AccessKey != tc.wantKey {
				t.Errorf("S3AccessKey = %q, want %q", cfg.S3AccessKey, tc.wantKey)
			}
			if cfg.S3SecretKey != tc.wantSecret {
				t.Errorf("S3SecretKey = %q, want %q", cfg.S3SecretKey, tc.wantSecret)
			}
			if cfg.S3Endpoint != tc.wantEndpt {
				t.Errorf("S3Endpoint = %q, want %q", cfg.S3Endpoint, tc.wantEndpt)
			}
		})
	}
}
