//go:build windows

package installer

import "os"

func replaceInstalledRecord(tempPath, path string) error {
	if err := os.Rename(tempPath, path); err == nil {
		return nil
	} else if !os.IsExist(err) {
		return err
	}

	// Windows cannot replace an existing file with Rename. Move the old
	// record aside while the fully written temporary file is ready, then
	// restore it if putting the new record into place fails.
	backupPath := path + ".old"
	_ = os.Remove(backupPath)
	if err := os.Rename(path, backupPath); err != nil {
		return err
	}
	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Rename(backupPath, path)
		return err
	}
	_ = os.Remove(backupPath)
	return nil
}
