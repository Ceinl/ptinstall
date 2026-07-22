package release

import (
	"strings"
	"testing"
)

func TestParseChecksums(t *testing.T) {
	hash := strings.Repeat("ab", 32)
	checksums, err := ParseChecksums(strings.NewReader("# release\n" + hash + "  pt-linux-amd64\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got := checksums["pt-linux-amd64"]; got != hash {
		t.Fatalf("checksum = %q, want %q", got, hash)
	}
}

func TestParseChecksumsRejectsInvalidHex(t *testing.T) {
	_, err := ParseChecksums(strings.NewReader(strings.Repeat("z", 64) + "  pt-linux-amd64\n"))
	if err == nil {
		t.Fatal("expected invalid checksum error")
	}
}
