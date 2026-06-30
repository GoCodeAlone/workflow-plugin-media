package internal

import (
	"context"

	"github.com/GoCodeAlone/workflow/plugin/external/sdk"
)

// MediaTransformStep implements the media.transform step.
type MediaTransformStep struct {
	config map[string]any
}

// Execute implements sdk.StepInstance.
func (s *MediaTransformStep) Execute(
	ctx context.Context,
	triggerData map[string]any,
	stepOutputs map[string]map[string]any,
	current map[string]any,
	metadata map[string]any,
	config map[string]any,
) (*sdk.StepResult, error) {
	return &sdk.StepResult{
		Output: map[string]any{
			"status": "pending-provider-contract",
		},
	}, nil
}
