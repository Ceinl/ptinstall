package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallDownloadsAndVerifiesReleaseAsset(t *testing.T) {
	payload := []byte("test pt binary")
	digest := sha256.Sum256(payload)
	hash := hex.EncodeToString(digest[:])
	assetName, err := CurrentAssetName(ComponentPT)
	if err != nil {
		t.Fatal(err)
	}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Ceinl/plumtree/releases/latest":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v1.2.3",
				Assets: []Asset{
					{Name: assetName, BrowserDownloadURL: server.URL + "/assets/" + assetName, Size: int64(len(payload))},
					{Name: "checksums.txt", BrowserDownloadURL: server.URL + "/assets/checksums.txt"},
				},
			})
		case "/assets/" + assetName:
			_, _ = w.Write(payload)
		case "/assets/checksums.txt":
			fmt.Fprintf(w, "%s  %s\n", hash, assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &Client{
		APIBase:    server.URL,
		Owner:      "Ceinl",
		Repository: "plumtree",
		HTTPClient: server.Client(),
	}
	destination := t.TempDir()
	result, err := client.Install(context.Background(), ComponentPT, "latest", destination)
	if err != nil {
		t.Fatal(err)
	}
	if result.Version != "v1.2.3" || result.Checksum != hash {
		t.Fatalf("unexpected result: %+v", result)
	}
	got, err := os.ReadFile(filepath.Join(destination, InstalledName(ComponentPT)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("installed payload = %q, want %q", got, payload)
	}
}

func TestInstallRejectsChecksumMismatch(t *testing.T) {
	payload := []byte("test pt binary")
	assetName, err := CurrentAssetName(ComponentPT)
	if err != nil {
		t.Fatal(err)
	}

	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/Ceinl/plumtree/releases/tags/v1.0.0":
			_ = json.NewEncoder(w).Encode(Release{
				TagName: "v1.0.0",
				Assets: []Asset{
					{Name: assetName, BrowserDownloadURL: server.URL + "/asset"},
					{Name: "checksums.txt", BrowserDownloadURL: server.URL + "/checksums"},
				},
			})
		case "/asset":
			_, _ = w.Write(payload)
		case "/checksums":
			fmt.Fprintf(w, "%s  %s\n", strings.Repeat("0", 64), assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := &Client{APIBase: server.URL, Owner: "Ceinl", Repository: "plumtree", HTTPClient: server.Client()}
	destination := t.TempDir()
	_, err = client.Install(context.Background(), ComponentPT, "v1.0.0", destination)
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("Install error = %v, want checksum mismatch", err)
	}
	if _, statErr := os.Stat(filepath.Join(destination, InstalledName(ComponentPT))); !os.IsNotExist(statErr) {
		t.Fatalf("target exists after failed verification: %v", statErr)
	}
}
