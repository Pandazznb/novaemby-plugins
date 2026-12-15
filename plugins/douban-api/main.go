package main

import (
	"runtime/debug"

	"github.com/Mzxya/novaemby-plugins/sdk"
)

const (
	pluginVersion         = "0.1.24"
	pluginMemorySoftLimit = 192 << 20
)

func main() {
	debug.SetMemoryLimit(pluginMemorySoftLimit)
	app := &application{}
	sdk.Run(&sdk.Plugin{
		OnInit:      app.initialize,
		OnConfigure: app.configure,
		Routes:      app.routes(),
		OnMetadata:  app.metadata,
		OnShutdown:  app.shutdown,
	})
}
