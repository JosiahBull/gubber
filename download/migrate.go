package download

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/google/go-github/github"
)

func (d *Downloader) MigrateRepos(repos []*github.Repository, location string, limit int, tempLocation string) error {
	return MigrateReposWithDownloader(d, repos, location, limit, tempLocation)
}

func MigrateReposWithDownloader(dl RepoDownloader, repos []*github.Repository, location string, limit int, tempLocation string) error {
	if len(repos) == 0 {
		return nil
	}
	if limit < 1 {
		return errors.New("backup limit must be at least 1")
	}
	if err := os.MkdirAll(location, 0755); err != nil {
		return err
	}

	// Serialize writers sharing a backup root. The OS releases the lock if a
	// writer exits early. Keep the same lock file across runs.
	lock, err := os.OpenFile(filepath.Join(location, ".gubber.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock backup root: %w", err)
	}

	stage, err := os.MkdirTemp(tempLocation, "gubber-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)

	var failures []error
	rotated := false
	for _, repo := range repos {
		if err := validateRepo(repo); err != nil {
			failures = append(failures, err)
			continue
		}
		if err := dl.DownloadRepo(repo, &stage); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", repo.GetFullName(), err))
			continue
		}

		relative := filepath.Join(repo.GetOwner().GetLogin(), repo.GetName()+".bundle")
		current := filepath.Join(generation(location, 0), relative)
		err := replaceBundle(filepath.Join(stage, relative), current, func() error {
			if !rotated {
				if err := rotateHistory(location, limit); err != nil {
					return fmt.Errorf("rotate backup history: %w", err)
				}
				rotated = true
			}
			if limit == 1 {
				return nil
			}
			previous := filepath.Join(generation(location, 1), relative)
			return archiveBundle(current, previous)
		})
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", repo.GetFullName(), err))
		}
	}

	return errors.Join(failures...)
}

func generation(root string, index int) string {
	return filepath.Join(root, fmt.Sprintf("T-%d", index))
}

func rotateHistory(root string, limit int) error {
	// A cutoff directory can remain after a prior interrupted rotation.
	if err := expireHistory(root, limit); err != nil {
		return err
	}
	for i := limit - 1; i >= 1; i-- {
		err := os.Rename(generation(root, i), generation(root, i+1))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if err := expireHistory(root, limit); err != nil {
		return err
	}
	return syncDirectory(root)
}

// Never expire the only surviving copy of a bundle. A partial rotation by
// an older version of Gubber may have left the newest copy outside T-0.
func expireHistory(root string, limit int) error {
	expired := generation(root, limit)
	if _, err := os.Stat(expired); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	err := filepath.WalkDir(expired, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".bundle" {
			return err
		}
		relative, err := filepath.Rel(expired, path)
		if err != nil {
			return err
		}
		current := filepath.Join(generation(root, 0), relative)
		if _, err := os.Stat(current); err == nil {
			return nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}

		for i := 1; i <= limit; i++ {
			source := filepath.Join(generation(root, i), relative)
			if _, err := os.Stat(source); err == nil {
				return archiveBundle(source, current)
			} else if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
		return fmt.Errorf("no surviving copy of %s", relative)
	})
	if err != nil {
		return err
	}
	return os.RemoveAll(expired)
}

func archiveBundle(source, destination string) error {
	if _, err := os.Stat(source); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	if err := os.Link(source, destination); err == nil {
		return syncBundleDirectories(destination)
	}
	return replaceBundle(source, destination, nil)
}

// A partial copy stays under a temporary name on the destination filesystem.
// Only a complete, synced copy can replace the current bundle.
func replaceBundle(source, destination string, beforeRename func() error) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("bundle is not a regular file: %s", source)
	}

	dir := filepath.Dir(destination)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}

	output, err := os.CreateTemp(dir, ".gubber-*.part")
	if err != nil {
		return err
	}
	defer output.Close()
	defer os.Remove(output.Name())

	if _, err := io.Copy(output, input); err != nil {
		return err
	}
	if err := output.Chmod(info.Mode().Perm()); err != nil {
		return err
	}
	if err := output.Sync(); err != nil {
		return err
	}
	if err := output.Close(); err != nil {
		return err
	}
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			return err
		}
	}
	if err := os.Rename(output.Name(), destination); err != nil {
		return err
	}
	return syncBundleDirectories(destination)
}

func syncBundleDirectories(bundle string) error {
	owner := filepath.Dir(bundle)
	generation := filepath.Dir(owner)
	for _, dir := range []string{owner, generation, filepath.Dir(generation)} {
		if err := syncDirectory(dir); err != nil {
			return err
		}
	}
	return nil
}

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}
