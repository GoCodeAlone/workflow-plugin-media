package internal

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

func TestMediaTransformStepTranscodesFixtureClip(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "input.mp4")
	output := filepath.Join(tmp, "output.mp4")
	makeFixtureClip(t, input)

	step := &MediaTransformStep{config: map[string]any{
		"input":  input,
		"output": output,
		"transform": map[string]any{
			"scale": "320x180",
			"fps":   float64(15),
		},
	}}

	result, err := step.Execute(context.Background(), nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute media.transform: %v", err)
	}
	if result.Output["artifact"] != output {
		t.Fatalf("artifact = %#v, want %q", result.Output["artifact"], output)
	}
	probe := probeClip(t, output)
	if probe.Width != 320 || probe.Height != 180 {
		t.Fatalf("resolution = %dx%d, want 320x180", probe.Width, probe.Height)
	}
	if probe.FPS != "15/1" {
		t.Fatalf("fps = %q, want 15/1", probe.FPS)
	}
}

func TestMediaTransformStepUsesMaterializedContentInput(t *testing.T) {
	tmp := t.TempDir()
	t.Chdir(tmp)
	input := filepath.Join("inputs", "source.mp4")
	output := filepath.Join("inputs", "content.mp4")
	if err := os.MkdirAll(filepath.Dir(input), 0o755); err != nil {
		t.Fatalf("mkdir input dir: %v", err)
	}
	makeFixtureClip(t, input)

	step := &MediaTransformStep{config: map[string]any{
		"output": output,
		"content_inputs": []map[string]any{{
			"name":         "source",
			"ref":          "s3://media-bucket/source.mp4",
			"target_path":  input,
			"content_type": "video/mp4",
			"provider_id":  "workflow-plugin-aws",
		}},
		"artifact_refs": []any{"artifact://pool/tasks/task-1/source.mp4"},
	}}

	result, err := step.Execute(context.Background(), nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute media.transform: %v", err)
	}
	if result.Output["input_path"] != input {
		t.Fatalf("input_path = %#v, want %q", result.Output["input_path"], input)
	}
	if result.Output["artifact_refs"] == nil {
		t.Fatalf("artifact refs missing from output: %#v", result.Output)
	}
}

func TestParseTransformRequestUsesStreamInputURLWithoutTokenValue(t *testing.T) {
	req, err := parseTransformRequest(map[string]any{
		"output": "out.mp4",
		"stream_inputs": []map[string]any{{
			"name": "live",
			"handle": map[string]any{
				"url":            "rtmp://stream.example/live/session-1",
				"protocol":       "rtmp",
				"auth_token_ref": "secret://stream/session-1/read-token",
				"codecs":         []any{"h264", "aac"},
				"expires_at":     "2026-06-30T08:00:00Z",
			},
			"provider_id": "workflow-plugin-stream",
		}},
	})
	if err != nil {
		t.Fatalf("parseTransformRequest: %v", err)
	}
	if req.Input != "rtmp://stream.example/live/session-1" {
		t.Fatalf("input = %q", req.Input)
	}
	if strings.Contains(req.Input, "secret://") || strings.Contains(req.Input, "read-token") {
		t.Fatalf("stream input leaked token ref into ffmpeg URL: %q", req.Input)
	}
}

func TestParseTransformRequestRejectsInvalidHandoffRefs(t *testing.T) {
	for name, config := range map[string]map[string]any{
		"artifact ref": {
			"input":         "in.mp4",
			"output":        "out.mp4",
			"artifact_refs": []any{"https://example.invalid/out.mp4"},
		},
		"content input": {
			"output": "out.mp4",
			"content_inputs": []map[string]any{{
				"name":        "source",
				"ref":         "s3://user:pass@media-bucket/source.mp4",
				"target_path": "inputs/source.mp4",
			}},
		},
		"stream input": {
			"output": "out.mp4",
			"stream_inputs": []map[string]any{{
				"name": "live",
				"handle": map[string]any{
					"url":            "rtmp://stream.example/live/session-1",
					"protocol":       "rtmp",
					"auth_token_ref": "raw-token",
					"codecs":         []any{"h264"},
					"expires_at":     "2026-06-30T08:00:00Z",
				},
			}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := parseTransformRequest(config); err == nil {
				t.Fatalf("expected invalid %s", name)
			}
		})
	}
}

