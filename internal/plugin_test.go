package internal

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

func TestPluginManifestAdvertisesMediaScaffold(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../plugin.json")
	if err != nil {
		t.Fatalf("read plugin.json: %v", err)
	}
	var manifest struct {
		Name               string `json:"name"`
		ProvidersRef       string `json:"providersRef"`
		RuntimeAdaptersRef string `json:"runtimeAdaptersRef"`
		MinEngineVersion   string `json:"minEngineVersion"`
		Capabilities       struct {
			StepTypes []string `json:"stepTypes"`
		} `json:"capabilities"`
		Dependencies []struct {
			Name       string `json:"name"`
			Constraint string `json:"constraint"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode plugin.json: %v", err)
	}
	if manifest.Name != "workflow-plugin-media" {
		t.Fatalf("name = %q", manifest.Name)
	}
	if manifest.ProvidersRef != "media-providers.json" {
		t.Fatalf("providersRef = %q", manifest.ProvidersRef)
	}
	if manifest.RuntimeAdaptersRef != "runtime-adapters.json" {
		t.Fatalf("runtimeAdaptersRef = %q", manifest.RuntimeAdaptersRef)
	}
	if manifest.MinEngineVersion == "" {
		t.Fatalf("minEngineVersion is required")
	}
	if !slices.Contains(manifest.Capabilities.StepTypes, "media.transform") {
		t.Fatalf("stepTypes missing media.transform: %#v", manifest.Capabilities.StepTypes)
	}
	if !slices.Contains(manifest.Capabilities.StepTypes, "media.batch_transform") {
		t.Fatalf("stepTypes missing media.batch_transform: %#v", manifest.Capabilities.StepTypes)
	}
	if !slices.ContainsFunc(manifest.Dependencies, func(dep struct {
		Name       string `json:"name"`
		Constraint string `json:"constraint"`
	}) bool {
		return dep.Name == "workflow-plugin-compute-core" && dep.Constraint == ">=0.8.3"
	}) {
		t.Fatalf("dependencies missing workflow-plugin-compute-core >=0.8.3: %#v", manifest.Dependencies)
	}
	if core.WorkloadMediaTransform != "media-transform" {
		t.Fatalf("compute-core media-transform workload kind not available")
	}
}

func TestRuntimeStepTypesMatchManifest(t *testing.T) {
	t.Parallel()

	plugin := NewMediaProvider()
	if !slices.Contains(plugin.StepTypes(), "media.transform") {
		t.Fatalf("runtime step types missing media.transform: %#v", plugin.StepTypes())
	}
	if !slices.Contains(plugin.StepTypes(), "media.batch_transform") {
		t.Fatalf("runtime step types missing media.batch_transform: %#v", plugin.StepTypes())
	}
}
