package ffmpeg

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

func TestBuildFiltergraphCombinesCropScaleAndFPS(t *testing.T) {
	t.Parallel()

	graph, err := BuildFiltergraph(core.MediaTransformSpec{
		Crop:  "1280:720:0:0",
		Scale: "720p",
		FPS:   30,
	})
	if err != nil {
		t.Fatalf("BuildFiltergraph: %v", err)
	}
	if graph != "crop=1280:720:0:0,scale=-2:720,fps=30" {
		t.Fatalf("filtergraph = %q", graph)
	}
}

func TestBuildFiltergraphCombinesTransposeRotateAndFPS(t *testing.T) {
	t.Parallel()

	graph, err := BuildFiltergraph(core.MediaTransformSpec{
		Scale:         "640x360",
		Transpose:     "clock",
		RotateDegrees: 90,
		FPS:           24,
	})
	if err != nil {
		t.Fatalf("BuildFiltergraph: %v", err)
	}
	if graph != "scale=640:360,transpose=clock,rotate=90*PI/180,fps=24" {
		t.Fatalf("filtergraph = %q", graph)
	}
}

func TestBuildFiltergraphRejectsInvalidRotate(t *testing.T) {
	t.Parallel()

	_, err := BuildFiltergraph(core.MediaTransformSpec{RotateDegrees: 45})
	if err == nil || !strings.Contains(err.Error(), "rotate_degrees") {
		t.Fatalf("expected rotate_degrees rejection, got %v", err)
	}
}

func TestBuildFiltergraphRejectsConflictingOps(t *testing.T) {
	t.Parallel()

	_, err := BuildFiltergraph(core.MediaTransformSpec{
		Crop: "1280:720:0:0",
		Pan:  "iw/2:ih/2:0:0",
	})
	if err == nil || !strings.Contains(err.Error(), "crop and pan") {
		t.Fatalf("expected crop/pan conflict, got %v", err)
	}
}

func TestBuildABRLadderEmitsOneOutputPerRendition(t *testing.T) {
	t.Parallel()

	outputs, err := BuildABRLadder([]core.Rendition{
		{Name: "1080p", Scale: "1080p", BitrateKbps: 6000},
		{Name: "720p", Scale: "720p", BitrateKbps: 3000},
		{Name: "480p", Scale: "480p", BitrateKbps: 1200},
	})
	if err != nil {
		t.Fatalf("BuildABRLadder: %v", err)
	}
	if len(outputs) != 3 {
		t.Fatalf("outputs = %d, want 3", len(outputs))
	}
	if outputs[1].Name != "720p" {
		t.Fatalf("second output = %#v", outputs[1])
	}
	wantArgs := []string{"-map", "0:v:0", "-vf", "scale=-2:720", "-b:v", "3000k", "-f", "hls", "720p.m3u8"}
	if strings.Join(outputs[1].Args, "\x00") != strings.Join(wantArgs, "\x00") {
		t.Fatalf("720p args = %#v, want %#v", outputs[1].Args, wantArgs)
	}
}

func TestFFmpegImageRefIsDigestPinned(t *testing.T) {
	t.Parallel()

	ref := ImageRef()
	if !strings.Contains(ref, "@sha256:") {
		t.Fatalf("image ref is not digest-pinned: %q", ref)
	}
	if !strings.HasPrefix(ref, "jrottenberg/ffmpeg:6.1-alpine@sha256:") {
		t.Fatalf("image ref = %q", ref)
	}
}

func TestManagedRuntimeBundlesPinFFmpegImage(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../managed-runtime-bundles.json")
	if err != nil {
		t.Fatalf("read managed-runtime-bundles.json: %v", err)
	}
	var manifest struct {
		Bundles []core.ManagedRuntimeBundleDescriptor `json:"bundles"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatalf("decode managed runtime bundles: %v", err)
	}
	if len(manifest.Bundles) != 1 {
		t.Fatalf("bundle count = %d, want 1", len(manifest.Bundles))
	}
	bundle := manifest.Bundles[0]
	if bundle.Family != core.RuntimeBackendFamilyDocker {
		t.Fatalf("family = %q", bundle.Family)
	}
	if bundle.ArtifactName != "jrottenberg-ffmpeg-6.1-alpine" {
		t.Fatalf("artifact name = %q", bundle.ArtifactName)
	}
	if bundle.ArtifactDigest != imageDigest {
		t.Fatalf("artifact digest = %q", bundle.ArtifactDigest)
	}
	if bundle.ConformanceProfile != "ffmpeg-transform-v1" {
		t.Fatalf("conformance profile = %q", bundle.ConformanceProfile)
	}
	if err := bundle.ValidateAt(time.Date(2026, 6, 30, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatalf("bundle descriptor did not validate: %v", err)
	}
}
