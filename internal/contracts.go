package internal

import core "github.com/GoCodeAlone/workflow-plugin-compute-core/protocol"

const (
	mediaContractVersion = "v0.1.0"

	mediaConfigSchemaRef          = "schema://providers/workflow-plugin-media/media-transform/config/v1"
	mediaConfigSchemaDigest       = "sha256:bfb0d9defe0e57bc5d7cb247340f2e0a2681bc40b16a5ce4d145004de01c839c"
	mediaOperationInputSchemaRef  = "schema://providers/workflow-plugin-media/media-transform/operation-input/v1"
	mediaOperationInputDigest     = "sha256:355d2ced82a13a9a04f16a7036f9bbccfbaf1c6d440fda07ae0ac5d3350f5b71"
	mediaOperationOutputSchemaRef = "schema://providers/workflow-plugin-media/media-transform/operation-output/v1"
	mediaOperationOutputDigest    = "sha256:65de610e3be461d67ed127f23034f98b5e284ca34db874949281daaba81a3487"

	mediaExecutorProvider   = "ffmpeg-execution"
	mediaConformanceProfile = "ffmpeg-transform-v1"
	ffmpegImageDigest       = "sha256:4641478865a2387bb1d180dd9263e7226dab887c0789e02fa077fe919ef543df"
	ffmpegRootFSDigest      = "sha256:4329259d71cb43a27d3fe27304c15e8c9ebe66b94d2bf85b2d39613203c12cd5"
)

// ProviderContracts returns the public media-transform provider contract catalog.
func ProviderContracts() []core.ProviderContract {
	return []core.ProviderContract{MediaTransformContract()}
}

// MediaTransformContract describes the ffmpeg-backed media-transform provider.
func MediaTransformContract() core.ProviderContract {
	tier := core.ExecutionHardenedContainer
	proof := core.ProofArtifactHash
	runtimeProfile := core.DefaultProviderRuntimeProfile(mediaExecutorProvider, tier, proof)
	runtimeProfile.ID = mediaExecutorProvider + "-" + string(tier) + "-" + string(proof) + "-runtime"
	runtimeProfile.ConformanceProfiles = append(runtimeProfile.ConformanceProfiles, mediaConformanceProfile)

	return core.ProviderContract{
		ProtocolVersion:    core.Version,
		ID:                 "workflow-plugin-media.media-transform.v1",
		PluginID:           "workflow-plugin-media",
		ProviderID:         "media-transform",
		ContractID:         "workflow-plugin-media.media-transform.v1",
		Version:            mediaContractVersion,
		DisplayName:        "ffmpeg media-transform provider",
		ConfigSchemaRef:    mediaConfigSchemaRef,
		ConfigSchemaDigest: mediaConfigSchemaDigest,
		OperatingModes: []core.NetworkOperatingMode{
			core.NetworkModeBatch,
		},
		WorkloadKinds: []string{string(core.WorkloadMediaTransform)},
		ExecutorProviders: []string{
			mediaExecutorProvider,
		},
		ExecutionSecurityTiers: []core.ExecutionSecurityTier{
			tier,
		},
		ProofTiers: []core.ProofTier{
			proof,
		},
		NetworkModes: []core.NetworkMode{
			core.NetworkModeDirect,
			core.NetworkModeOffline,
		},
		Operations: providerOperations(
			"transform",
			"batch_transform",
			"restream_push",
			"add_destination",
			"remove_destination",
		),
		RuntimeContract: core.ProviderRuntimeContract{
			Profiles: []core.ProviderRuntimeProfile{runtimeProfile},
		},
	}
}

// RuntimeAdapterContracts returns this plugin's execution adapter metadata.
func RuntimeAdapterContracts() []core.RuntimeAdapterContract {
	return []core.RuntimeAdapterContract{{
		ProtocolVersion: core.Version,
		AdapterID:       mediaExecutorProvider,
		Descriptor: core.RuntimeDescriptor{
			Name:                  mediaExecutorProvider,
			Version:               mediaContractVersion,
			ExecutionSecurityTier: core.ExecutionHardenedContainer,
			ProofTier:             core.ProofArtifactHash,
			ImageDigest:           ffmpegImageDigest,
			RootFSDigest:          ffmpegRootFSDigest,
		},
		Kinds: []core.RuntimeAdapterKind{
			core.RuntimeAdapterExecution,
		},
		WorkloadKinds: []core.WorkloadKind{
			core.WorkloadMediaTransform,
		},
		RuntimeProfiles: []core.RuntimeProfile{
			core.RuntimeProfileSandboxedOCI,
		},
		WorkspacePolicy: core.RuntimeWorkspaceRequired,
		ConformanceProfiles: []string{
			mediaConformanceProfile,
		},
	}}
}

func providerOperations(ids ...string) []core.ProviderOperation {
	operations := make([]core.ProviderOperation, 0, len(ids))
	for _, id := range ids {
		operations = append(operations, core.ProviderOperation{
			ID:                 id,
			InputSchemaRef:     mediaOperationInputSchemaRef,
			InputSchemaDigest:  mediaOperationInputDigest,
			OutputSchemaRef:    mediaOperationOutputSchemaRef,
			OutputSchemaDigest: mediaOperationOutputDigest,
		})
	}
	return operations
}
