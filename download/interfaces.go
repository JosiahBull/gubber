package download

import "github.com/google/go-github/v93/github"

// RepoDownloader abstracts downloading repos from a remote source.
type RepoDownloader interface {
	DownloadRepo(repo *github.Repository, location *string) error
}
