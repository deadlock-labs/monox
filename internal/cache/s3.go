// Package cache provides AWS S3 remote caching for monox.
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

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/deadlock-labs/monox/pkg/api"
	"github.com/rs/zerolog/log"
)

// S3Cache implements remote caching using AWS S3.
type S3Cache struct {
	client        *s3.Client
	bucket        string
	prefix        string
	workspaceRoot string
	readOnly      bool
}

// S3Config holds S3 cache configuration.
type S3Config struct {
	Bucket          string
	Region          string
	Prefix          string
	Endpoint        string
	AccessKeyID     string
	SecretAccessKey string
	ReadOnly        bool
}

// NewS3Cache creates a new S3 cache client.
func NewS3Cache(ctx context.Context, cfg S3Config, workspaceRoot string) (*S3Cache, error) {
	var opts []func(*config.LoadOptions) error

	if cfg.Region != "" {
		opts = append(opts, config.WithRegion(cfg.Region))
	}

	if cfg.AccessKeyID != "" && cfg.SecretAccessKey != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		))
	}

	awsCfg, err := config.LoadDefaultConfig(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS config: %w", err)
	}

	s3Opts := []func(*s3.Options){}
	if cfg.Endpoint != "" {
		s3Opts = append(s3Opts, func(o *s3.Options) {
			o.BaseEndpoint = aws.String(cfg.Endpoint)
			o.UsePathStyle = true
		})
	}

	client := s3.NewFromConfig(awsCfg, s3Opts...)

	return &S3Cache{
		client:        client,
		bucket:        cfg.Bucket,
		prefix:        strings.TrimSuffix(cfg.Prefix, "/"),
		workspaceRoot: workspaceRoot,
		readOnly:      cfg.ReadOnly,
	}, nil
}

// Get retrieves a cache entry from S3.
func (c *S3Cache) Get(ctx context.Context, hash string) (*api.CacheEntry, error) {
	key := c.metaKey(hash)

	result, err := c.client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
	})
	if err != nil {
		if strings.Contains(err.Error(), "NoSuchKey") || strings.Contains(err.Error(), "404") {
			return nil, nil
		}
		return nil, err
	}
	defer result.Body.Close()

	data, err := io.ReadAll(result.Body)
	if err != nil {
		return nil, err
	}

	var entry api.CacheEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, err
	}

	return &entry, nil
}

// Put stores a cache entry to S3.
func (c *S3Cache) Put(ctx context.Context, entry *api.CacheEntry, outputs []string) error {
	if c.readOnly {
		log.Debug().Msg("S3 cache is read-only, skipping put")
		return nil
	}

	metaData, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}

	_, err = c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket:      aws.String(c.bucket),
		Key:         aws.String(c.metaKey(entry.Hash)),
		Body:        bytes.NewReader(metaData),
		ContentType: aws.String("application/json"),
	})
	if err != nil {
		return fmt.Errorf("failed to upload metadata: %w", err)
	}

	if entry.Stdout != "" {
		_, err = c.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(c.bucket),
			Key:         aws.String(c.logKey(entry.Hash, "stdout")),
			Body:        bytes.NewReader([]byte(entry.Stdout)),
			ContentType: aws.String("text/plain"),
		})
		if err != nil {
			log.Warn().Err(err).Msg("Failed to upload stdout log")
		}
	}

	if entry.Stderr != "" {
		_, err = c.client.PutObject(ctx, &s3.PutObjectInput{
			Bucket:      aws.String(c.bucket),
			Key:         aws.String(c.logKey(entry.Hash, "stderr")),
			Body:        bytes.NewReader([]byte(entry.Stderr)),
			ContentType: aws.String("text/plain"),
		})
		if err != nil {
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

// Has checks if a cache entry exists in S3.
func (c *S3Cache) Has(ctx context.Context, hash string) (bool, error) {
	_, err := c.client.HeadObject(ctx, &s3.HeadObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(c.metaKey(hash)),
	})
	if err != nil {
		if strings.Contains(err.Error(), "NotFound") || strings.Contains(err.Error(), "404") {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// Delete removes a cache entry from S3.
func (c *S3Cache) Delete(ctx context.Context, hash string) error {
	if c.readOnly {
		return fmt.Errorf("cache is read-only")
	}

	prefix := c.prefix + "/" + hash
	paginator := s3.NewListObjectsV2Paginator(c.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(c.bucket),
		Prefix: aws.String(prefix),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}

		for _, obj := range page.Contents {
			_, err := c.client.DeleteObject(ctx, &s3.DeleteObjectInput{
				Bucket: aws.String(c.bucket),
				Key:    obj.Key,
			})
			if err != nil {
				log.Warn().Err(err).Str("key", *obj.Key).Msg("Failed to delete object")
			}
		}
	}

	return nil
}

// RestoreOutputs downloads cached outputs from S3.
func (c *S3Cache) RestoreOutputs(ctx context.Context, hash string, projectPath string) error {
	prefix := c.outputPrefix(hash)
	paginator := s3.NewListObjectsV2Paginator(c.client, &s3.ListObjectsV2Input{
		Bucket: aws.String(c.bucket),
		Prefix: aws.String(prefix),
	})

	for paginator.HasMorePages() {
		page, err := paginator.NextPage(ctx)
		if err != nil {
			return err
		}

		for _, obj := range page.Contents {
			relKey := strings.TrimPrefix(*obj.Key, prefix+"/")
			dstPath := filepath.Join(c.workspaceRoot, relKey)

			result, err := c.client.GetObject(ctx, &s3.GetObjectInput{
				Bucket: aws.String(c.bucket),
				Key:    obj.Key,
			})
			if err != nil {
				log.Warn().Err(err).Str("key", *obj.Key).Msg("Failed to download file")
				continue
			}

			if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
				result.Body.Close()
				continue
			}

			data, err := io.ReadAll(result.Body)
			result.Body.Close()
			if err != nil {
				continue
			}

			if err := os.WriteFile(dstPath, data, 0644); err != nil {
				log.Warn().Err(err).Str("path", dstPath).Msg("Failed to write file")
			}
		}
	}

	return nil
}

// Close releases resources.
func (c *S3Cache) Close() error {
	return nil
}

func (c *S3Cache) metaKey(hash string) string {
	if c.prefix == "" {
		return fmt.Sprintf("meta/%s.json", hash)
	}
	return fmt.Sprintf("%s/meta/%s.json", c.prefix, hash)
}

func (c *S3Cache) logKey(hash, stream string) string {
	if c.prefix == "" {
		return fmt.Sprintf("logs/%s.%s", hash, stream)
	}
	return fmt.Sprintf("%s/logs/%s.%s", c.prefix, hash, stream)
}

func (c *S3Cache) outputPrefix(hash string) string {
	if c.prefix == "" {
		return fmt.Sprintf("outputs/%s", hash)
	}
	return fmt.Sprintf("%s/outputs/%s", c.prefix, hash)
}

func (c *S3Cache) uploadFile(ctx context.Context, hash, srcPath, relPath string) error {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return err
	}

	key := fmt.Sprintf("%s/%s", c.outputPrefix(hash), relPath)
	_, err = c.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(c.bucket),
		Key:    aws.String(key),
		Body:   bytes.NewReader(data),
	})
	return err
}

func (c *S3Cache) uploadDir(ctx context.Context, hash, srcDir, relDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		relPath, _ := filepath.Rel(srcDir, path)
		fullRelPath := filepath.Join(relDir, relPath)
		return c.uploadFile(ctx, hash, path, fullRelPath)
	})
}
