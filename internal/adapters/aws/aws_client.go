package aws

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"

	"github.com/joaooliveiratech/monostack/internal/domain"
)

var (
	sharedHTTPClientOnce sync.Once
	sharedHTTPClient     *awshttp.BuildableClient

	warnedDefaultCredsMu sync.Mutex
	warnedDefaultCreds   = map[string]struct{}{}
)

func getSharedHTTPClient() *awshttp.BuildableClient {
	sharedHTTPClientOnce.Do(func() {
		sharedHTTPClient = awshttp.NewBuildableClient().
			WithDialerOptions(func(d *net.Dialer) {
				d.Timeout = 5 * time.Second
				d.KeepAlive = 30 * time.Second
			}).
			WithTransportOptions(func(tr *http.Transport) {
				tr.Proxy = http.ProxyFromEnvironment
				tr.ForceAttemptHTTP2 = true
				tr.MaxIdleConns = 64
				tr.MaxIdleConnsPerHost = 16
				tr.IdleConnTimeout = 60 * time.Second
				tr.TLSHandshakeTimeout = 5 * time.Second
				tr.ExpectContinueTimeout = 1 * time.Second
				tr.ResponseHeaderTimeout = 20 * time.Second
			})
	})
	return sharedHTTPClient
}

// NormalizeEndpointURL trims whitespace and trailing slashes, auto-prefixes
// http:// for bare loopback addresses (e.g. "localhost:4566"), and validates
// that the resulting URL uses http or https with a non-empty host.
func NormalizeEndpointURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	if !strings.Contains(trimmed, "://") {
		lower := strings.ToLower(trimmed)
		if strings.HasPrefix(lower, "localhost") || strings.HasPrefix(lower, "127.0.0.1") || strings.HasPrefix(lower, "[::1]") {
			trimmed = "http://" + trimmed
		} else {
			return "", fmt.Errorf("invalid endpoint URL %q: missing http:// or https:// scheme", raw)
		}
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return "", fmt.Errorf("invalid endpoint URL %q: must be a valid http(s) URL", raw)
	}
	return strings.TrimRight(parsed.String(), "/"), nil
}

// IsLocalEndpoint returns true when the endpoint points to localhost / loopback.
func IsLocalEndpoint(raw string) bool {
	normalized, err := NormalizeEndpointURL(raw)
	if err != nil || normalized == "" {
		return false
	}
	parsed, err := url.Parse(normalized)
	if err != nil {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1" || strings.HasSuffix(host, ".localhost")
}

func warnDefaultCredsOnce(endpoint string) {
	warnedDefaultCredsMu.Lock()
	defer warnedDefaultCredsMu.Unlock()
	if _, seen := warnedDefaultCreds[endpoint]; seen {
		return
	}
	warnedDefaultCreds[endpoint] = struct{}{}
	fmt.Fprintln(os.Stderr, "monostack: INFO: using default 'test'/'test' credentials for "+endpoint+"; set Access Key ID and Secret Access Key in Settings if needed")
}

func GetSDKConfig(ctx context.Context, cfg *domain.AWSConfig) (aws.Config, error) {
	if cfg == nil {
		return config.LoadDefaultConfig(ctx, config.WithHTTPClient(getSharedHTTPClient()))
	}

	endpointURL, err := NormalizeEndpointURL(cfg.EndpointURL)
	if err != nil {
		return aws.Config{}, err
	}

	opts := []func(*config.LoadOptions) error{
		config.WithHTTPClient(getSharedHTTPClient()),
	}

	region := strings.TrimSpace(cfg.Region)
	if region == "" && endpointURL != "" {
		region = "us-east-1"
	}
	if region != "" {
		opts = append(opts, config.WithRegion(region))
	}

	awsProfile := strings.TrimSpace(cfg.AWSProfile)
	if awsProfile != "" {
		opts = append(opts, config.WithSharedConfigProfile(awsProfile))
	}

	keyID := strings.TrimSpace(cfg.AccessKeyID)
	secretKey := strings.TrimSpace(cfg.SecretAccessKey)
	sessionToken := strings.TrimSpace(cfg.SessionToken)

	if endpointURL != "" {
		customResolver := aws.EndpointResolverWithOptionsFunc(func(service, reqRegion string, options ...interface{}) (aws.Endpoint, error) {
			signingRegion := region
			if signingRegion == "" {
				signingRegion = reqRegion
			}
			return aws.Endpoint{
				URL:               endpointURL,
				SigningRegion:     signingRegion,
				HostnameImmutable: true,
			}, nil
		})
		opts = append(opts, config.WithEndpointResolverWithOptions(customResolver))

		if keyID == "" && secretKey == "" && awsProfile == "" {
			keyID = "test"
			secretKey = "test"
			if !cfg.UseMock {
				warnDefaultCredsOnce(endpointURL)
			}
		}
	}

	if keyID != "" && secretKey != "" {
		opts = append(opts, config.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(keyID, secretKey, sessionToken),
		))
	}

	return config.LoadDefaultConfig(ctx, opts...)
}
