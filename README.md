# workflow-plugin-media

Reusable media transforms backed by ffmpeg.

## Installation

```sh
wfctl plugin install workflow-plugin-media
```

## Development

```sh
# Build
make build

# Test
make test

# Install locally
make install-local
```

## Step Types

- `media.transform` — transform one materialized media input, content input, or stream input.
- `media.batch_transform` — run `media.transform` sequentially for `items[]`; stops on the first failed item and preserves prior item outputs in the error.

## Media Transforms

`media.transform` accepts normal file paths, provider-materialized content inputs, or ffmpeg-readable stream URLs. The plugin does not fetch cloud objects itself and does not resolve stream tokens; storage plugins and the compute provider host own that work.

```yaml
steps:
  - name: transcode_clip
    type: media.transform
    config:
      input: workspace/input.mov
      output: workspace/output.mp4
      transform:
        scale: 720p
        fps: 30
        codec: libx264
        bitrate_kbps: 2500
        transpose: clock
        rotate_degrees: 90
```

Supported video filter fields include `scale`, `crop`, `pan`, `fps`, `transpose`, and `rotate_degrees`. Audio and image conversions work when ffmpeg can infer the conversion from the input and output formats.

ABR/HLS renditions can be declared on `transform.renditions`; each item declares `name`, `scale`, and optional `bitrate_kbps`.

## Batch Transforms

```yaml
steps:
  - name: render_ladder
    type: media.batch_transform
    config:
      items:
        - input: workspace/source.mov
          output: workspace/preview.mp4
          transform:
            scale: 480p
            bitrate_kbps: 1200
        - input: workspace/source.mov
          output: workspace/final.mp4
          transform:
            scale: 1080p
            bitrate_kbps: 6000
```

Batch execution is local and sequential. It is intended for small workflow-level batches, not parallel media farm scheduling.

## Content Inputs

Content inputs describe files that another plugin or compute host has already materialized into the workspace. For S3, use `workflow-plugin-aws` storage/download capabilities to fetch the object; this plugin consumes the resulting `target_path`.

```yaml
steps:
  - name: transcode_from_s3
    type: media.transform
    config:
      output: workspace/output.mp4
      content_inputs:
        - name: source
          ref: s3://media-bucket/input.mov
          target_path: inputs/input.mov
          content_type: video/quicktime
          provider_id: workflow-plugin-aws
```

`ref` accepts `content://`, `s3://`, `gs://`, and `spaces://` metadata references. Raw credentials in refs are rejected; use provider credential refs in the storage plugin.

## Stream Inputs

Stream inputs describe live handles supplied by `workflow-plugin-stream` or the compute host. The ffmpeg input URL is taken from the handle; token resolution remains outside this plugin.

```yaml
steps:
  - name: low_latency_variant
    type: media.transform
    config:
      output: workspace/live-out.mp4
      stream_inputs:
        - name: live
          provider_id: workflow-plugin-stream
          handle:
            url: rtmp://stream.example/live/session-1
            protocol: rtmp
            auth_token_ref: secret://stream/session-1/read-token
            codecs: [h264, aac]
            expires_at: "2026-06-30T08:00:00Z"
```

The `auth_token_ref` is validated as a secret reference and is not logged or embedded into ffmpeg arguments by this plugin.

## Runtime

The provider contract is in `media-providers.json`; runtime adapter metadata is in `runtime-adapters.json`. The default runtime image is digest-pinned to `jrottenberg/ffmpeg:6.1-alpine`.

Local execution uses `ffmpeg` when present. If ffmpeg is unavailable and Docker is installed, the plugin runs the pinned ffmpeg image. The Docker fallback requires input and output paths to live in the same directory.

## Registry

The plugin is published through `workflow-registry` as `workflow-plugin-media`. Release `v0.2.x` includes `media.batch_transform`, transpose/rotate filters, content inputs, stream inputs, and provider operation `batch_transform`.

## Module

Go module: `github.com/GoCodeAlone/workflow-plugin-media`
