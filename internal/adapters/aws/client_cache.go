package aws

import (
	"context"
	"crypto/sha256"
	"fmt"
	"sync"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/secretsmanager"
	"github.com/aws/aws-sdk-go-v2/service/sns"
	"github.com/aws/aws-sdk-go-v2/service/sqs"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

type ClientCache struct {
	mu            sync.RWMutex
	sdkHash       string
	sdkCfg        aws.Config
	hasSDKCfg     bool
	s3Client      *s3.Client
	s3Hash        string
	sqsClient     *sqs.Client
	sqsHash       string
	snsClient     *sns.Client
	snsHash       string
	secretsClient *secretsmanager.Client
	secretsHash   string
	cwClient      *cloudwatchlogs.Client
	cwHash        string
	ebClient      *eventbridge.Client
	ebHash        string
}

func NewClientCache() *ClientCache {
	return &ClientCache{}
}

// Invalidate clears all cached SDK clients and config so the next call rebuilds them.
func (c *ClientCache) Invalidate() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sdkHash = ""
	c.hasSDKCfg = false
	c.s3Client = nil
	c.s3Hash = ""
	c.sqsClient = nil
	c.sqsHash = ""
	c.snsClient = nil
	c.snsHash = ""
	c.secretsClient = nil
	c.secretsHash = ""
	c.cwClient = nil
	c.cwHash = ""
	c.ebClient = nil
	c.ebHash = ""
}

func (c *ClientCache) configKey(cfg *domain.AWSConfig) string {
	h := sha256.New()
	if cfg != nil {
		fmt.Fprintf(h, "%s|%s|%s|%s|%s|%s",
			cfg.EndpointURL,
			cfg.Region,
			cfg.AWSProfile,
			cfg.AccessKeyID,
			cfg.SecretAccessKey,
			cfg.SessionToken,
		)
	}
	return fmt.Sprintf("%x", h.Sum(nil))
}

func (c *ClientCache) sdkConfig(ctx context.Context, cfg *domain.AWSConfig, key string) (aws.Config, error) {
	c.mu.RLock()
	if c.hasSDKCfg && c.sdkHash == key {
		awsCfg := c.sdkCfg
		c.mu.RUnlock()
		return awsCfg, nil
	}
	c.mu.RUnlock()

	awsCfg, err := GetSDKConfig(ctx, cfg)
	if err != nil {
		return aws.Config{}, err
	}

	c.mu.Lock()
	c.sdkCfg = awsCfg
	c.sdkHash = key
	c.hasSDKCfg = true
	c.mu.Unlock()

	return awsCfg, nil
}

func (c *ClientCache) S3(ctx context.Context, cfg *domain.AWSConfig) (*s3.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.s3Client != nil && c.s3Hash == key {
		client := c.s3Client
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	// LocalStack, MiniStack, and custom S3-compatible endpoints require path-style addressing.
	usePathStyle := cfg != nil && cfg.EndpointURL != ""
	client := s3.NewFromConfig(awsCfg, func(o *s3.Options) {
		if usePathStyle {
			o.UsePathStyle = true
		}
	})

	c.mu.Lock()
	c.s3Client = client
	c.s3Hash = key
	c.mu.Unlock()

	return client, nil
}

func (c *ClientCache) SQS(ctx context.Context, cfg *domain.AWSConfig) (*sqs.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.sqsClient != nil && c.sqsHash == key {
		client := c.sqsClient
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	client := sqs.NewFromConfig(awsCfg)

	c.mu.Lock()
	c.sqsClient = client
	c.sqsHash = key
	c.mu.Unlock()

	return client, nil
}

func (c *ClientCache) SNS(ctx context.Context, cfg *domain.AWSConfig) (*sns.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.snsClient != nil && c.snsHash == key {
		client := c.snsClient
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	client := sns.NewFromConfig(awsCfg)

	c.mu.Lock()
	c.snsClient = client
	c.snsHash = key
	c.mu.Unlock()

	return client, nil
}

func (c *ClientCache) Secrets(ctx context.Context, cfg *domain.AWSConfig) (*secretsmanager.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.secretsClient != nil && c.secretsHash == key {
		client := c.secretsClient
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	client := secretsmanager.NewFromConfig(awsCfg)

	c.mu.Lock()
	c.secretsClient = client
	c.secretsHash = key
	c.mu.Unlock()

	return client, nil
}

func (c *ClientCache) CloudWatchLogs(ctx context.Context, cfg *domain.AWSConfig) (*cloudwatchlogs.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.cwClient != nil && c.cwHash == key {
		client := c.cwClient
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	client := cloudwatchlogs.NewFromConfig(awsCfg)

	c.mu.Lock()
	c.cwClient = client
	c.cwHash = key
	c.mu.Unlock()

	return client, nil
}

func (c *ClientCache) EventBridge(ctx context.Context, cfg *domain.AWSConfig) (*eventbridge.Client, error) {
	key := c.configKey(cfg)

	c.mu.RLock()
	if c.ebClient != nil && c.ebHash == key {
		client := c.ebClient
		c.mu.RUnlock()
		return client, nil
	}
	c.mu.RUnlock()

	awsCfg, err := c.sdkConfig(ctx, cfg, key)
	if err != nil {
		return nil, err
	}

	client := eventbridge.NewFromConfig(awsCfg)

	c.mu.Lock()
	c.ebClient = client
	c.ebHash = key
	c.mu.Unlock()

	return client, nil
}
