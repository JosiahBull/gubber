package download

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/google/go-github/v93/github"
)

type Downloader struct {
	ctx          context.Context
	token        string
	cloneBaseURL string
}

func NewDownloader(ctx context.Context, token *string) *Downloader {
	return &Downloader{
		ctx:          ctx,
		token:        *token,
		cloneBaseURL: "https://%s@github.com/%s.git",
	}
}

func validateRepo(repo *github.Repository) error {
	owner, name := repo.GetOwner().GetLogin(), repo.GetName()
	for _, part := range []string{owner, name} {
		if part == "" || part == "." || part == ".." || strings.ContainsAny(part, "/\\;|&") {
			return fmt.Errorf("invalid repository name %q", repo.GetFullName())
		}
	}
	if repo.GetFullName() != owner+"/"+name {
		return fmt.Errorf("invalid repository name %q", repo.GetFullName())
	}
	return nil
}

func (d *Downloader) cloneURL(repo *github.Repository) string {
	return fmt.Sprintf(d.cloneBaseURL, d.token, repo.GetFullName())
}

func (d *Downloader) gitCommand(args ...string) *exec.Cmd {
	cmd := exec.CommandContext(d.ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	return cmd
}

func (d *Downloader) gitError(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		output := strings.TrimSpace(string(exit.Stderr))
		if d.token != "" {
			output = strings.ReplaceAll(output, d.token, "[redacted]")
		}
		return fmt.Errorf("%w: %s", err, output)
	}
	return err
}

// DownloadRepo will download a repo from github, saving it in the preconfigured location, under org/repo-name
func (d *Downloader) DownloadRepo(repo *github.Repository, location *string) error {
	if err := validateRepo(repo); err != nil {
		return err
	}

	// create the org folder if it doesn't exist
	fmt.Println("Creating folder:", *location+"/"+repo.GetFullName())
	org_folder := *location + "/" + repo.GetOwner().GetLogin()

	err := os.MkdirAll(org_folder, 0755)
	if err != nil {
		return fmt.Errorf("failed to create org folder due to error %w", err)
	}

	// download the repo
	fmt.Println("Downloading:", repo.GetFullName())

	// if output file exists, delete it
	if Exists(org_folder + "/" + repo.GetName() + ".git") {
		err := os.RemoveAll(org_folder + "/" + repo.GetName() + ".git")
		if err != nil {
			return fmt.Errorf("failed to remove existing repo folder due to error %w", err)
		}
	}

	cmd := d.gitCommand("clone", "--mirror", "--", d.cloneURL(repo), org_folder+"/"+repo.GetName()+".git")
	if _, err := cmd.Output(); err != nil {
		return fmt.Errorf("failed to download repo: %w", d.gitError(err))
	}

	fmt.Println("Bundling:", repo.GetFullName())
	cmd = d.gitCommand("bundle", "create", repo.GetName()+".bundle", "--all")
	cmd.Dir = org_folder + "/" + repo.GetName() + ".git"
	if _, err := cmd.Output(); err != nil {
		return fmt.Errorf("failed to bundle repo: %w", d.gitError(err))
	}

	// move the bundle to the download location
	fmt.Println("Moving:", repo.GetFullName())
	err = os.Rename(org_folder+"/"+repo.GetName()+".git/"+repo.GetName()+".bundle", org_folder+"/"+repo.GetName()+".bundle")
	if err != nil {
		return fmt.Errorf("failed to move bundle to download location due to error %w", err)
	}

	// delete the .git repo
	fmt.Println("Cleaning:", repo.GetFullName())
	err = os.RemoveAll(org_folder + "/" + repo.GetName() + ".git")
	if err != nil {
		return fmt.Errorf("failed to clean repo due to error %w", err)
	}

	return nil
}

func (d *Downloader) MigrateRepos(repos []*github.Repository, location *string, backups int, tempLocation *string) error {
	return MigrateReposWithDownloader(d, repos, location, backups, tempLocation)
}

func MigrateReposWithDownloader(dl RepoDownloader, repos []*github.Repository, location *string, backups int, tempLocation *string) error {
	if len(repos) == 0 {
		return nil
	}
	if backups < 1 {
		return errors.New("backup limit must be at least 1")
	}
	if err := os.MkdirAll(*location, 0755); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(*location, ".gubber.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return fmt.Errorf("lock backup directory: %w", err)
	}

	stage, err := os.MkdirTemp(*tempLocation, "gubber-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stage) }()

	var failures []error
	rotated := false
	current := filepath.Join(*location, "T-0")
	for _, repo := range repos {
		if err := dl.DownloadRepo(repo, &stage); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", repo.GetFullName(), err))
			continue
		}
		if !rotated {
			if err := rotateHistory(*location, backups); err != nil {
				return errors.Join(append(failures, fmt.Errorf("rotate backup history: %w", err))...)
			}
			rotated = true
		}

		relative := filepath.Join(repo.GetOwner().GetLogin(), repo.GetName()+".bundle")
		bundle := filepath.Join(current, relative)
		if backups > 1 {
			_, err := os.Stat(bundle)
			if err == nil {
				err = publishBundle(bundle, filepath.Join(*location, "T-1", relative))
			} else if errors.Is(err, os.ErrNotExist) {
				err = nil
			}
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: archive previous bundle: %w", repo.GetFullName(), err))
				continue
			}
		}
		if err := publishBundle(filepath.Join(stage, relative), bundle); err != nil {
			failures = append(failures, fmt.Errorf("%s: publish bundle: %w", repo.GetFullName(), err))
		}
	}
	return errors.Join(failures...)
}

