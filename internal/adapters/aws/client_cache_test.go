package aws

import (
	"context"
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestClientCache_IndependentInvalidation(t *testing.T) {
	ctx := context.Background()
	cache := NewClientCache()

	cfg1 := &domain.AWSConfig{
		EndpointURL:     "http://localhost:4566",
		Region:          "us-east-1",
		AccessKeyID:     "test1",
		SecretAccessKey: "test1",
	}

	cfg2 := &domain.AWSConfig{
		EndpointURL:     "http://localhost:4566",
		Region:          "sa-east-1",
		AccessKeyID:     "test2",
		SecretAccessKey: "test2",
	}

	s3Client1, err := cache.S3(ctx, cfg1)
	if err != nil {
		t.Fatalf("unexpected error getting S3 client: %v", err)
	}
	sqsClient1, err := cache.SQS(ctx, cfg1)
	if err != nil {
		t.Fatalf("unexpected error getting SQS client: %v", err)
	}
	snsClient1, err := cache.SNS(ctx, cfg1)
	if err != nil {
		t.Fatalf("unexpected error getting SNS client: %v", err)
	}
	secretsClient1, err := cache.Secrets(ctx, cfg1)
	if err != nil {
		t.Fatalf("unexpected error getting Secrets client: %v", err)
	}

	s3Client1Again, _ := cache.S3(ctx, cfg1)
	if s3Client1 != s3Client1Again {
		t.Errorf("expected cached S3 client pointer to match")
	}

	s3Client2, err := cache.S3(ctx, cfg2)
	if err != nil {
		t.Fatalf("unexpected error getting S3 client for cfg2: %v", err)
	}
	if s3Client1 == s3Client2 {
		t.Errorf("expected new S3 client instance for different config")
	}

	sqsClient2, err := cache.SQS(ctx, cfg2)
	if err != nil {
		t.Fatalf("unexpected error getting SQS client for cfg2: %v", err)
	}
	if sqsClient1 == sqsClient2 {
		t.Errorf("expected new SQS client instance for cfg2, but got stale client from cfg1")
	}

	snsClient2, err := cache.SNS(ctx, cfg2)
	if err != nil {
		t.Fatalf("unexpected error getting SNS client for cfg2: %v", err)
	}
	if snsClient1 == snsClient2 {
		t.Errorf("expected new SNS client instance for cfg2")
	}

	secretsClient2, err := cache.Secrets(ctx, cfg2)
	if err != nil {
		t.Fatalf("unexpected error getting Secrets client for cfg2: %v", err)
	}
	if secretsClient1 == secretsClient2 {
		t.Errorf("expected new Secrets client instance for cfg2")
	}
}
