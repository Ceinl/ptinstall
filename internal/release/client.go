package release

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	defaultAPIBase = "https://api.github.com"
	defaultRepo    = "Ceinl/plumtree"
	maxMetadata    = 4 << 20
)

type Asset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type Release struct {
	TagName string  `json:"tag_name"`
	Assets  []Asset `json:"assets"`
}

func (r Release) Asset(name string) (Asset, bool) {
	for _, asset := range r.Assets {
		if asset.Name == name {
			return asset, true
		}
	}
	return Asset{}, false
}

type Client struct {
	APIBase    string
	Owner      string
	Repository string
	Token      string
	HTTPClient *http.Client
}

func NewClientFromEnv() (*Client, error) {
	repository := strings.TrimSpace(os.Getenv("PTINSTALL_REPOSITORY"))
	if repository == "" {
		repository = defaultRepo
	}
	owner, name, ok := strings.Cut(repository, "/")
	if !ok || owner == "" || name == "" || strings.Contains(name, "/") {
		return nil, fmt.Errorf("PTINSTALL_REPOSITORY must be owner/repository, got %q", repository)
	}
	apiBase := strings.TrimRight(strings.TrimSpace(os.Getenv("PTINSTALL_GITHUB_API")), "/")
	if apiBase == "" {
		apiBase = defaultAPIBase
	}
	if _, err := url.ParseRequestURI(apiBase); err != nil {
		return nil, fmt.Errorf("invalid PTINSTALL_GITHUB_API: %w", err)
	}
	return &Client{
		APIBase:    apiBase,
		Owner:      owner,
		Repository: name,
		Token:      strings.TrimSpace(os.Getenv("GITHUB_TOKEN")),
		HTTPClient: &http.Client{Timeout: 30 * time.Second},
	}, nil
}

func (c *Client) Resolve(ctx context.Context, version string) (Release, error) {
	version = strings.TrimSpace(version)
	var endpoint string
	if version == "" || version == "latest" {
		endpoint = fmt.Sprintf("%s/repos/%s/%s/releases/latest", c.APIBase, url.PathEscape(c.Owner), url.PathEscape(c.Repository))
	} else {
		endpoint = fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", c.APIBase, url.PathEscape(c.Owner), url.PathEscape(c.Repository), url.PathEscape(version))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return Release{}, err
	}
	c.setHeaders(req)
	res, err := c.httpClient().Do(req)
	if err != nil {
		return Release{}, fmt.Errorf("resolve Plumtree release: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
		return Release{}, fmt.Errorf("resolve Plumtree release: GitHub returned %s%s", res.Status, responseDetail(message))
	}

	var release Release
	dec := json.NewDecoder(io.LimitReader(res.Body, maxMetadata))
	if err := dec.Decode(&release); err != nil {
		return Release{}, fmt.Errorf("decode Plumtree release: %w", err)
	}
	if release.TagName == "" {
		return Release{}, errors.New("release metadata has no tag_name")
	}
	return release, nil
}

func (c *Client) download(ctx context.Context, asset Asset, maxBytes int64) (io.ReadCloser, error) {
	if asset.BrowserDownloadURL == "" {
		return nil, fmt.Errorf("release asset %q has no download URL", asset.Name)
	}
	if asset.Size > maxBytes {
		return nil, fmt.Errorf("release asset %q is too large (%d bytes)", asset.Name, asset.Size)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, asset.BrowserDownloadURL, nil)
	if err != nil {
		return nil, err
	}
	c.setHeaders(req)
	res, err := c.httpClient().Do(req)
	if err != nil {
		return nil, fmt.Errorf("download %s: %w", asset.Name, err)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		defer res.Body.Close()
		message, _ := io.ReadAll(io.LimitReader(res.Body, 8<<10))
		return nil, fmt.Errorf("download %s: server returned %s%s", asset.Name, res.Status, responseDetail(message))
	}
	return res.Body, nil
}

func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ptinstall")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
}

func (c *Client) httpClient() *http.Client {
	if c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: 30 * time.Second}
}

func responseDetail(message []byte) string {
	text := strings.TrimSpace(string(message))
	if text == "" {
		return ""
	}
	if len(text) > 300 {
		text = text[:300] + "…"
	}
	return ": " + text
}
