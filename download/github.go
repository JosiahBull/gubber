package download

import (
	"context"
	"fmt"
	"time"

	"github.com/google/go-github/v93/github"
)

type GitHubAPI struct {
	ctx    context.Context
	client *github.Client
}

func NewGitHubAPI(ctx context.Context, token *string) (*GitHubAPI, error) {
	client, err := github.NewClient(github.WithAuthToken(*token))
	if err != nil {
		return nil, fmt.Errorf("create GitHub API client: %w", err)
	}
	return &GitHubAPI{ctx: ctx, client: client}, nil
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

		if resp.Rate.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Rate.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Rate.Reset.Time))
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
	var opts = github.RepositoryListByAuthenticatedUserOptions{
		Type: "all",
		ListOptions: github.ListOptions{
			PerPage: 100,
		},
	}
	repos := make([]*github.Repository, 0)
	for {
		new_repos, resp, err := g.client.Repositories.ListByAuthenticatedUser(g.ctx, &opts)
		if err != nil {
			return nil, fmt.Errorf("failed to get repos: %w", err)
		}

		if resp.Rate.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Rate.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Rate.Reset.Time))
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

		if resp.Rate.Remaining < 500 {
			fmt.Printf("Rate limit reached, sleeping for %v seconds\n", time.Until(resp.Rate.Reset.Time).Seconds())

			time.Sleep(time.Until(resp.Rate.Reset.Time))
		}

		repos = append(repos, new_repos...)
		if resp.NextPage == 0 {
			break
		}
		opts.Page = resp.NextPage
	}
	return repos, nil
}
