package main

import (
	"context"
	"fmt"
	"slices"
	"time"

	gh "github.com/google/go-github/v93/github"
	"github.com/josiahbull/gubber/config"
	"github.com/josiahbull/gubber/download"
	"github.com/josiahbull/gubber/state"
)

func main() {
	config, db, err := config.NewConfig()
	if err != nil {
		fmt.Printf("failed to load config due to error %v\n", err)
		panic(err)
	}

	defer func() { _ = db.Close() }()

	ctx := context.Background()

	github, err := download.NewGitHubAPI(ctx, &config.Token)
	if err != nil {
		panic(err)
	}
	downloader := download.NewDownloader(ctx, &config.Token)

	for {
		runBackupCycle(config, github, downloader)
		if err := state.RefreshBackups(db, config.Location); err != nil {
			fmt.Printf("Failed to update the SQLite backup inventory: %v\n", err)
		}
		fmt.Printf("Sleeping for %d seconds\n", config.Interval)
		time.Sleep(time.Duration(config.Interval) * time.Second)
	}
}

func runBackupCycle(config *config.Config, github *download.GitHubAPI, downloader *download.Downloader) {
	fmt.Println("Loading all repositories")

	orgs, err := github.GetOrgs()
	if err != nil {
		fmt.Printf("failed to get orgs due to error %v\n", err)
		return
	}

	repos, err := github.GetRepos()
	if err != nil {
		fmt.Printf("failed to get repos due to error %v\n", err)
		return
	}

	// load all the repos from the orgs
	for _, org := range orgs {
		fmt.Printf("Loading repos for org %s\n", org.GetLogin())
		orgRepos, err := github.GetOrgRepos(org)
		if err != nil {
			fmt.Printf("failed to get org repos due to error %v for org %s\n", err, org.GetLogin())
			continue
		}

		// avoid duplicates by only adding repos that are not already in the list
		for _, orgRepo := range orgRepos {
			found := false
			for _, repo := range repos {
				if repo.GetFullName() == orgRepo.GetFullName() {
					found = true
					break
				}
			}
			if !found {
				repos = append(repos, orgRepo)
			}
		}
	}

	fmt.Printf("Found %d repositories\n", len(repos))

	repos = slices.DeleteFunc(repos, func(repo *gh.Repository) bool {
		return !config.AllowsRepo(repo.GetFullName())
	})
	fmt.Printf("Checking remote Git refs for %d selected repositories\n", len(repos))
	repos = downloader.ChangedRepos(config.Location, repos)

	// download all the repos that we have not downloaded yet
	if len(repos) == 0 {
		fmt.Println("No repos to download")
		return
	}

	fmt.Printf("Backing up %d repositories\n", len(repos))
	if err := downloader.BackupRepos(repos, config.Location, config.TempLocation); err != nil {
		fmt.Printf("Backup cycle completed with errors:\n%v\n", err)
		return
	}

	fmt.Println("Done")
}