func rotateHistory(location string, backups int) error {
	generation := func(index int) string {
		return filepath.Join(location, "T-"+strconv.Itoa(index))
	}

	// Retire the cutoff left by a previous rotation and the oldest retained
	// generation. Recover a sole surviving bundle before removing either.
	for _, index := range []int{backups, backups - 1} {
		if index == 0 {
			continue
		}
		expired := generation(index)
		err := filepath.WalkDir(expired, func(path string, entry os.DirEntry, err error) error {
			if path == expired && errors.Is(err, os.ErrNotExist) {
				return nil
			}
			if err != nil || entry.IsDir() || filepath.Ext(path) != ".bundle" {
				return err
			}
			relative, err := filepath.Rel(expired, path)
			if err != nil {
				return err
			}
			for i := 0; i < index; i++ {
				info, err := os.Stat(filepath.Join(generation(i), relative))
				if err == nil && info.Mode().IsRegular() {
					return nil
				}
				if err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
			}
			return publishBundle(path, filepath.Join(generation(0), relative))
		})
		if err != nil {
			return err
		}
		if err := os.RemoveAll(expired); err != nil {
			return err
		}
	}

	for i := backups - 2; i >= 1; i-- {
		if err := os.Rename(generation(i), generation(i+1)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Keep partial copies out of the backup path, including across filesystems.
func publishBundle(source, destination string) error {
	input, err := os.Open(source)
	if err != nil {
		return err
	}
	defer func() { _ = input.Close() }()
	info, err := input.Stat()
	if err != nil {
		return err
	}

	owner := filepath.Dir(destination)
	if err := os.MkdirAll(owner, 0755); err != nil {
		return err
	}
	output, err := os.CreateTemp(owner, ".gubber-*.part")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(output.Name()) }()
	defer func() { _ = output.Close() }()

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
	if err := os.Rename(output.Name(), destination); err != nil {
		return err
	}

	generation := filepath.Dir(owner)
	for _, path := range []string{owner, generation, filepath.Dir(generation)} {
		dir, err := os.Open(path)
		if err != nil {
			return err
		}
		err = errors.Join(dir.Sync(), dir.Close())
		if err != nil {
			return err
		}
	}
	return nil
}

func MoveFolder(sourcePath, destPath string) error {
	// copy the directories
	err := CopyDirectory(sourcePath, destPath)
	if err != nil {
		return fmt.Errorf("failed to copy folder due to error %w", err)
	}

	// remove the source folder
	err = os.RemoveAll(sourcePath)
	if err != nil {
		return fmt.Errorf("failed to remove source folder due to error %w", err)
	}
	return nil
}

func CopyDirectory(scrDir, dest string) error {
	entries, err := os.ReadDir(scrDir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		sourcePath := filepath.Join(scrDir, entry.Name())
		destPath := filepath.Join(dest, entry.Name())

		fileInfo, err := os.Stat(sourcePath)
		if err != nil {
			return err
		}

		stat, ok := fileInfo.Sys().(*syscall.Stat_t)
		if !ok {
			return fmt.Errorf("failed to get raw syscall.Stat_t data for '%s'", sourcePath)
		}

		switch fileInfo.Mode() & os.ModeType {
		case os.ModeDir:
			if err := CreateIfNotExists(destPath, 0755); err != nil {
				return err
			}
			if err := CopyDirectory(sourcePath, destPath); err != nil {
				return err
			}
		case os.ModeSymlink:
			if err := CopySymLink(sourcePath, destPath); err != nil {
				return err
			}
		default:
			if err := Copy(sourcePath, destPath); err != nil {
				return err
			}
		}

		if err := os.Lchown(destPath, int(stat.Uid), int(stat.Gid)); err != nil {
			return err
		}

		fInfo, err := entry.Info()
		if err != nil {
			return err
		}

		isSymlink := fInfo.Mode()&os.ModeSymlink != 0
		if !isSymlink {
			if err := os.Chmod(destPath, fInfo.Mode()); err != nil {
				return err
			}
		}
	}
	return nil
}

func Copy(srcFile, dstFile string) error {
	out, err := os.Create(dstFile)
	if err != nil {
		return err
	}

	defer func() { _ = out.Close() }()

	in, err := os.Open(srcFile)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	_, err = io.Copy(out, in)
	if err != nil {
		return err
	}

	return nil
}

func Exists(filePath string) bool {
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		return false
	}

	return true
}

func CreateIfNotExists(dir string, perm os.FileMode) error {
	if Exists(dir) {
		return nil
	}

	if err := os.MkdirAll(dir, perm); err != nil {
		return fmt.Errorf("failed to create directory: '%s', error: '%s'", dir, err.Error())
	}

	return nil
}

func CopySymLink(source, dest string) error {
	link, err := os.Readlink(source)
	if err != nil {
		return err
	}
	return os.Symlink(link, dest)
}
