package installer

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mitchellh/go-homedir"
	"github.com/stretchr/testify/assert"
)

func TestRecordInstalledPackage(t *testing.T) {
	tmpHome := t.TempDir()
	oldHome := homedir.DisableCache
	homedir.DisableCache = true
	t.Setenv("HOME", tmpHome)
	defer func() {
		homedir.DisableCache = oldHome
	}()

	// no record file yet
	tools, err := LoadInstalledPackages()
	assert.NoError(t, err)
	assert.Empty(t, tools)

	// add a new record
	err = RecordInstalledPackage(InstalledPackage{
		Name:     "jcli",
		Org:      "jenkins-zh",
		Repo:     "jenkins-cli",
		Version:  "v1.0.0",
		Binaries: []string{"/usr/local/bin/jcli"},
	})
	assert.NoError(t, err)

	tools, err = LoadInstalledPackages()
	assert.NoError(t, err)
	assert.Len(t, tools, 1)
	assert.Equal(t, "jcli", tools[0].Name)

	// update the existing record
	err = RecordInstalledPackage(InstalledPackage{
		Name:    "jcli",
		Version: "v1.1.0",
	})
	assert.NoError(t, err)

	tool, index := FindInstalledPackage("jcli")
	assert.NotNil(t, tool)
	assert.GreaterOrEqual(t, index, 0)
	assert.Equal(t, "v1.1.0", tool.Version)

	// the record file is in the expected place
	recordPath := filepath.Join(tmpHome, ".config", "hd-installed.yaml")
	info, err := os.Stat(recordPath)
	if assert.NoError(t, err) {
		assert.Equal(t, os.FileMode(0600), info.Mode().Perm())
	}
	tempFiles, err := filepath.Glob(filepath.Join(tmpHome, ".config", ".hd-installed-*.tmp"))
	assert.NoError(t, err)
	assert.Empty(t, tempFiles)

	// remove the record
	removed, err := RemoveInstalledPackage("jcli")
	assert.NoError(t, err)
	assert.NotNil(t, removed)
	assert.Equal(t, "jcli", removed.Name)

	tools, err = LoadInstalledPackages()
	assert.NoError(t, err)
	assert.Empty(t, tools)

	// remove a non-exist record
	_, err = RemoveInstalledPackage("non-exist")
	assert.Error(t, err)
}

func TestSaveInstalledPackagesErrors(t *testing.T) {
	oldHome := homedir.DisableCache
	homedir.DisableCache = true
	t.Cleanup(func() { homedir.DisableCache = oldHome })

	// A file in place of HOME prevents the private config directory from
	// being created.
	blockedHome := filepath.Join(t.TempDir(), "home")
	assert.NoError(t, os.WriteFile(blockedHome, nil, 0600))
	t.Setenv("HOME", blockedHome)
	assert.Error(t, SaveInstalledPackages(nil))

	// A non-writable config directory prevents the temporary record from
	// being created after the directory itself already exists.
	readOnlyHome := t.TempDir()
	readOnlyConfig := filepath.Join(readOnlyHome, ".config")
	assert.NoError(t, os.MkdirAll(readOnlyConfig, 0700))
	assert.NoError(t, os.Chmod(readOnlyConfig, 0500))
	t.Cleanup(func() { _ = os.Chmod(readOnlyConfig, 0700) })
	t.Setenv("HOME", readOnlyHome)
	assert.Error(t, SaveInstalledPackages(nil))

	// A directory at the record path makes the final atomic replacement fail.
	validHome := t.TempDir()
	t.Setenv("HOME", validHome)
	recordPath := filepath.Join(validHome, ".config", "hd-installed.yaml")
	assert.NoError(t, os.MkdirAll(filepath.Dir(recordPath), 0700))
	assert.NoError(t, os.Mkdir(recordPath, 0700))
	assert.Error(t, SaveInstalledPackages(nil))
	tempFiles, err := filepath.Glob(filepath.Join(validHome, ".config", ".hd-installed-*.tmp"))
	assert.NoError(t, err)
	assert.Empty(t, tempFiles)
}
