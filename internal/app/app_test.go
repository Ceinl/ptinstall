package app

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Ceinl/ptinstall/internal/release"
)

type fakeClient struct{}

func (fakeClient) Resolve(context.Context, string) (release.Release, error) {
	return release.Release{TagName: "v1.2.3", Assets: []release.Asset{{Name: "checksums.txt"}}}, nil
}

func (fakeClient) Install(_ context.Context, component release.Component, _ string, destination string) (release.InstallResult, error) {
	return release.InstallResult{Component: component, Version: "v1.2.3", Path: destination + "/" + release.InstalledName(component)}, nil
}

func TestHelp(t *testing.T) {
	var out, errOut bytes.Buffer
	a := New(fakeClient{}, "test", strings.NewReader(""), &out, &errOut)
	if code := a.Run(context.Background(), []string{"help"}); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "ptinstall pt install") {
		t.Fatalf("help output missing command: %q", out.String())
	}
}

func TestGoRunSeparator(t *testing.T) {
	var out, errOut bytes.Buffer
	a := New(fakeClient{}, "test", strings.NewReader(""), &out, &errOut)
	if code := a.Run(context.Background(), []string{"--", "version"}); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut.String())
	}
	if strings.TrimSpace(out.String()) != "test" {
		t.Fatalf("version output = %q", out.String())
	}
}

func TestInteractiveExit(t *testing.T) {
	var out, errOut bytes.Buffer
	a := New(fakeClient{}, "test", strings.NewReader("q\n"), &out, &errOut)
	if code := a.Run(context.Background(), nil); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "┌  Plumtree") {
		t.Fatalf("interactive output missing title: %q", out.String())
	}
	if !strings.Contains(out.String(), "1  Install or update pt (recommended)") {
		t.Fatalf("interactive output missing recommendation: %q", out.String())
	}
}

func TestInteractiveAcceptsNamedChoice(t *testing.T) {
	var out, errOut bytes.Buffer
	a := New(fakeClient{}, "test", strings.NewReader("doctor\nq\n"), &out, &errOut)
	if code := a.Run(context.Background(), nil); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Plumtree system check") || !strings.Contains(out.String(), "Release access") {
		t.Fatalf("interactive output missing system check: %q", out.String())
	}
}

func TestServerRunPassesArguments(t *testing.T) {
	var out, errOut bytes.Buffer
	a := New(fakeClient{}, "test", strings.NewReader(""), &out, &errOut)
	var gotPath string
	var gotArgs []string
	a.run = func(_ context.Context, path string, args []string, _ io.Reader, _, _ io.Writer) error {
		gotPath = path
		gotArgs = append([]string(nil), args...)
		return nil
	}
	if code := a.Run(context.Background(), []string{"server", "run", "--version", "v1.2.3", "--", "-addr", ":8080"}); code != 0 {
		t.Fatalf("exit code = %d, stderr = %q", code, errOut.String())
	}
	if !strings.HasSuffix(gotPath, release.InstalledName(release.ComponentServer)) {
		t.Fatalf("server path = %q", gotPath)
	}
	if strings.Join(gotArgs, " ") != "-addr :8080" {
		t.Fatalf("server args = %q", gotArgs)
	}
}
