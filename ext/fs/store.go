// Package fs adapts document file and standard stream operations.
package fs

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"ofam.dev/o-mmd/subsystems/values"
)

type Store struct {
	stdin  io.Reader
	stdout io.Writer
}

func New(stdin io.Reader, stdout io.Writer) Store {
	return Store{stdin: stdin, stdout: stdout}
}

func Standard() Store { return New(os.Stdin, os.Stdout) }

// Canonical resolves a file that exists. Resolve symlinks before cleaning so
// path components following a symlink are interpreted by the filesystem.
func (Store) Canonical(location values.Location) (values.Location, error) {
	path, err := absolutePath(location)
	if err != nil {
		return values.Location{}, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return values.Location{}, err
	}
	return fileLocation(resolved), nil
}

// Destination resolves a write target even when the file or parent is new.
func (Store) Destination(location values.Location) (values.Location, error) {
	path, err := absolutePath(location)
	if err != nil {
		return values.Location{}, err
	}
	resolved, err := resolveDestination(path)
	if err != nil {
		return values.Location{}, err
	}
	return fileLocation(resolved), nil
}

func absolutePath(location values.Location) (string, error) {
	if location.Key() == "" {
		return "", errors.New("file path is required")
	}
	name := joinPath(location.Origin(), location.Key())
	if filepath.IsAbs(name) {
		return name, nil
	}
	working, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return joinPath(working, name), nil
}

func fileLocation(path string) values.Location {
	return values.NewLocation("file", path, filepath.Dir(path))
}

func joinPath(parent, path string) string {
	if filepath.IsAbs(path) || parent == "" {
		return path
	}
	return strings.TrimRight(parent, string(filepath.Separator)) + string(filepath.Separator) + path
}

func resolveDestination(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil || !errors.Is(err, os.ErrNotExist) {
		return resolved, err
	}
	dir, name := filepath.Split(strings.TrimRight(path, string(filepath.Separator)))
	if name == "" {
		return "", err
	}
	if target, linkErr := os.Readlink(path); linkErr == nil {
		return resolveDestination(joinPath(dir, target))
	}
	parent, err := resolveDestination(dir)
	if err != nil {
		return "", err
	}
	return filepath.Join(parent, name), nil
}

func (s Store) Read(location values.Location) ([]byte, error) {
	switch location.Kind() {
	case "file":
		return os.ReadFile(location.Key())
	case "stdin":
		if s.stdin == nil {
			return nil, errors.New("documents stdin is unavailable")
		}
		return io.ReadAll(s.stdin)
	default:
		return nil, fmt.Errorf("unsupported document input %q", location.Kind())
	}
}

func (s Store) Write(location values.Location, content []byte) error {
	switch location.Kind() {
	case "file":
		return writeFile(location.Key(), content)
	case "stdout":
		if s.stdout == nil {
			return errors.New("documents stdout is unavailable")
		}
		return writeAll(s.stdout, content)
	default:
		return fmt.Errorf("unsupported document destination %q", location.Kind())
	}
}

func writeAll(writer io.Writer, content []byte) error {
	count, err := writer.Write(content)
	if err == nil && count != len(content) {
		return io.ErrShortWrite
	}
	return err
}

func writeFile(path string, content []byte) error {
	mode, exists, err := outputMode(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	creationMode := os.FileMode(0o644)
	if exists {
		creationMode = 0o600
	}
	temp, err := os.CreateTemp(dir, ".o-mmd-save-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := temp.Chmod(creationMode); err != nil {
		return err
	}
	if err := writeAll(temp, content); err != nil {
		return err
	}
	return commitFile(temp, path, mode, exists)
}

func outputMode(path string) (os.FileMode, bool, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	if !info.Mode().IsRegular() {
		return 0, false, fmt.Errorf("%q is not a regular file", path)
	}
	return info.Mode().Perm(), true, nil
}

func commitFile(temp *os.File, destination string, mode os.FileMode, preserveMode bool) error {
	if preserveMode {
		if err := temp.Chmod(mode); err != nil {
			return err
		}
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return os.Rename(temp.Name(), destination)
}

func (Store) Stat(location values.Location) (int64, error) {
	info, err := os.Lstat(location.Key())
	if err != nil {
		return 0, err
	}
	if !info.Mode().IsRegular() {
		return 0, fmt.Errorf("%q is not a regular file", location.Key())
	}
	return info.Size(), nil
}
