package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"

	"github.com/Ceinl/ptinstall/internal/app"
	"github.com/Ceinl/ptinstall/internal/release"
)

// version may be set with -ldflags for standalone builds. Go module builds,
// including `go run package@version`, obtain it from their build metadata.
var version string

func installerVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := release.NewClientFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, "ptinstall:", err)
		os.Exit(1)
	}

	application := app.New(client, installerVersion(), os.Stdin, os.Stdout, os.Stderr)
	os.Exit(application.Run(ctx, os.Args[1:]))
}
