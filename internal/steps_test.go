package internal

import (
	"context"
	"encoding/json"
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
