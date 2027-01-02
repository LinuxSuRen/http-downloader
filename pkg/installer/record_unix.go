//go:build !windows

package installer

import "os"

func replaceInstalledRecord(tempPath, path string) error {
	return os.Rename(tempPath, path)
}
