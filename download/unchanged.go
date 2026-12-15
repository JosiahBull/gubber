package download

import (
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/google/go-github/v93/github"
)

// ChangedRepos compares the remote refs with the current bundle's refs. The
// bundle on disk is the backup record, so a missing bundle always needs a clone.
func (d *Downloader) ChangedRepos(location string, repos []*github.Repository) []*github.Repository {
	var changed []*github.Repository
	for _, repo := range repos {
		if err := validateRepo(repo); err != nil {
			fmt.Println("Skipping repository:", err)
			continue
		}

		remote, err := d.gitRefs("ls-remote", "--refs", d.cloneURL(repo))
		if err != nil {
			fmt.Printf("Failed to list remote refs for %s: %v\n", repo.GetFullName(), err)
			continue
		}
		if len(remote) == 0 {
			continue
		}

		bundle := filepath.Join(location, "bundles", repo.GetOwner().GetLogin(), repo.GetName()+".bundle")
		local, err := d.gitRefs("bundle", "list-heads", bundle)
		if err != nil || !maps.Equal(remote, local) {
			changed = append(changed, repo)
		}
	}
	return changed
}

func (d *Downloader) gitRefs(args ...string) (map[string]string, error) {
	output, err := d.gitCommand(args...).Output()
	if err != nil {
		return nil, d.gitError(err)
	}

	refs := make(map[string]string)
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		fields := strings.Fields(line)
		// Bundles can also list HEAD. Compare only refs, as ls-remote --refs does.
		if len(fields) == 2 && strings.HasPrefix(fields[1], "refs/") {
			refs[fields[1]] = fields[0]
		}
	}
	return refs, nil
}
