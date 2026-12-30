package sdk

import "embed"

// StarterFiles contains only the standalone process SDK shipped by the CLI.
//
//go:embed extension.go fields.go pricing.go rpc.go
var StarterFiles embed.FS
