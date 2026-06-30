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

// MediaBatchTransformStep implements the media.batch_transform step.
type MediaBatchTransformStep struct {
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
		Output: transformOutput(req),
	}, nil
}

// Execute implements sdk.StepInstance.
func (s *MediaBatchTransformStep) Execute(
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
	merged := mergeMaps(s.config, config)
	items, err := parseBatchItems(merged["items"])
	if err != nil {
		return nil, err
	}
	base := copyMap(merged)
	delete(base, "items")
	outputs := make([]map[string]any, 0, len(items))
	for i, item := range items {
		req, err := parseTransformRequest(mergeMaps(base, item))
		if err != nil {
			return nil, BatchTransformError{Index: i, Outputs: outputs, Err: err}
		}
		if err := RunMediaTransform(ctx, req); err != nil {
			return nil, BatchTransformError{Index: i, Outputs: outputs, Err: err}
		}
		outputs = append(outputs, transformOutput(req))
	}
	return &sdk.StepResult{
		Output: map[string]any{
			"status": "ok",
			"count":  len(outputs),
			"items":  outputs,
		},
	}, nil
}

type BatchTransformError struct {
	Index   int
	Outputs []map[string]any
	Err     error
}

func (e BatchTransformError) Error() string {
	return fmt.Sprintf("items[%d]: %v", e.Index, e.Err)
}

func (e BatchTransformError) Unwrap() error {
	return e.Err
}

type TransformRequest struct {
	Input         string
	Output        string
	Spec          core.MediaTransformSpec
	Filtergraph   string
	ArtifactRefs  []string
	ContentInputs []core.ContentInputRef
	StreamInputs  []core.StreamInputRef
}

func parseTransformRequest(config map[string]any) (TransformRequest, error) {
	req := TransformRequest{
		Input:        stringValue(config["input"]),
		Output:       stringValue(config["output"]),
		ArtifactRefs: parseStringSlice(config["artifact_refs"]),
	}
	var err error
	req.ContentInputs, err = parseContentInputs(config["content_inputs"])
	if err != nil {
		return req, err
	}
	req.StreamInputs, err = parseStreamInputs(config["stream_inputs"])
	if err != nil {
		return req, err
	}
	if err := validateArtifactRefs(req.ArtifactRefs); err != nil {
		return req, err
	}
	if req.Input == "" {
		req.Input = firstMaterializedContentPath(req.ContentInputs)
	}
	if req.Input == "" {
		req.Input = firstStreamURL(req.StreamInputs)
	}
	if req.Input == "" {
		return req, errors.New("input, content_inputs, or stream_inputs is required")
	}
	if req.Output == "" {
		return req, errors.New("output is required")
	}
	transform := mapValue(config["transform"])
	fps, err := intValue("fps", transform["fps"])
	if err != nil {
		return req, err
	}
	bitrate, err := intValue("bitrate_kbps", transform["bitrate_kbps"])
	if err != nil {
		return req, err
	}
	rotate, err := intValue("rotate_degrees", transform["rotate_degrees"])
	if err != nil {
		return req, err
	}
	renditions, err := parseRenditions(transform["renditions"])
	if err != nil {
		return req, err
	}
	req.Spec = core.MediaTransformSpec{
		Scale:         stringValue(transform["scale"]),
		Crop:          stringValue(transform["crop"]),
		Pan:           stringValue(transform["pan"]),
		FPS:           fps,
		Codec:         stringValue(transform["codec"]),
		Container:     stringValue(transform["container"]),
		Transpose:     stringValue(transform["transpose"]),
		RotateDegrees: rotate,
		Renditions:    renditions,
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
	if len(req.Spec.Renditions) > 0 {
		if err := os.MkdirAll(req.Output, 0o755); err != nil {
			return err
		}
		outputs, err := mediaffmpeg.BuildABRLadder(req.Spec.Renditions)
		if err != nil {
			return err
		}
		args := []string{"-y", "-i", req.Input}
		for _, output := range outputs {
			args = append(args, absolutizeOutputArgs(output.Args, req.Output)...)
		}
		return runFFmpeg(ctx, args, req.Input, req.Output)
	}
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

func transformOutput(req TransformRequest) map[string]any {
	output := map[string]any{
		"status":     "ok",
		"artifact":   req.Output,
		"filter_vf":  req.Filtergraph,
		"image_ref":  mediaffmpeg.ImageRef(),
		"input_path": req.Input,
	}
	if len(req.ArtifactRefs) > 0 {
		output["artifact_refs"] = req.ArtifactRefs
	}
	if len(req.ContentInputs) > 0 {
		output["content_inputs"] = req.ContentInputs
	}
	if len(req.StreamInputs) > 0 {
		output["stream_inputs"] = req.StreamInputs
	}
	return output
}

func absolutizeOutputArgs(args []string, outputDir string) []string {
	next := slicesClone(args)
	for i, arg := range next {
		if strings.HasSuffix(arg, ".m3u8") {
			next[i] = filepath.Join(outputDir, filepath.Base(arg))
		}
	}
	return next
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

func mapValue(value any) map[string]any {
	if value == nil {
		return nil
	}
	if typed, ok := value.(map[string]any); ok {
		return typed
	}
	decoded := map[string]any{}
	if err := decodeConfigValue(value, &decoded); err != nil {
		return nil
	}
	return decoded
}

func parseStringSlice(value any) []string {
	if value == nil {
		return nil
	}
	if typed, ok := value.([]string); ok {
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if strings.TrimSpace(item) != "" {
				out = append(out, strings.TrimSpace(item))
			}
		}
		return out
	}
	values, ok := value.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(values))
	for _, item := range values {
		if str := stringValue(item); str != "" {
			out = append(out, str)
		}
	}
	return out
}

func parseContentInputs(value any) ([]core.ContentInputRef, error) {
	var refs []core.ContentInputRef
	if err := decodeOptionalConfigValue(value, &refs); err != nil {
		return nil, fmt.Errorf("content_inputs: %w", err)
	}
	for i, ref := range refs {
		if err := ref.Validate(); err != nil {
			return nil, fmt.Errorf("content_inputs[%d]: %w", i, err)
		}
	}
	return refs, nil
}

func parseStreamInputs(value any) ([]core.StreamInputRef, error) {
	var refs []core.StreamInputRef
	if err := decodeOptionalConfigValue(value, &refs); err != nil {
		return nil, fmt.Errorf("stream_inputs: %w", err)
	}
	for i, ref := range refs {
		if err := ref.Validate(); err != nil {
			return nil, fmt.Errorf("stream_inputs[%d]: %w", i, err)
		}
	}
	return refs, nil
}

func parseRenditions(value any) ([]core.Rendition, error) {
	var renditions []core.Rendition
	if err := decodeOptionalConfigValue(value, &renditions); err != nil {
		return nil, fmt.Errorf("renditions: %w", err)
	}
	return renditions, nil
}

func decodeOptionalConfigValue(value any, out any) error {
	if value == nil {
		return nil
	}
	return decodeConfigValue(value, out)
}

func decodeConfigValue(value any, out any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, out); err != nil {
		return err
	}
	return nil
}

