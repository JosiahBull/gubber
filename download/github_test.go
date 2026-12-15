package download

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/go-github/v93/github"
)

func newTestGitHubClient(t *testing.T, serverURL string) *github.Client {
	t.Helper()
	baseURL := serverURL + "/"
	client, err := github.NewClient(github.WithURLs(&baseURL, nil))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestNewGitHubAPI(t *testing.T) {
	token := "test-token"
	ctx := context.Background()
	api, err := NewGitHubAPI(ctx, &token)
	if err != nil {
		t.Fatal(err)
	}
	if api == nil {
		t.Fatal("NewGitHubAPI returned nil")
	}
	if api.client == nil {
		t.Fatal("client is nil")
	}
}

func TestGetOrgs_Empty(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/user/orgs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]*github.Organization{})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := newTestGitHubClient(t, server.URL)

	api := &GitHubAPI{ctx: context.Background(), client: client}
	orgs, err := api.GetOrgs()
	if err != nil {
		t.Fatalf("GetOrgs() error: %v", err)
	}
	if len(orgs) != 0 {
		t.Errorf("expected 0 orgs, got %d", len(orgs))
	}
}

func TestGetRepos_SinglePage(t *testing.T) {
	name := "test-repo"
	fullName := "user/test-repo"

	mux := http.NewServeMux()
	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]*github.Repository{
			{Name: &name, FullName: &fullName},
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := newTestGitHubClient(t, server.URL)

	api := &GitHubAPI{ctx: context.Background(), client: client}
	repos, err := api.GetRepos()
	if err != nil {
		t.Fatalf("GetRepos() error: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(repos))
	}
	if repos[0].GetFullName() != "user/test-repo" {
		t.Errorf("repo name = %q, want %q", repos[0].GetFullName(), "user/test-repo")
	}
}

func TestGetOrgRepos_SinglePage(t *testing.T) {
	orgLogin := "myorg"
	repoName := "org-repo"
	repoFullName := "myorg/org-repo"

	mux := http.NewServeMux()
	mux.HandleFunc("/orgs/myorg/repos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]*github.Repository{
			{Name: &repoName, FullName: &repoFullName},
		})
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	client := newTestGitHubClient(t, server.URL)

	api := &GitHubAPI{ctx: context.Background(), client: client}
	org := &github.Organization{Login: &orgLogin}

	repos, err := api.GetOrgRepos(org)
	if err != nil {
		t.Fatalf("GetOrgRepos() error: %v", err)
	}
	if len(repos) != 1 {
		t.Fatalf("expected 1 repo, got %d", len(repos))
	}
	if repos[0].GetFullName() != "myorg/org-repo" {
		t.Errorf("repo = %q, want %q", repos[0].GetFullName(), "myorg/org-repo")
	}
}

func TestGetOrgs_Paginated(t *testing.T) {
	login1 := "org1"
	login2 := "org2"
	login3 := "org3"

	mux := http.NewServeMux()
	var server *httptest.Server

	mux.HandleFunc("/user/orgs", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/orgs?page=2>; rel="next"`, server.URL))
			_ = json.NewEncoder(w).Encode([]*github.Organization{
				{Login: &login1},
				{Login: &login2},
			})
		case "2":
			_ = json.NewEncoder(w).Encode([]*github.Organization{
				{Login: &login3},
			})
		}
	})

	server = httptest.NewServer(mux)
	defer server.Close()

	client := newTestGitHubClient(t, server.URL)

	api := &GitHubAPI{ctx: context.Background(), client: client}
	orgs, err := api.GetOrgs()
	if err != nil {
		t.Fatalf("GetOrgs() error: %v", err)
	}
	if len(orgs) != 3 {
		t.Fatalf("expected 3 orgs, got %d", len(orgs))
	}
	if orgs[0].GetLogin() != "org1" {
		t.Errorf("orgs[0] login = %q, want %q", orgs[0].GetLogin(), "org1")
	}
	if orgs[1].GetLogin() != "org2" {
		t.Errorf("orgs[1] login = %q, want %q", orgs[1].GetLogin(), "org2")
	}
	if orgs[2].GetLogin() != "org3" {
		t.Errorf("orgs[2] login = %q, want %q", orgs[2].GetLogin(), "org3")
	}
}

func TestGetRepos_Paginated(t *testing.T) {
	name1 := "repo1"
	fullName1 := "user/repo1"
	name2 := "repo2"
	fullName2 := "user/repo2"
	name3 := "repo3"
	fullName3 := "user/repo3"

	mux := http.NewServeMux()
	var server *httptest.Server

	mux.HandleFunc("/user/repos", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		page := r.URL.Query().Get("page")
		switch page {
		case "", "1":
			w.Header().Set("Link", fmt.Sprintf(`<%s/user/repos?page=2>; rel="next"`, server.URL))
			_ = json.NewEncoder(w).Encode([]*github.Repository{
				{Name: &name1, FullName: &fullName1},
				{Name: &name2, FullName: &fullName2},
			})
		case "2":
			_ = json.NewEncoder(w).Encode([]*github.Repository{
				{Name: &name3, FullName: &fullName3},
			})
		}
	})

	server = httptest.NewServer(mux)
	defer server.Close()

	client := newTestGitHubClient(t, server.URL)

	api := &GitHubAPI{ctx: context.Background(), client: client}
	repos, err := api.GetRepos()
	if err != nil {
		t.Fatalf("GetRepos() error: %v", err)
	}
	if len(repos) != 3 {
		t.Fatalf("expected 3 repos, got %d", len(repos))
	}
	if repos[0].GetFullName() != "user/repo1" {
		t.Errorf("repos[0] = %q, want %q", repos[0].GetFullName(), "user/repo1")
	}
	if repos[1].GetFullName() != "user/repo2" {
		t.Errorf("repos[1] = %q, want %q", repos[1].GetFullName(), "user/repo2")
	}
	if repos[2].GetFullName() != "user/repo3" {
		t.Errorf("repos[2] = %q, want %q", repos[2].GetFullName(), "user/repo3")
	}
}
