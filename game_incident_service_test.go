package gamebackend

import (
	"context"
	"testing"
)

type fakeErrors struct {
	calls []CaptureRequest
}

func (f *fakeErrors) Capture(_ context.Context, req CaptureRequest) error {
	f.calls = append(f.calls, req)
	return nil
}

type fakeFlags struct {
	value bool
}

func (f fakeFlags) GetValue(_ context.Context, _ string) (FlagValueResponse, error) {
	return FlagValueResponse{DefaultValue: f.value}, nil
}

func TestProcessIncident(t *testing.T) {
	input := IncidentInput{
		PlayerID:     "player-42",
		AssetID:      "spray-88",
		AssetKind:    "spray",
		EventID:      "live-final-7",
		EventKind:    "match_end",
		FailureStage: "moderation_publish",
		ErrorClass:   "AssetValidationError",
		ErrorMessage: "asset checksum mismatch",
		Stacktrace:   "AssetValidationError: asset checksum mismatch",
	}

	tests := []struct {
		name             string
		flagValue        bool
		wantAction       string
		wantCaptured     bool
		wantCaptureCalls int
	}{
		{
			name:             "queues moderation when flag is enabled",
			flagValue:        true,
			wantAction:       "queued",
			wantCaptured:     true,
			wantCaptureCalls: 1,
		},
		{
			name:             "defers moderation when flag is disabled",
			flagValue:        false,
			wantAction:       "deferred",
			wantCaptured:     false,
			wantCaptureCalls: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			errs := &fakeErrors{}
			flags := fakeFlags{value: tt.flagValue}
			processor := NewIncidentProcessor(errs, flags, "game-moderation-enabled")

			got, err := processor.ProcessIncident(context.Background(), input)
			if err != nil {
				t.Fatalf("ProcessIncident returned error: %v", err)
			}

			if got.GroupingKey != "spray:moderation_publish:AssetValidationError" {
				t.Fatalf("GroupingKey = %q, want %q", got.GroupingKey, "spray:moderation_publish:AssetValidationError")
			}
			if got.ModerationAction != tt.wantAction {
				t.Fatalf("ModerationAction = %q, want %q", got.ModerationAction, tt.wantAction)
			}
			if got.Captured != tt.wantCaptured {
				t.Fatalf("Captured = %v, want %v", got.Captured, tt.wantCaptured)
			}
			if len(errs.calls) != tt.wantCaptureCalls {
				t.Fatalf("capture calls = %d, want %d", len(errs.calls), tt.wantCaptureCalls)
			}
			if tt.wantCaptureCalls == 1 {
				call := errs.calls[0]
				if len(call.Fingerprint) != 3 {
					t.Fatalf("fingerprint length = %d, want 3", len(call.Fingerprint))
				}
				if call.Fingerprint[0] != "spray" || call.Fingerprint[1] != "moderation_publish" || call.Fingerprint[2] != "AssetValidationError" {
					t.Fatalf("unexpected fingerprint: %#v", call.Fingerprint)
				}
			}
		})
	}
}
