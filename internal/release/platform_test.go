package release

import "testing"

func TestAssetName(t *testing.T) {
	tests := []struct {
		component Component
		goos      string
		goarch    string
		want      string
	}{
		{ComponentPT, "darwin", "arm64", "pt-darwin-arm64"},
		{ComponentPT, "windows", "amd64", "pt-windows-amd64.exe"},
		{ComponentServer, "linux", "amd64", "plumtree-server-linux-amd64"},
	}
	for _, test := range tests {
		got, err := AssetName(test.component, test.goos, test.goarch)
		if err != nil {
			t.Fatalf("AssetName(%q, %q, %q): %v", test.component, test.goos, test.goarch, err)
		}
		if got != test.want {
			t.Fatalf("AssetName(%q, %q, %q) = %q, want %q", test.component, test.goos, test.goarch, got, test.want)
		}
	}
}

func TestAssetNameRejectsUnsupportedPlatform(t *testing.T) {
	if _, err := AssetName(ComponentPT, "plan9", "amd64"); err == nil {
		t.Fatal("expected unsupported operating system error")
	}
	if _, err := AssetName(ComponentPT, "linux", "riscv64"); err == nil {
		t.Fatal("expected unsupported architecture error")
	}
	if _, err := AssetName(Component("unknown"), "linux", "amd64"); err == nil {
		t.Fatal("expected unsupported component error")
	}
}
