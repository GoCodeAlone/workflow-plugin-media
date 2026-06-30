package ffmpeg

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"
)

const (
	imageName   = "jrottenberg/ffmpeg:6.1-alpine"
	imageDigest = "sha256:4641478865a2387bb1d180dd9263e7226dab887c0789e02fa077fe919ef543df"
)

// Output describes one ffmpeg output argument set.
type Output struct {
	Name string
	Args []string
}

// ImageRef returns the digest-pinned ffmpeg runtime image.
func ImageRef() string {
	return imageName + "@" + imageDigest
}

// BuildFiltergraph renders a video filter chain from a media transform spec.
func BuildFiltergraph(spec core.MediaTransformSpec) (string, error) {
	if err := spec.Validate(); err != nil {
		return "", err
	}
	if spec.Crop != "" && spec.Pan != "" {
		return "", errors.New("crop and pan cannot both be set")
	}

	var filters []string
	if spec.Crop != "" {
		filters = append(filters, "crop="+spec.Crop)
	}
	if spec.Pan != "" {
		filters = append(filters, "crop="+spec.Pan)
	}
	if spec.Scale != "" {
		scale, err := scaleFilter(spec.Scale)
		if err != nil {
			return "", err
		}
		filters = append(filters, scale)
	}
	if spec.Transpose != "" {
		filters = append(filters, "transpose="+spec.Transpose)
	}
	if spec.RotateDegrees > 0 {
		filters = append(filters, fmt.Sprintf("rotate=%d*PI/180", spec.RotateDegrees))
	}
	if spec.FPS > 0 {
		filters = append(filters, "fps="+strconv.Itoa(spec.FPS))
	}
	return strings.Join(filters, ","), nil
}

// BuildABRLadder renders one HLS output argument set per rendition.
func BuildABRLadder(renditions []core.Rendition) ([]Output, error) {
	if len(renditions) == 0 {
		return nil, errors.New("renditions are required")
	}
	outputs := make([]Output, 0, len(renditions))
	for i, rendition := range renditions {
		if rendition.Name == "" {
			return nil, fmt.Errorf("renditions[%d].name is required", i)
		}
		scale, err := scaleFilter(rendition.Scale)
		if err != nil {
			return nil, fmt.Errorf("renditions[%d].scale: %w", i, err)
		}
		args := []string{"-map", "0:v:0", "-vf", scale}
		if rendition.BitrateKbps > 0 {
			args = append(args, "-b:v", strconv.Itoa(rendition.BitrateKbps)+"k")
		}
		args = append(args, "-f", "hls", rendition.Name+".m3u8")
		outputs = append(outputs, Output{Name: rendition.Name, Args: args})
	}
	return outputs, nil
}

func scaleFilter(scale string) (string, error) {
	scale = strings.TrimSpace(scale)
	if scale == "" {
		return "", errors.New("scale is required")
	}
	if height, ok := strings.CutSuffix(scale, "p"); ok {
		if _, err := strconv.Atoi(height); err != nil {
			return "", fmt.Errorf("invalid vertical scale %q", scale)
		}
		return "scale=-2:" + height, nil
	}
	if strings.Contains(scale, ":") {
		return "scale=" + scale, nil
	}
	if width, height, ok := strings.Cut(scale, "x"); ok {
		if _, err := strconv.Atoi(width); err != nil {
			return "", fmt.Errorf("invalid width %q", width)
		}
		if _, err := strconv.Atoi(height); err != nil {
			return "", fmt.Errorf("invalid height %q", height)
		}
		return "scale=" + width + ":" + height, nil
	}
	return "", fmt.Errorf("unsupported scale %q", scale)
}
