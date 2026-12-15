package download

import (
	"context"
	"fmt"
	"time"

	"github.com/google/go-github/github"
	"golang.org/x/oauth2"
)

type GitHubAPI struct {
	ctx    context.Context
	client *github.Client
}

func NewGitHubAPI(ctx context.Context, token *string) *GitHubAPI {
	// login to github
	ts := oauth2.StaticTokenSource(
		&oauth2.Token{AccessToken: *token},
	)
	tc := oauth2.NewClient(ctx, ts)
	client := github.NewClient(tc)

	return &GitHubAPI{
		ctx:    ctx,
		client: client,
	}
}

// GetOrgs returns a list of organizations that the user can access
func (g *GitHubAPI) GetOrgs() ([]*github.Organization, error) {
	var orgs = make([]*github.Organization, 0)
	var opts = github.ListOptions{
		PerPage: 100,
	}
	for {
		new_orgs, resp, err := g.client.Organizations.List(g.ctx, "", &opts)
		if err != nil {
			return nil, fmt.Errorf("failed to get orgs: %w", err)
		}

		if resp.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Reset.Time))
		}

		orgs = append(orgs, new_orgs...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return orgs, nil
}

// GetRepos returns a list of repositories that the user can access, excluding orgs
func (g *GitHubAPI) GetRepos() ([]*github.Repository, error) {
	var opts = github.RepositoryListOptions{
		Type: "all",
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}
	repos := make([]*github.Repository, 0)
	for {
		new_repos, resp, err := g.client.Repositories.List(g.ctx, "", &opts)
		if err != nil {
			return nil, fmt.Errorf("failed to get repos: %w", err)
		}

		if resp.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Reset.Time))
		}

		repos = append(repos, new_repos...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return repos, nil
}

// GetOrgRepos returns a list of repositories that the user can access from the provided org
func (g *GitHubAPI) GetOrgRepos(org *github.Organization) ([]*github.Repository, error) {
	opts := github.RepositoryListByOrgOptions{
		Type: "all",
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}
	repos := make([]*github.Repository, 0)
	for {
		new_repos, resp, err := g.client.Repositories.ListByOrg(g.ctx, org.GetLogin(), &opts)
		if err != nil {
			return nil, fmt.Errorf("failed to get repos for org: %w", err)
		}

		if resp.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Reset.Time))
		}

		repos = append(repos, new_repos...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return repos, nil
}
