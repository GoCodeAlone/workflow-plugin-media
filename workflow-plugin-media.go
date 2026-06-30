package component

import (
	"context"
)

// Name returns the name of the workflow-plugin-media plugin.
func Name() string { return "workflow-plugin-media" }

// Init initializes the WorkflowPluginMedia plugin.
func Init(services map[string]interface{}) error {
	return nil
}

// Start starts the WorkflowPluginMedia plugin.
func Start(ctx context.Context) error {
	return nil
}

// Stop stops the WorkflowPluginMedia plugin.
func Stop(ctx context.Context) error {
	return nil
}

// Execute runs the WorkflowPluginMedia plugin logic.
func Execute(ctx context.Context, params map[string]interface{}) (map[string]interface{}, error) {
	result := map[string]interface{}{
		"status": "ok",
	}
	return result, nil
}

// Contract declares the input/output contract for this plugin.
func Contract() map[string]interface{} {
	return map[string]interface{}{
		"required_inputs": map[string]interface{}{
			"input": map[string]interface{}{
				"type":        "string",
				"description": "Input media artifact, path, materialized content path, or stream URL",
			},
			"output": map[string]interface{}{
				"type":        "string",
				"description": "Output media artifact or path",
			},
		},
		"outputs": map[string]interface{}{
			"artifact": map[string]interface{}{
				"type":        "string",
				"description": "Transcoded media artifact",
			},
			"content_inputs": map[string]interface{}{
				"type":        "array",
				"description": "Validated plugin-owned content input metadata",
			},
			"stream_inputs": map[string]interface{}{
				"type":        "array",
				"description": "Validated stream handle metadata",
			},
		},
	}
}
