package gamebackend

import (
	"context"
	"fmt"
)

type IncidentInput struct {
	PlayerID     string `json:"player_id"`
	AssetID      string `json:"asset_id"`
	AssetKind    string `json:"asset_kind"`
	EventID      string `json:"event_id"`
	EventKind    string `json:"event_kind"`
	FailureStage string `json:"failure_stage"`
	ErrorClass   string `json:"error_class"`
	ErrorMessage string `json:"error_message"`
	Stacktrace   string `json:"stacktrace"`
}

type IncidentResult struct {
	GroupingKey      string `json:"grouping_key"`
	ModerationAction string `json:"moderation_action"`
	Captured         bool   `json:"captured"`
}

type ErrorCapturer interface {
	Capture(ctx context.Context, req CaptureRequest) error
}

type FlagValueReader interface {
	GetValue(ctx context.Context, key string) (FlagValueResponse, error)
}

type IncidentProcessor struct {
	errors  ErrorCapturer
	flags   FlagValueReader
	flagKey string
}

func NewIncidentProcessor(errors ErrorCapturer, flags FlagValueReader, flagKey string) *IncidentProcessor {
	return &IncidentProcessor{errors: errors, flags: flags, flagKey: flagKey}
}

func (p *IncidentProcessor) ProcessIncident(ctx context.Context, in IncidentInput) (IncidentResult, error) {
	groupingKey := fmt.Sprintf("%s:%s:%s", in.AssetKind, in.FailureStage, in.ErrorClass)
	flag, err := p.flags.GetValue(ctx, p.flagKey)
	if err != nil {
		return IncidentResult{}, err
	}

	result := IncidentResult{GroupingKey: groupingKey}
	if !flag.DefaultValue {
		result.ModerationAction = "deferred"
		result.Captured = false
		return result, nil
	}

	capture := CaptureRequest{
		Title:       fmt.Sprintf("game backend incident for %s", in.AssetID),
		Message:     in.ErrorMessage,
		Level:       "error",
		Fingerprint: []string{in.AssetKind, in.FailureStage, in.ErrorClass},
		Exception:   in.Stacktrace,
		Context: map[string]interface{}{
			"player_id":     in.PlayerID,
			"asset_id":      in.AssetID,
			"asset_kind":    in.AssetKind,
			"event_id":      in.EventID,
			"event_kind":    in.EventKind,
			"failure_stage": in.FailureStage,
			"error_class":   in.ErrorClass,
		},
	}
	if err := p.errors.Capture(ctx, capture); err != nil {
		return IncidentResult{}, err
	}

	result.ModerationAction = "queued"
	result.Captured = true
	return result, nil
}
