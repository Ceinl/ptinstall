package release

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func DefaultBinDir() (string, error) {
	if dir := strings.TrimSpace(os.Getenv("GOBIN")); dir != "" {
		return filepath.Abs(dir)
	}
	if dir := goEnv("GOBIN"); dir != "" {
		return filepath.Abs(dir)
	}
	if path := goEnv("GOPATH"); path != "" {
		first := strings.Split(path, string(os.PathListSeparator))[0]
		if first != "" {
			return filepath.Abs(filepath.Join(first, "bin"))
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve install directory: %w", err)
	}
	return filepath.Join(home, "go", "bin"), nil
}

func CacheDir(version string) (string, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("resolve cache directory: %w", err)
	}
	version = strings.TrimSpace(version)
	if version == "" {
		version = "latest"
	}
	return filepath.Join(base, "ptinstall", version), nil
}

func goEnv(key string) string {
	out, err := exec.Command("go", "env", key).Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
