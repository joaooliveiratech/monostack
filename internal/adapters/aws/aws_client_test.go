package aws

import (
	"context"
	"testing"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

func TestQueueARNFromURL(t *testing.T) {
	got := domain.QueueARNFromURL("https://sqs.us-east-1.amazonaws.com/123456789012/dev-webapi-accounts-sqs", "")
	want := "arn:aws:sqs:us-east-1:123456789012:dev-webapi-accounts-sqs"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestQueueARNFromURL_LocalhostFallback(t *testing.T) {
	got := domain.QueueARNFromURL("http://localhost:4566/000000000000/dev-webapi-accounts-sqs", "us-east-1")
	want := "arn:aws:sqs:us-east-1:000000000000:dev-webapi-accounts-sqs"
	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestNormalizeEndpointURL(t *testing.T) {
	tests := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"  http://localhost:4566/  ", "http://localhost:4566", false},
		{"localhost:4566", "http://localhost:4566", false},
		{"127.0.0.1:4566/", "http://127.0.0.1:4566", false},
		{"https://s3.custom.local:9000/", "https://s3.custom.local:9000", false},
		{"ftp://localhost:4566", "", true},
		{"example.com:4566", "", true},
	}

	for _, tc := range tests {
		got, err := NormalizeEndpointURL(tc.raw)
		if (err != nil) != tc.wantErr {
			t.Errorf("NormalizeEndpointURL(%q) err=%v, wantErr=%v", tc.raw, err, tc.wantErr)
			continue
		}
		if got != tc.want {
			t.Errorf("NormalizeEndpointURL(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestGetSDKConfig_RealAWSStaticCredentials(t *testing.T) {
	ctx := context.Background()
	sdkCfg, err := GetSDKConfig(ctx, &domain.AWSConfig{
		ServiceName:     "AWS",
		EndpointURL:     "",
		Region:          "sa-east-1",
		AccessKeyID:     "AKIAEXAMPLE",
		SecretAccessKey: "SECRETEXAMPLE",
	})
	if err != nil {
		t.Fatalf("GetSDKConfig failed: %v", err)
	}
	if sdkCfg.Region != "sa-east-1" {
		t.Fatalf("expected region sa-east-1, got %q", sdkCfg.Region)
	}
	creds, err := sdkCfg.Credentials.Retrieve(ctx)
	if err != nil {
		t.Fatalf("Credentials.Retrieve failed: %v", err)
	}
	if creds.AccessKeyID != "AKIAEXAMPLE" || creds.SecretAccessKey != "SECRETEXAMPLE" {
		t.Fatalf("expected static credentials to be honored for real AWS, got %q", creds.AccessKeyID)
	}
}
