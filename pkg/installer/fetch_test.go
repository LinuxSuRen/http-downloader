package installer

import (
	"bytes"
	"context"
	"os"
	"os/user"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/stretchr/testify/assert"
)

func TestGetConfigDir(t *testing.T) {
	u, err := user.Current()
	assert.Nil(t, err)

	var fetcher Fetcher
	fetcher = &DefaultFetcher{}
	dir, err := fetcher.GetConfigDir()
	assert.Nil(t, err)
	assert.Equal(t, filepath.Join(u.HomeDir, ".config", "hd-home"), dir)
	fetcher.SetContext(context.TODO())

	// test the fake fetcher
	fetcher = &FakeFetcher{ConfigDir: "fake"}
	dir, err = fetcher.GetConfigDir()
	assert.Nil(t, err)
	assert.Equal(t, "fake", dir)
	err = fetcher.FetchLatestRepo("", "", nil)
	assert.Nil(t, err)
	fetcher.SetContext(context.TODO())

	dir, err = fetcher.GetHomeDir()
	assert.Equal(t, "", dir)
	assert.Nil(t, err)
}

func TestPrintLastUpdateIgnoresMissingObjectAtShallowBoundary(t *testing.T) {
	sourceDir := filepath.Join(t.TempDir(), "source")
	repo, err := git.PlainInit(sourceDir, false)
	assert.NoError(t, err)
	worktree, err := repo.Worktree()
	assert.NoError(t, err)

	writeCommit := func(message, contents string) {
		file := filepath.Join(sourceDir, "config.yaml")
		assert.NoError(t, os.WriteFile(file, []byte(contents), 0644))
		_, err = worktree.Add("config.yaml")
		assert.NoError(t, err)
		_, err = worktree.Commit(message, &git.CommitOptions{
			Author: &object.Signature{
				Name:  "Test",
				Email: "test@example.com",
				When:  time.Now(),
			},
		})
		assert.NoError(t, err)
	}

	writeCommit("first commit", "first")
	writeCommit("Auto commit by bot, ci skip", "second")

	cloneDir := filepath.Join(t.TempDir(), "clone")
	shallow, err := git.PlainClone(cloneDir, false, &git.CloneOptions{
		URL:           sourceDir,
		SingleBranch:  true,
		ReferenceName: plumbing.NewBranchReferenceName("master"),
		Depth:         1,
	})
	assert.NoError(t, err)

	progress := &bytes.Buffer{}
	assert.NotPanics(t, func() {
		printLastUpdate(shallow, progress)
	})
	assert.Empty(t, progress.String())
}

func TestPrintLastUpdateReportsMeaningfulCommit(t *testing.T) {
	sourceDir := filepath.Join(t.TempDir(), "source")
	repo, err := git.PlainInit(sourceDir, false)
	assert.NoError(t, err)
	worktree, err := repo.Worktree()
	assert.NoError(t, err)

	file := filepath.Join(sourceDir, "config.yaml")
	assert.NoError(t, os.WriteFile(file, []byte("initial"), 0644))
	_, err = worktree.Add("config.yaml")
	assert.NoError(t, err)
	_, err = worktree.Commit("initial config", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com", When: time.Now()},
	})
	assert.NoError(t, err)

	assert.NoError(t, os.WriteFile(file, []byte("updated"), 0644))
	_, err = worktree.Add("config.yaml")
	assert.NoError(t, err)
	_, err = worktree.Commit("update config", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com", When: time.Now()},
	})
	assert.NoError(t, err)

	progress := &bytes.Buffer{}
	printLastUpdate(repo, progress)
	assert.Contains(t, progress.String(), "update config")
}

func TestPrintLastUpdateIgnoresRepositoryWithoutHead(t *testing.T) {
	repo, err := git.PlainInit(filepath.Join(t.TempDir(), "empty"), false)
	assert.NoError(t, err)

	assert.NotPanics(t, func() {
		printLastUpdate(repo, &bytes.Buffer{})
	})
}
