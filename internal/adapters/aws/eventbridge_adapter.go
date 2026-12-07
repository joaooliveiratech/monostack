package aws

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/eventbridge"
	ebtypes "github.com/aws/aws-sdk-go-v2/service/eventbridge/types"

	"github.com/joaooliveiratech/monostack/internal/domain"
	"github.com/joaooliveiratech/monostack/internal/pkg/retry"
)

type EventBridgeAdapter struct{ cache *ClientCache }

var _ domain.EventBridgeManager = (*EventBridgeAdapter)(nil)

func NewEventBridgeAdapter(cache *ClientCache) *EventBridgeAdapter {
	return &EventBridgeAdapter{cache: cache}
}

func (a *EventBridgeAdapter) ListEventBuses(ctx context.Context, cfg *domain.AWSConfig) ([]domain.EventBridgeBus, error) {
	if cfg.UseMock {
		return []domain.EventBridgeBus{
			{Name: "default", ARN: "arn:aws:events:us-east-1:000000000000:event-bus/default"},
			{Name: "payments-bus", ARN: "arn:aws:events:us-east-1:000000000000:event-bus/payments-bus"},
		}, nil
	}

	client, err := a.cache.EventBridge(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get EventBridge client: %w", err)
	}

	var buses []domain.EventBridgeBus
	var nextToken *string
	for {
		var out *eventbridge.ListEventBusesOutput
		err = retry.Do(ctx, retry.DefaultConfig, func() error {
			var innerErr error
			out, innerErr = client.ListEventBuses(ctx, &eventbridge.ListEventBusesInput{
				NextToken: nextToken,
			})
			return innerErr
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list EventBridge buses: %w", err)
		}

		for _, b := range out.EventBuses {
			buses = append(buses, domain.EventBridgeBus{
				Name:   aws.ToString(b.Name),
				ARN:    aws.ToString(b.Arn),
				Policy: aws.ToString(b.Policy),
			})
		}

		if out.NextToken == nil || *out.NextToken == "" {
			break
		}
		nextToken = out.NextToken
	}

	return buses, nil
}

func (a *EventBridgeAdapter) ListRules(ctx context.Context, cfg *domain.AWSConfig, busName string) ([]domain.EventBridgeRule, error) {
	if cfg.UseMock {
		return []domain.EventBridgeRule{
			{
				Name:         "order-created-to-sqs",
				ARN:          "arn:aws:events:us-east-1:000000000000:rule/order-created-to-sqs",
				BusName:      busName,
				State:        "ENABLED",
				EventPattern: `{"source":["com.app.orders"],"detail-type":["OrderCreated"]}`,
				Description:  "Route new orders to SQS",
				Targets:      []string{"arn:aws:sqs:us-east-1:000000000000:orders-queue"},
			},
			{
				Name:               "nightly-reconciliation",
				ARN:                "arn:aws:events:us-east-1:000000000000:rule/nightly-reconciliation",
				BusName:            busName,
				State:              "ENABLED",
				ScheduleExpression: "rate(1 day)",
				Description:        "Trigger daily reconciliation job",
			},
		}, nil
	}

	client, err := a.cache.EventBridge(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("failed to get EventBridge client: %w", err)
	}

	var rules []domain.EventBridgeRule
	var nextToken *string
	for {
		var out *eventbridge.ListRulesOutput
		err = retry.Do(ctx, retry.DefaultConfig, func() error {
			var innerErr error
			input := &eventbridge.ListRulesInput{
				NextToken: nextToken,
			}
			if strings.TrimSpace(busName) != "" {
				input.EventBusName = aws.String(busName)
			}
			out, innerErr = client.ListRules(ctx, input)
			return innerErr
		})
		if err != nil {
			return nil, fmt.Errorf("failed to list rules for bus %s: %w", busName, err)
		}

		for _, r := range out.Rules {
			ruleName := aws.ToString(r.Name)
			var targets []string
			tOut, tErr := client.ListTargetsByRule(ctx, &eventbridge.ListTargetsByRuleInput{
				Rule:         aws.String(ruleName),
				EventBusName: aws.String(busName),
			})
			if tErr == nil && tOut != nil {
				for _, t := range tOut.Targets {
					if arn := aws.ToString(t.Arn); arn != "" {
						targets = append(targets, arn)
					}
				}
			}

			rules = append(rules, domain.EventBridgeRule{
				Name:               ruleName,
				ARN:                aws.ToString(r.Arn),
				BusName:            aws.ToString(r.EventBusName),
				State:              string(r.State),
				ScheduleExpression: aws.ToString(r.ScheduleExpression),
				EventPattern:       aws.ToString(r.EventPattern),
				Description:        aws.ToString(r.Description),
				Targets:            targets,
			})
		}

		if out.NextToken == nil || *out.NextToken == "" {
			break
		}
		nextToken = out.NextToken
	}

	return rules, nil
}

func (a *EventBridgeAdapter) PutEvent(ctx context.Context, cfg *domain.AWSConfig, busName string, source string, detailType string, detailJSON string) error {
	if cfg.UseMock {
		return nil
	}
	client, err := a.cache.EventBridge(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to get EventBridge client: %w", err)
	}
	if strings.TrimSpace(detailJSON) == "" {
		detailJSON = "{}"
	}
	if strings.TrimSpace(busName) == "" {
		busName = "default"
	}
	return retry.Do(ctx, retry.DefaultConfig, func() error {
		out, innerErr := client.PutEvents(ctx, &eventbridge.PutEventsInput{
			Entries: []ebtypes.PutEventsRequestEntry{
				{
					EventBusName: aws.String(busName),
					Source:       aws.String(source),
					DetailType:   aws.String(detailType),
					Detail:       aws.String(detailJSON),
				},
			},
		})
		if innerErr != nil {
			return innerErr
		}
		if out != nil && out.FailedEntryCount > 0 && len(out.Entries) > 0 {
			return fmt.Errorf("event rejected: %s", aws.ToString(out.Entries[0].ErrorMessage))
		}
		return nil
	})
}

func (a *EventBridgeAdapter) CreateEventBus(ctx context.Context, cfg *domain.AWSConfig, name string) error {
	if cfg.UseMock {
		return nil
	}
	client, err := a.cache.EventBridge(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to get EventBridge client: %w", err)
	}
	return retry.Do(ctx, retry.DefaultConfig, func() error {
		_, innerErr := client.CreateEventBus(ctx, &eventbridge.CreateEventBusInput{
			Name: aws.String(name),
		})
		return innerErr
	})
}

func (a *EventBridgeAdapter) DeleteEventBus(ctx context.Context, cfg *domain.AWSConfig, name string) error {
	if cfg.UseMock {
		return nil
	}
	client, err := a.cache.EventBridge(ctx, cfg)
	if err != nil {
		return fmt.Errorf("failed to get EventBridge client: %w", err)
	}
	return retry.Do(ctx, retry.DefaultConfig, func() error {
		_, innerErr := client.DeleteEventBus(ctx, &eventbridge.DeleteEventBusInput{
			Name: aws.String(name),
		})
		return innerErr
	})
}