func validateArtifactRefs(refs []string) error {
	for i, ref := range refs {
		if ref == "" {
			return fmt.Errorf("artifact_refs[%d] is required", i)
		}
		if strings.TrimSpace(ref) != ref || strings.ContainsAny(ref, "\t\r\n \x00") {
			return fmt.Errorf("artifact_refs[%d] must not contain whitespace or NUL", i)
		}
		if !strings.HasPrefix(ref, "artifact://") {
			return fmt.Errorf("artifact_refs[%d] must use artifact://", i)
		}
	}
	return nil
}

func firstMaterializedContentPath(refs []core.ContentInputRef) string {
	for _, ref := range refs {
		if ref.TargetPath != "" {
			return ref.TargetPath
		}
	}
	return ""
}

func firstStreamURL(refs []core.StreamInputRef) string {
	for _, ref := range refs {
		if ref.Handle.URL != "" {
			return ref.Handle.URL
		}
	}
	return ""
}

func parseBatchItems(value any) ([]map[string]any, error) {
	var items []map[string]any
	if err := decodeOptionalConfigValue(value, &items); err != nil {
		return nil, fmt.Errorf("items: %w", err)
	}
	if len(items) == 0 {
		return nil, errors.New("items are required")
	}
	return items, nil
}

func mergeMaps(base, override map[string]any) map[string]any {
	merged := copyMap(base)
	for key, value := range override {
		merged[key] = value
	}
	return merged
}

func copyMap(in map[string]any) map[string]any {
	out := map[string]any{}
	for key, value := range in {
		out[key] = value
	}
	return out
}

func slicesClone[T any](in []T) []T {
	out := make([]T, len(in))
	copy(out, in)
	return out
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
