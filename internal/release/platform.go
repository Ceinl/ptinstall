package release

import (
	"fmt"
	"runtime"
)

type Component string

const (
	ComponentPT     Component = "pt"
	ComponentServer Component = "plumtree-server"
)

func AssetName(component Component, goos, goarch string) (string, error) {
	switch component {
	case ComponentPT, ComponentServer:
	default:
		return "", fmt.Errorf("unsupported component %q", component)
	}

	switch goos {
	case "darwin", "linux", "windows":
	default:
		return "", fmt.Errorf("unsupported operating system %q", goos)
	}
	switch goarch {
	case "amd64", "arm64":
	default:
		return "", fmt.Errorf("unsupported architecture %q", goarch)
	}

	ext := ""
	if goos == "windows" {
		ext = ".exe"
	}
	return fmt.Sprintf("%s-%s-%s%s", component, goos, goarch, ext), nil
}

func CurrentAssetName(component Component) (string, error) {
	return AssetName(component, runtime.GOOS, runtime.GOARCH)
}

func InstalledName(component Component) string {
	name := string(component)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return name
}
