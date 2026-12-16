package reposerver

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const repositoriesPath = "/repo"

// RepositoryClient defines the operations supported by the Repository Server.
type RepositoryClient interface {
	GetByURL(ctx context.Context, repositoryURL string) (*RemoteRepository, error)
	Create(ctx context.Context, name, repositoryURL, defaultBranch string) (*RemoteRepository, error)
	Delete(ctx context.Context, id int64) error
}

// Client implements RepositoryClient using HTTP.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// NewClient creates a new Repository Server client.
func NewClient(baseURL string) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// GetByURL retrieves a repository by its URL.
// Returns nil, nil when the repository does not exist.
func (c *Client) GetByURL(ctx context.Context, repositoryURL string) (*RemoteRepository, error) {
	endpoint := c.baseURL + repositoriesPath

	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("parse repository endpoint: %w", err)
	}

	query := u.Query()
	query.Set("url", repositoryURL)
	u.RawQuery = query.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create GET request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get repository by URL: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("get repository: unexpected HTTP status %d", resp.StatusCode)
	}

	var repositories []RemoteRepository
	if err := json.NewDecoder(resp.Body).Decode(&repositories); err != nil {
		return nil, fmt.Errorf("decode repositories response: %w", err)
	}

	if len(repositories) == 0 {
		return nil, nil
	}

	if len(repositories) > 1 {
		return nil, fmt.Errorf("multiple repositories found for URL %q", repositoryURL)
	}

	return &repositories[0], nil
}

// Create creates a repository in the Repository Server.
func (c *Client) Create(
	ctx context.Context,
	name string,
	repositoryURL string,
	defaultBranch string,
) (*RemoteRepository, error) {
	endpoint := c.baseURL + repositoriesPath

	payload := CreateRepositoryRequest{
		Name:          name,
		URL:           repositoryURL,
		DefaultBranch: defaultBranch,
		CreatedAt:     time.Now().UTC(),
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal create repository payload: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		endpoint,
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("create POST request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("create repository: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("create repository: unexpected HTTP status %d", resp.StatusCode)
	}

	var repository RemoteRepository
	if err := json.NewDecoder(resp.Body).Decode(&repository); err != nil {
		return nil, fmt.Errorf("decode created repository response: %w", err)
	}

	return &repository, nil
}

// Delete removes a repository by its remote ID.
// A 404 response is considered successful because the desired state is already achieved.
func (c *Client) Delete(ctx context.Context, id int64) error {
	endpoint := fmt.Sprintf("%s%s/%d", c.baseURL, repositoriesPath, id)

	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create DELETE request: %w", err)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("delete repository %d: %w", id, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil
	}

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("delete repository %d: unexpected HTTP status %d", id, resp.StatusCode)
	}

	return nil
}

// Close drains and closes the response body.
func closeResponseBody(body io.ReadCloser) {
	_, _ = io.Copy(io.Discard, body)
	_ = body.Close()
}
