package release

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxChecksumBytes = 1 << 20
	maxBinaryBytes   = 512 << 20
)

type InstallResult struct {
	Component Component
	Version   string
	Path      string
	Checksum  string
}

func (c *Client) Install(ctx context.Context, component Component, version, destinationDir string) (InstallResult, error) {
	rel, err := c.Resolve(ctx, version)
	if err != nil {
		return InstallResult{}, err
	}
	assetName, err := CurrentAssetName(component)
	if err != nil {
		return InstallResult{}, err
	}
	asset, ok := rel.Asset(assetName)
	if !ok {
		return InstallResult{}, fmt.Errorf("release %s does not contain %s", rel.TagName, assetName)
	}

	checksumsAsset, ok := findChecksumsAsset(rel)
	if !ok {
		return InstallResult{}, fmt.Errorf("release %s does not contain checksums.txt", rel.TagName)
	}
	checksumsBody, err := c.download(ctx, checksumsAsset, maxChecksumBytes)
	if err != nil {
		return InstallResult{}, err
	}
	checksumsBytes, readErr := io.ReadAll(io.LimitReader(checksumsBody, maxChecksumBytes+1))
	closeErr := checksumsBody.Close()
	if readErr != nil {
		return InstallResult{}, fmt.Errorf("read checksums: %w", readErr)
	}
	if closeErr != nil {
		return InstallResult{}, fmt.Errorf("close checksums response: %w", closeErr)
	}
	if len(checksumsBytes) > maxChecksumBytes {
		return InstallResult{}, fmt.Errorf("checksums.txt exceeds %d bytes", maxChecksumBytes)
	}
	checksums, err := ParseChecksums(bytes.NewReader(checksumsBytes))
	if err != nil {
		return InstallResult{}, err
	}
	expected, ok := checksums[assetName]
	if !ok {
		return InstallResult{}, fmt.Errorf("checksums.txt has no entry for %s", assetName)
	}

	if err := os.MkdirAll(destinationDir, 0o755); err != nil {
		return InstallResult{}, fmt.Errorf("create install directory: %w", err)
	}
	target := filepath.Join(destinationDir, InstalledName(component))
	actual, err := c.downloadAndReplace(ctx, asset, expected, target)
	if err != nil {
		return InstallResult{}, err
	}
	return InstallResult{Component: component, Version: rel.TagName, Path: target, Checksum: actual}, nil
}

func (c *Client) downloadAndReplace(ctx context.Context, asset Asset, expected, target string) (string, error) {
	body, err := c.download(ctx, asset, maxBinaryBytes)
	if err != nil {
		return "", err
	}
	defer body.Close()

	tmp, err := os.CreateTemp(filepath.Dir(target), ".ptinstall-*")
	if err != nil {
		return "", fmt.Errorf("create temporary install file: %w", err)
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(tmp, hash), io.LimitReader(body, maxBinaryBytes+1))
	closeErr := tmp.Close()
	if copyErr != nil {
		return "", fmt.Errorf("download %s: %w", asset.Name, copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("write %s: %w", target, closeErr)
	}
	if written > maxBinaryBytes {
		return "", fmt.Errorf("release asset %q exceeds %d bytes", asset.Name, maxBinaryBytes)
	}
	actual := hex.EncodeToString(hash.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		return "", fmt.Errorf("checksum mismatch for %s: got %s, want %s", asset.Name, actual, expected)
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return "", fmt.Errorf("make downloaded binary executable: %w", err)
	}
	if err := replaceFile(tmpPath, target); err != nil {
		return "", err
	}
	return actual, nil
}

func replaceFile(source, target string) error {
	backup := target + ".old"
	_ = os.Remove(backup)
	hadTarget := false
	if _, err := os.Stat(target); err == nil {
		hadTarget = true
		if err := os.Rename(target, backup); err != nil {
			return fmt.Errorf("prepare existing installation: %w", err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("inspect existing installation: %w", err)
	}
	if err := os.Rename(source, target); err != nil {
		if hadTarget {
			_ = os.Rename(backup, target)
		}
		return fmt.Errorf("install %s: %w", target, err)
	}
	if hadTarget {
		_ = os.Remove(backup)
	}
	return nil
}

func findChecksumsAsset(rel Release) (Asset, bool) {
	for _, name := range []string{"checksums.txt", "sha256sums.txt", "SHA256SUMS"} {
		if asset, ok := rel.Asset(name); ok {
			return asset, true
		}
	}
	return Asset{}, false
}
