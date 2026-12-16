package reposerver

import "time"

// RemoteRepository represents a repository stored in the Repository Server.
type RemoteRepository struct {
	ID            int64     `json:"id"`
	Name          string    `json:"name"`
	URL           string    `json:"url"`
	DefaultBranch string    `json:"defaultBranch"`
	CreatedAt     time.Time `json:"createdAt"`
}

// CreateRepositoryRequest represents the payload sent to create a repository.
type CreateRepositoryRequest struct {
	Name          string    `json:"name"`
	URL           string    `json:"url"`
	DefaultBranch string    `json:"defaultBranch"`
	CreatedAt     time.Time `json:"createdAt"`
}