func TestMediaBatchTransformStepRunsItemsSequentially(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "input.mp4")
	out1 := filepath.Join(tmp, "out1.mp4")
	out2 := filepath.Join(tmp, "out2.mp4")
	makeFixtureClip(t, input)

	step := &MediaBatchTransformStep{config: map[string]any{
		"items": []map[string]any{
			{"input": input, "output": out1, "transform": map[string]any{"fps": float64(15)}},
			{"input": input, "output": out2, "transform": map[string]any{"scale": "320x180"}},
		},
	}}

	result, err := step.Execute(context.Background(), nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute media.batch_transform: %v", err)
	}
	if result.Output["count"] != 2 {
		t.Fatalf("count = %#v", result.Output["count"])
	}
	items, ok := result.Output["items"].([]map[string]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items = %#v", result.Output["items"])
	}
	if items[0]["artifact"] != out1 || items[1]["artifact"] != out2 {
		t.Fatalf("item artifacts = %#v", items)
	}
}

func TestMediaBatchTransformStepStopsOnFirstFailureWithPriorOutputs(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "input.mp4")
	out1 := filepath.Join(tmp, "out1.mp4")
	makeFixtureClip(t, input)

	step := &MediaBatchTransformStep{config: map[string]any{
		"items": []map[string]any{
			{"input": input, "output": out1},
			{"input": input},
		},
	}}

	_, err := step.Execute(context.Background(), nil, nil, nil, nil, nil)
	var batchErr BatchTransformError
	if !errors.As(err, &batchErr) {
		t.Fatalf("expected BatchTransformError, got %T %v", err, err)
	}
	if batchErr.Index != 1 || len(batchErr.Outputs) != 1 {
		t.Fatalf("batch error = %+v", batchErr)
	}
}

func TestMediaTransformStepConvertsAudioFixture(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "input.wav")
	output := filepath.Join(tmp, "output.mp3")
	makeFixtureAudio(t, input)

	step := &MediaTransformStep{config: map[string]any{
		"input":  input,
		"output": output,
	}}
	if _, err := step.Execute(context.Background(), nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("Execute audio media.transform: %v", err)
	}
	if info, err := os.Stat(output); err != nil || info.Size() == 0 {
		t.Fatalf("audio output missing or empty: info=%v err=%v", info, err)
	}
}

func TestMediaTransformStepConvertsImageFixture(t *testing.T) {
	tmp := t.TempDir()
	input := filepath.Join(tmp, "input.png")
	output := filepath.Join(tmp, "output.jpg")
	makeFixtureImage(t, input)

	step := &MediaTransformStep{config: map[string]any{
		"input":  input,
		"output": output,
	}}
	if _, err := step.Execute(context.Background(), nil, nil, nil, nil, nil); err != nil {
		t.Fatalf("Execute image media.transform: %v", err)
	}
	if info, err := os.Stat(output); err != nil || info.Size() == 0 {
		t.Fatalf("image output missing or empty: info=%v err=%v", info, err)
	}
}

func TestRestreamPushBuildsRedactedAllowedTarget(t *testing.T) {
	lease := core.Lease{AllowedPushTargets: []string{"rtmps://live.example/app"}}
	cmd, err := RestreamPush(RestreamTarget{
		BaseURL: "rtmps://live.example/app",
		KeyRef:  "secret://org/live-key",
	}, lease, func(ref string) (string, error) {
		if ref != "secret://org/live-key" {
			t.Fatalf("unexpected key ref %q", ref)
		}
		return "super-secret-key", nil
	})
	if err != nil {
		t.Fatalf("RestreamPush: %v", err)
	}
	if cmd.URL != "rtmps://live.example/app/super-secret-key" {
		t.Fatalf("url = %q", cmd.URL)
	}
	if strings.Contains(cmd.SafeLog, "super-secret-key") || !strings.Contains(cmd.SafeLog, "(creds redacted)") {
		t.Fatalf("safe log leaked key or missed redaction: %q", cmd.SafeLog)
	}
}

func TestMediaTransformStepRejectsFractionalFPS(t *testing.T) {
	step := &MediaTransformStep{config: map[string]any{
		"input":  "in.mp4",
		"output": "out.mp4",
		"transform": map[string]any{
			"fps": 29.97,
		},
	}}

	_, err := step.Execute(context.Background(), nil, nil, nil, nil, nil)
	if err == nil || !strings.Contains(err.Error(), "fps must be an integer") {
		t.Fatalf("expected integer fps rejection, got %v", err)
	}
}

func TestRestreamPushRejectsTargetsOutsideLeaseAllowlist(t *testing.T) {
	lease := core.Lease{AllowedPushTargets: []string{"rtmps://live.example/app"}}
	_, err := RestreamPush(RestreamTarget{
		BaseURL: "rtmps://evil.example/app",
		KeyRef:  "secret://org/live-key",
	}, lease, func(ref string) (string, error) {
		return "super-secret-key", nil
	})
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("expected allowlist rejection, got %v", err)
	}
}

