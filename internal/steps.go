package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
	mediaffmpeg "github.com/GoCodeAlone/workflow-plugin-media/ffmpeg"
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
	_ = triggerData
	_ = stepOutputs
	_ = current
	_ = metadata
	merged := map[string]any{}
	for key, value := range s.config {
		merged[key] = value
	}
	for key, value := range config {
		merged[key] = value
	}
	req, err := parseTransformRequest(merged)
	if err != nil {
		return nil, err
	}
	if err := RunMediaTransform(ctx, req); err != nil {
		return nil, err
	}
	return &sdk.StepResult{
		Output: map[string]any{
			"status":     "ok",
			"artifact":   req.Output,
			"filter_vf":  req.Filtergraph,
			"image_ref":  mediaffmpeg.ImageRef(),
			"input_path": req.Input,
		},
	}, nil
}

type TransformRequest struct {
	Input       string
	Output      string
	Spec        core.MediaTransformSpec
	Filtergraph string
}

func parseTransformRequest(config map[string]any) (TransformRequest, error) {
	req := TransformRequest{
		Input:  stringValue(config["input"]),
		Output: stringValue(config["output"]),
	}
	if req.Input == "" {
		return req, errors.New("input is required")
	}
	if req.Output == "" {
		return req, errors.New("output is required")
	}
	transform, _ := config["transform"].(map[string]any)
	fps, err := intValue("fps", transform["fps"])
	if err != nil {
		return req, err
	}
	bitrate, err := intValue("bitrate_kbps", transform["bitrate_kbps"])
	if err != nil {
		return req, err
	}
	req.Spec = core.MediaTransformSpec{
		Scale: stringValue(transform["scale"]),
		Crop:  stringValue(transform["crop"]),
		Pan:   stringValue(transform["pan"]),
		FPS:   fps,
		Codec: stringValue(transform["codec"]),
	}
	if bitrate > 0 {
		req.Spec.BitrateKbps = bitrate
	}
	graph, err := mediaffmpeg.BuildFiltergraph(req.Spec)
	if err != nil {
		return req, err
	}
	req.Filtergraph = graph
	return req, nil
}

func RunMediaTransform(ctx context.Context, req TransformRequest) error {
	if err := os.MkdirAll(filepath.Dir(req.Output), 0o755); err != nil {
		return err
	}
	args := []string{"-y", "-i", req.Input}
	if req.Filtergraph != "" {
		args = append(args, "-vf", req.Filtergraph)
	}
	if req.Spec.Codec != "" {
		args = append(args, "-c:v", req.Spec.Codec)
	}
	if req.Spec.BitrateKbps > 0 {
		args = append(args, "-b:v", strconv.Itoa(req.Spec.BitrateKbps)+"k")
	}
	args = append(args, req.Output)
	return runFFmpeg(ctx, args, req.Input, req.Output)
}

func runFFmpeg(ctx context.Context, args []string, input, output string) error {
	if path, err := exec.LookPath("ffmpeg"); err == nil {
		cmd := exec.CommandContext(ctx, path, args...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("ffmpeg: %w: %s", err, out)
		}
		return nil
	}
	if _, err := exec.LookPath("docker"); err != nil {
		return errors.New("ffmpeg or docker is required")
	}
	inputDir := filepath.Dir(input)
	outputDir := filepath.Dir(output)
	if inputDir != outputDir {
		return errors.New("docker ffmpeg fallback requires input and output in the same directory")
	}
	dockerArgs := []string{
		"run", "--rm", "--platform", "linux/amd64",
		"-v", inputDir + ":/work",
		"-w", "/work",
		"--entrypoint", "ffmpeg",
		mediaffmpeg.ImageRef(),
	}
	for _, arg := range args {
		switch arg {
		case input:
			dockerArgs = append(dockerArgs, filepath.Base(input))
		case output:
			dockerArgs = append(dockerArgs, filepath.Base(output))
		default:
			dockerArgs = append(dockerArgs, arg)
		}
	}
	cmd := exec.CommandContext(ctx, "docker", dockerArgs...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("docker ffmpeg: %w: %s", err, out)
	}
	return nil
}

func stringValue(value any) string {
	switch v := value.(type) {
	case string:
		return strings.TrimSpace(v)
	default:
		return ""
	}
}

func intValue(field string, value any) (int, error) {
	switch v := value.(type) {
	case int:
		return v, nil
	case int64:
		return int(v), nil
	case float64:
		if math.Trunc(v) != v {
			return 0, fmt.Errorf("%s must be an integer", field)
		}
		return int(v), nil
	case json.Number:
		i, err := v.Int64()
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer", field)
		}
		return int(i), nil
	default:
		return 0, nil
	}
}
