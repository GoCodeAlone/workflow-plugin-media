package main

import (
	"fmt"
	"os"

	"github.com/GoCodeAlone/workflow-plugin-media/internal"
	"github.com/GoCodeAlone/workflow/plugin/external/sdk"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "--help" || os.Args[1] == "-h") {
		fmt.Println("workflow-plugin-media: Workflow external plugin for reusable ffmpeg media transforms.")
		return
	}
	sdk.Serve(internal.NewMediaProvider(),
		sdk.WithBuildVersion(sdk.ResolveBuildVersion(internal.Version)),
	)
}
