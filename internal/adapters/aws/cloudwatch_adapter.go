package aws

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs"
	cwtypes "github.com/aws/aws-sdk-go-v2/service/cloudwatchlogs/types"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/pkg/retry"
)

type CloudWatchAdapter struct{ cache *ClientCache }

var _ domain.CloudWatchLogsManager = (*CloudWatchAdapter)(nil)

func NewCloudWatchAdapter(cache *ClientCache) *CloudWatchAdapter {
	return &CloudWatchAdapter{cache: cache}
}

func formatMillisTime(ms *int64) string {
	if ms == nil || *ms <= 0 {
		return ""
	}
	return time.UnixMilli(*ms).UTC().Format(time.RFC3339)
}

func (a *CloudWatchAdapter) ListLogGroups(ctx context.Context, cfg *domain.AWSConfig) ([]domain.CloudWatchLogGroup, error) {
	if cfg.UseMock {
		now := time.Now().UTC().Format(time.RFC3339)
		return []domain.CloudWatchLogGroup{
			{Name: "/aws/lambda/checkout-handler", ARN: "arn:aws:logs:us-east-1:000000000000:log-group:/aws/lambda/checkout-handler", StoredBytes: 18432, RetentionDays: 14, CreationTime: now},
			{Name: "/aws/ecs/payment-worker", ARN: "arn:aws:logs:us-east-1:000000000000:log-group:/aws/ecs/payment-worker", StoredBytes: 65536, RetentionDays: 30, CreationTime: now},
		}, nil
	}

	client, err := a.cache.CloudWatchLogs(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get CloudWatch Logs client: %w", err)
	}

	var groups []domain.CloudWatchLogGroup
	var nextToken *string
	for {
		var out *cloudwatchlogs.DescribeLogGroupsOutput
		err = retry.Do(ctx, retry.DefaultConfig, func() error {
			var innerErr error
			out, innerErr = client.DescribeLogGroups(ctx, &cloudwatchlogs.DescribeLogGroupsInput{
				NextToken: nextToken,
			})
			return innerErr
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list CloudWatch log groups: %w", err)
		}

		for _, g := range out.LogGroups {
			groups = append(groups, domain.CloudWatchLogGroup{
				Name:          aws.ToString(g.LogGroupName),
				ARN:           aws.ToString(g.Arn),
				StoredBytes:   aws.ToInt64(g.StoredBytes),
				RetentionDays: aws.ToInt32(g.RetentionInDays),
				CreationTime:  formatMillisTime(g.CreationTime),
			})
		}

		if out.NextToken == nil || *out.NextToken == "" {
			break
		}
		nextToken = out.NextToken
	}

	return groups, nil
}

func (a *CloudWatchAdapter) ListLogStreams(ctx context.Context, cfg *domain.AWSConfig, groupName string) ([]domain.CloudWatchLogStream, error) {
	if cfg.UseMock {
		now := time.Now().UTC().Format(time.RFC3339)
		return []domain.CloudWatchLogStream{
			{Name: "2026/11/29/[$LATEST]a1b2c3d4", LastEventTime: now, StoredBytes: 4096},
			{Name: "2026/11/28/[$LATEST]e5f6g7h8", LastEventTime: now, StoredBytes: 2048},
		}, nil
	}

	client, err := a.cache.CloudWatchLogs(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get CloudWatch Logs client: %w", err)
	}

	var out *cloudwatchlogs.DescribeLogStreamsOutput
	err = retry.Do(ctx, retry.DefaultConfig, func() error {
		var innerErr error
		out, innerErr = client.DescribeLogStreams(ctx, &cloudwatchlogs.DescribeLogStreamsInput{
			LogGroupName: aws.String(groupName),
			OrderBy:      cwtypes.OrderByLastEventTime,
			Descending:   aws.Bool(true),
			Limit:        aws.Int32(50),
		})
		return innerErr
	})
	if err != nil {
		return nil, fmt.Errorf("failed to list log streams for %s: %w", groupName, err)
	}

	streams := make([]domain.CloudWatchLogStream, 0, len(out.LogStreams))
	for _, s := range out.LogStreams {
		streams = append(streams, domain.CloudWatchLogStream{
			Name:          aws.ToString(s.LogStreamName),
			ARN:           aws.ToString(s.Arn),
			LastEventTime: formatMillisTime(s.LastEventTimestamp),
			StoredBytes:   aws.ToInt64(s.StoredBytes),
		})
	}
	return streams, nil
}

func (a *CloudWatchAdapter) GetLogEvents(ctx context.Context, cfg *domain.AWSConfig, groupName string, streamName string, limit int32) ([]domain.CloudWatchLogEvent, error) {
	if limit <= 0 {
		limit = 50
	}
	if cfg.UseMock {
		now := time.Now().UTC().Format(time.RFC3339)
		return []domain.CloudWatchLogEvent{
			{Timestamp: now, StreamName: streamName, Message: "START RequestId: 9a1b2c3d Version: $LATEST"},
			{Timestamp: now, StreamName: streamName, Message: `{"level":"info","msg":"order processed","order_id":"ord_123"}`},
			{Timestamp: now, StreamName: streamName, Message: "END RequestId: 9a1b2c3d Duration: 42.1 ms"},
		}, nil
	}

	client, err := a.cache.CloudWatchLogs(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get CloudWatch Logs client: %w", err)
	}

	var out *cloudwatchlogs.GetLogEventsOutput
	err = retry.Do(ctx, retry.DefaultConfig, func() error {
		var innerErr error
		out, innerErr = client.GetLogEvents(ctx, &cloudwatchlogs.GetLogEventsInput{
			LogGroupName:  aws.String(groupName),
			LogStreamName: aws.String(streamName),
			Limit:         aws.Int32(limit),
			StartFromHead: aws.Bool(false),
		})
		return innerErr
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch log events for %s/%s: %w", groupName, streamName, err)
	}

	events := make([]domain.CloudWatchLogEvent, 0, len(out.Events))
	for _, e := range out.Events {
		events = append(events, domain.CloudWatchLogEvent{
			Timestamp:  formatMillisTime(e.Timestamp),
			Message:    strings.TrimRight(aws.ToString(e.Message), "\r\n"),
			StreamName: streamName,
		})
	}
	return events, nil
}

func (a *CloudWatchAdapter) CreateLogGroup(ctx context.Context, cfg *domain.AWSConfig, groupName string) error {
	if cfg.UseMock {
		return nil
	}
	client, err := a.cache.CloudWatchLogs(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to get CloudWatch Logs client: %w", err)
	}
	return retry.Do(ctx, retry.DefaultConfig, func() error {
		_, innerErr := client.CreateLogGroup(ctx, &cloudwatchlogs.CreateLogGroupInput{
			LogGroupName: aws.String(groupName),
		})
		return innerErr
	})
}

func (a *CloudWatchAdapter) DeleteLogGroup(ctx context.Context, cfg *domain.AWSConfig, groupName string) error {
	if cfg.UseMock {
		return nil
	}
	client, err := a.cache.CloudWatchLogs(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to get CloudWatch Logs client: %w", err)
	}
	return retry.Do(ctx, retry.DefaultConfig, func() error {
		_, innerErr := client.DeleteLogGroup(ctx, &cloudwatchlogs.DeleteLogGroupInput{
			LogGroupName: aws.String(groupName),
		})
		return innerErr
	})
}
