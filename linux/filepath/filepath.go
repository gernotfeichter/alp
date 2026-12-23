package filepath

import (
	"fmt"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
)

// CreateFileWithPath is kept for callers that only need a simple write.
// Security-sensitive callers must use SecureCreateFileWithPath.
func CreateFileWithPath(filePath string, fileContent string, mode os.FileMode) error {
	dirPath := filepath.Dir(filePath)

	// Create all missing folders
	err := os.MkdirAll(dirPath, os.ModePerm)
	if err != nil {
		return fmt.Errorf("failed to create folders: %v", err)
	}

	// Create the file with the desired content
	err = os.WriteFile(filePath, []byte(fileContent), mode)
	if err != nil {
		return fmt.Errorf("failed to create file: %v", err)
	}

	return nil
}

// LookupIDs resolves an owner/group name pair to numeric ids.
func LookupIDs(owner string, group string) (int, int, error) {
	u, err := user.Lookup(owner)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to resolve owner %q: %v", owner, err)
	}
	uid, err := strconv.Atoi(u.Uid)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid uid for owner %q: %v", owner, err)
	}

	g, err := user.LookupGroup(group)
	if err != nil {
		return 0, 0, fmt.Errorf("failed to resolve group %q: %v", group, err)
	}
	gid, err := strconv.Atoi(g.Gid)
	if err != nil {
		return 0, 0, fmt.Errorf("invalid gid for group %q: %v", group, err)
	}

	return uid, gid, nil
}

// SecureCreateFileWithPath atomically creates or replaces filePath with the
// given content, mode and ownership. It never follows a symlink at the target
// path and always fixes the parent directory to root-managed,
// group-traversable permissions (0750).
func SecureCreateFileWithPath(filePath string, fileContent string, mode os.FileMode, uid int, gid int) error {
	absPath, err := filepath.Abs(filePath)
	if err != nil {
		return fmt.Errorf("failed to resolve absolute path: %v", err)
	}
	dirPath := filepath.Dir(absPath)

	if err := secureDirectory(dirPath, uid, gid); err != nil {
		return err
	}

	if info, err := os.Lstat(absPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing to write through symlink %s", absPath)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("refusing non-regular target %s", absPath)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("failed to inspect target %s: %v", absPath, err)
	}

	tmp, err := os.CreateTemp(dirPath, ".alp.yaml-*")
	if err != nil {
		return fmt.Errorf("failed to create temporary file: %v", err)
	}
	tmpPath := tmp.Name()
	removeTemp := true
	defer func() {
		if removeTemp {
			_ = os.Remove(tmpPath)
		}
	}()

	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to set mode on temporary file: %v", err)
	}
	if err := chownIfNeeded(tmpPath, uid, gid); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to set ownership on temporary file: %v", err)
	}
	if _, err := io.WriteString(tmp, fileContent); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to write temporary file: %v", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("failed to sync temporary file: %v", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("failed to close temporary file: %v", err)
	}
	if err := os.Rename(tmpPath, absPath); err != nil {
		return fmt.Errorf("failed to replace %s atomically: %v", absPath, err)
	}
	removeTemp = false

	dir, err := os.Open(dirPath)
	if err == nil {
		_ = dir.Sync()
		_ = dir.Close()
	}

	return nil
}

func secureDirectory(dirPath string, uid int, gid int) error {
	info, err := os.Lstat(dirPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("failed to inspect directory %s: %v", dirPath, err)
		}
		if err := os.MkdirAll(dirPath, 0750); err != nil {
			return fmt.Errorf("failed to create directory %s: %v", dirPath, err)
		}
		info, err = os.Lstat(dirPath)
		if err != nil {
			return fmt.Errorf("failed to inspect created directory %s: %v", dirPath, err)
		}
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return fmt.Errorf("refusing unsafe directory %s", dirPath)
	}
	if err := chownIfNeeded(dirPath, uid, gid); err != nil {
		return fmt.Errorf("failed to set ownership on directory %s: %v", dirPath, err)
	}
	if err := os.Chmod(dirPath, 0750); err != nil {
		return fmt.Errorf("failed to set mode on directory %s: %v", dirPath, err)
	}
	return nil
}

func chownIfNeeded(path string, uid int, gid int) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return os.Chown(path, uid, gid)
	}
	if int(stat.Uid) == uid && int(stat.Gid) == gid {
		return nil
	}
	return os.Chown(path, uid, gid)
}