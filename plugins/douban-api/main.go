package main

import (
	"github.com/Mzxya/novaemby-plugins/sdk"
)

const pluginVersion = "0.1.14"

func main() {
	app := &application{}
	sdk.Run(&sdk.Plugin{
		OnInit:      app.initialize,
		OnConfigure: app.configure,
		Routes:      app.routes(),
		OnMetadata:  app.metadata,
		OnShutdown:  app.shutdown,
	})
}