func TestDestinationSetAddRemoveMutatesLiveSet(t *testing.T) {
	set := NewDestinationSet()
	if err := set.Add(core.StreamDestination{TargetRef: "rtmps://live.example/app/main"}); err != nil {
		t.Fatalf("add destination: %v", err)
	}
	if err := set.Add(core.StreamDestination{TargetRef: "rtmps://live.example/app/backup"}); err != nil {
		t.Fatalf("add backup destination: %v", err)
	}
	if got := set.List(); !slices.ContainsFunc(got, func(dest core.StreamDestination) bool {
		return dest.TargetRef == "rtmps://live.example/app/main"
	}) {
		t.Fatalf("main destination missing: %#v", got)
	}
	if err := set.Remove("rtmps://live.example/app/main"); err != nil {
		t.Fatalf("remove destination: %v", err)
	}
	if got := set.List(); slices.ContainsFunc(got, func(dest core.StreamDestination) bool {
		return dest.TargetRef == "rtmps://live.example/app/main"
	}) {
		t.Fatalf("main destination still present: %#v", got)
	}
}

type clipProbe struct {
	Width  int
	Height int
	FPS    string
}

func makeFixtureClip(t *testing.T, output string) {
	t.Helper()
	args := []string{
		"-y",
		"-f", "lavfi",
		"-i", "testsrc=size=640x360:rate=30",
		"-t", "1",
		"-pix_fmt", "yuv420p",
		output,
	}
	runFFmpegTool(t, "ffmpeg", args, filepath.Dir(output))
}

func makeFixtureAudio(t *testing.T, output string) {
	t.Helper()
	args := []string{
		"-y",
		"-f", "lavfi",
		"-i", "sine=frequency=1000:duration=1",
		output,
	}
	runFFmpegTool(t, "ffmpeg", args, filepath.Dir(output))
}

func makeFixtureImage(t *testing.T, output string) {
	t.Helper()
	args := []string{
		"-y",
		"-f", "lavfi",
		"-i", "color=c=blue:s=64x64:d=1",
		"-frames:v", "1",
		output,
	}
	runFFmpegTool(t, "ffmpeg", args, filepath.Dir(output))
}

func probeClip(t *testing.T, input string) clipProbe {
	t.Helper()
	args := []string{
		"-v", "error",
		"-select_streams", "v:0",
		"-show_entries", "stream=width,height,avg_frame_rate",
		"-of", "json",
		input,
	}
	out := runFFmpegTool(t, "ffprobe", args, filepath.Dir(input))
	var decoded struct {
		Streams []struct {
			Width        int    `json:"width"`
			Height       int    `json:"height"`
			AvgFrameRate string `json:"avg_frame_rate"`
		} `json:"streams"`
	}
	if err := json.Unmarshal(out, &decoded); err != nil {
		t.Fatalf("decode ffprobe output: %v\n%s", err, out)
	}
	if len(decoded.Streams) != 1 {
		t.Fatalf("stream count = %d", len(decoded.Streams))
	}
	return clipProbe{
		Width:  decoded.Streams[0].Width,
		Height: decoded.Streams[0].Height,
		FPS:    decoded.Streams[0].AvgFrameRate,
	}
}

func runFFmpegTool(t *testing.T, tool string, args []string, mountDir string) []byte {
	t.Helper()
	if path, err := exec.LookPath(tool); err == nil {
		cmd := exec.Command(path, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s %s: %v\n%s", tool, strings.Join(args, " "), err, out)
		}
		return out
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skipf("%s and docker are unavailable", tool)
	}
	dockerArgs := []string{
		"run", "--rm", "--platform", "linux/amd64",
		"-v", mountDir + ":/work",
		"-w", "/work",
		"--entrypoint", tool,
		"jrottenberg/ffmpeg:6.1-alpine@sha256:4641478865a2387bb1d180dd9263e7226dab887c0789e02fa077fe919ef543df",
	}
	for _, arg := range args {
		if strings.HasPrefix(arg, mountDir+string(os.PathSeparator)) {
			dockerArgs = append(dockerArgs, filepath.Base(arg))
		} else {
			dockerArgs = append(dockerArgs, arg)
		}
	}
	cmd := exec.Command("docker", dockerArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("docker %s: %v\n%s", strings.Join(dockerArgs, " "), err, out)
	}
	return out
}
