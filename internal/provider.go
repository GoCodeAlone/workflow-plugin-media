package internal

import (
	"fmt"

	"github.com/GoCodeAlone/workflow/plugin/external/sdk"
)

// Version is injected by the release build so runtime manifests report the tag.
var Version = "dev"

// MediaProvider implements sdk.PluginProvider and sdk.StepProvider.
type MediaProvider struct{}

// NewMediaProvider creates a new MediaProvider.
func NewMediaProvider() *MediaProvider {
	return &MediaProvider{}
}

// Manifest implements sdk.PluginProvider.
func (p *MediaProvider) Manifest() sdk.PluginManifest {
	return sdk.PluginManifest{
		Name:        "workflow-plugin-media",
		Version:     sdk.ResolveBuildVersion(Version),
		Author:      "GoCodeAlone",
		Description: "Reusable media transforms (ffmpeg)",
	}
}

// StepTypes implements sdk.StepProvider.
func (p *MediaProvider) StepTypes() []string {
	return []string{"media.transform", "media.batch_transform"}
}

// CreateStep implements sdk.StepProvider.
func (p *MediaProvider) CreateStep(typeName, name string, config map[string]any) (sdk.StepInstance, error) {
	switch typeName {
	case "media.transform":
		return &MediaTransformStep{config: config}, nil
	case "media.batch_transform":
		return &MediaBatchTransformStep{config: config}, nil
	}
	return nil, fmt.Errorf("unknown step type: %s", typeName)
}
