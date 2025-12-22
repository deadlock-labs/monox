// Package cache provides Google Cloud Storage remote caching for monox.
package cache

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"cloud.google.com/go/storage"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// GCSCache implements remote caching using Google Cloud Storage.
type GCSCache struct {
	client        *storage.Client
	bucket        string
	prefix        string
	workspaceRoot string
	readOnly      bool
}

// GCSConfig holds GCS cache configuration.
type GCSConfig struct {
	Bucket          string
	Prefix          string
	Project         string
	CredentialsFile string
	CredentialsJSON string
	ReadOnly        bool
}

// NewGCSCache creates a new GCS cache client.
func NewGCSCache(ctx context.Context, cfg GCSConfig, workspaceRoot string) (*GCSCache, error) {
	var opts []option.ClientOption

	if cfg.CredentialsFile != "" {
		opts = append(opts, option.WithCredentialsFile(cfg.CredentialsFile)) //nolint:staticcheck // WithCredentialsFile is valid for GCS client
	} else if cfg.CredentialsJSON != "" {
		opts = append(opts, option.WithCredentialsJSON([]byte(cfg.CredentialsJSON))) //nolint:staticcheck // WithCredentialsJSON is valid for GCS client
	}

	client, err := storage.NewClient(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create GCS client: %w", err)
	}

	return &GCSCache{
		client:        client,
		bucket:        cfg.Bucket,
		prefix:        strings.TrimSuffix(cfg.Prefix, "/"),
		workspaceRoot: workspaceRoot,
		readOnly:      cfg.ReadOnly,
	}, nil
}

// Get retrieves a cache entry from GCS.
func (c *GCSCache) Get(ctx context.Context, hash string) (*api.CacheEntry, error) {
	obj := c.client.Bucket(c.bucket).Object(c.metaKey(hash))
	reader, err := obj.NewReader(ctx)
	if err != nil {
		if err == storage.ErrObjectNotExist {
			return nil, nil
		}
		return nil, err
	}
	defer reader.Close()

	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}

	var entry api.CacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}

	return &entry, nil
}

// Put stores a cache entry to GCS.
func (c *GCSCache) Put(ctx context.Context, entry *api.CacheEntry, outputs []string) error {
	if c.readOnly {
		log.Debug().Msg("GCS cache is read-only, skipping put")
		return nil
	}

	metaData, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}

	if err := c.uploadBytes(ctx, c.metaKey(entry.Hash), metaData, "application/json"); err != nil {
		return fmt.Errorf("failed to upload metadata: %w", err)
	}

	if entry.Stdout != "" {
		if err := c.uploadBytes(ctx, c.logKey(entry.Hash, "stdout"), []byte(entry.Stdout), "text/plain"); err != nil {
			log.Warn().Err(err).Msg("Failed to upload stdout log")
		}
	}

	if entry.Stderr != "" {
		if err := c.uploadBytes(ctx, c.logKey(entry.Hash, "stderr"), []byte(entry.Stderr), "text/plain"); err != nil {
			log.Warn().Err(err).Msg("Failed to upload stderr log")
		}
	}

	for _, output := range outputs {
		srcPath := filepath.Join(c.workspaceRoot, output)
		info, err := os.Stat(srcPath)
		if err != nil {
			continue
		}

		if info.IsDir() {
			if err := c.uploadDir(ctx, entry.Hash, srcPath, output); err != nil {
				log.Warn().Err(err).Str("path", output).Msg("Failed to upload directory")
			}
		} else {
			if err := c.uploadFile(ctx, entry.Hash, srcPath, output); err != nil {
				log.Warn().Err(err).Str("path", output).Msg("Failed to upload file")
			}
		}
	}

	return nil
}

// Has checks if a cache entry exists in GCS.
func (c *GCSCache) Has(ctx context.Context, hash string) (bool, error) {
	obj := c.client.Bucket(c.bucket).Object(c.metaKey(hash))
	_, err := obj.Attrs(ctx)
	if err != nil {
		if err == storage.ErrObjectNotExist {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Delete removes a cache entry from GCS.
func (c *GCSCache) Delete(ctx context.Context, hash string) error {
	if c.readOnly {
		return fmt.Errorf("cache is read-only")
	}

	bucket := c.client.Bucket(c.bucket)
	prefix := c.prefix + "/" + hash
	if c.prefix == "" {
		prefix = hash
	}

	it := bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return err
		}

		if err := bucket.Object(attrs.Name).Delete(ctx); err != nil {
			log.Warn().Err(err).Str("object", attrs.Name).Msg("Failed to delete object")
		}
	}

	return nil
}

// RestoreOutputs downloads cached outputs from GCS.
func (c *GCSCache) RestoreOutputs(ctx context.Context, hash string, projectPath string) error {
	bucket := c.client.Bucket(c.bucket)
	prefix := c.outputPrefix(hash) + "/"

	it := bucket.Objects(ctx, &storage.Query{Prefix: prefix})
	for {
		attrs, err := it.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return err
		}

		relKey := strings.TrimPrefix(attrs.Name, prefix)
		dstPath := filepath.Join(c.workspaceRoot, relKey)

		reader, err := bucket.Object(attrs.Name).NewReader(ctx)
		if err != nil {
			log.Warn().Err(err).Str("object", attrs.Name).Msg("Failed to download file")
			continue
		}

		data, err := io.ReadAll(reader)
		reader.Close()
		if err != nil {
			continue
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
			continue
		}

		if err := os.WriteFile(dstPath, data, 0644); err != nil {
			log.Warn().Err(err).Str("path", dstPath).Msg("Failed to write file")
		}
	}

	return nil
}

// Close releases resources.
func (c *GCSCache) Close() error {
	return c.client.Close()
}

func (c *GCSCache) metaKey(hash string) string {
	if c.prefix == "" {
		return fmt.Sprintf("meta/%s.json", hash)
	}
	return fmt.Sprintf("%s/meta/%s.json", c.prefix, hash)
}

func (c *GCSCache) logKey(hash, stream string) string {
	if c.prefix == "" {
		return fmt.Sprintf("logs/%s.%s", hash, stream)
	}
	return fmt.Sprintf("%s/logs/%s.%s", c.prefix, hash, stream)
}

func (c *GCSCache) outputPrefix(hash string) string {
	if c.prefix == "" {
		return fmt.Sprintf("outputs/%s", hash)
	}
	return fmt.Sprintf("%s/outputs/%s", c.prefix, hash)
}

func (c *GCSCache) uploadBytes(ctx context.Context, key string, data []byte, contentType string) error {
	obj := c.client.Bucket(c.bucket).Object(key)
	writer := obj.NewWriter(ctx)
	writer.ContentType = contentType

	if _, err := io.Copy(writer, bytes.NewReader(data)); err != nil {
		writer.Close()
		return err
	}

	return writer.Close()
}

func (c *GCSCache) uploadFile(ctx context.Context, hash, srcPath, relPath string) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}

	key := fmt.Sprintf("%s/%s", c.outputPrefix(hash), relPath)
	return c.uploadBytes(ctx, key, data, "application/octet-stream")
}

func (c *GCSCache) uploadDir(ctx context.Context, hash, srcDir, relDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		relPath, _ := filepath.Rel(srcDir, path)
		fullRelPath := filepath.Join(relDir, relPath)
		return c.uploadFile(ctx, hash, path, fullRelPath)
	})
}
