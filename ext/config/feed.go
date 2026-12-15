// Package config is the catalog's embedded and filesystem source port.
package config

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"ofam.dev/o-mmd/subsystems/values"
)

const editsDirectory = ".catalog"

// Feed reads source documents and replaces one persisted edit atomically.
type Feed struct {
	root    values.Location
	builtin fs.FS
}

func New(root values.Location, builtin fs.FS) Feed {
	return Feed{root: root, builtin: builtin}
}

// Read returns embedded and directory source documents in stable file order.
func (f Feed) Read() ([]values.Source, error) {
	content, err := readDirectory(f.builtin, "data", "embedded")
	if err != nil {
		return nil, err
	}
	if f.root.Key() == "" {
		return content, nil
	}
	user, err := readDirectory(os.DirFS(f.root.Key()), ".", f.root.Key())
	return append(content, user...), err
}

// ReadEdits returns the edit overlay, which takes precedence over source layers.
func (f Feed) ReadEdits() ([]values.Source, error) {
	if f.root.Key() == "" {
		return nil, nil
	}
	return readDirectory(os.DirFS(f.root.Key()), editsDirectory, f.root.Key())
}

func readDirectory(source fs.FS, directory, base string) ([]values.Source, error) {
	entries, err := fs.ReadDir(source, directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var documents []values.Source
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if entry.IsDir() || (ext != ".json" && ext != ".jsonc") {
			continue
		}
		relative := filepath.Join(directory, entry.Name())
		path := filepath.Join(base, relative)
		data, err := fs.ReadFile(source, filepath.ToSlash(relative))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", path, err)
		}
		location := values.NewLocation("file", path, "")
		documents = append(documents, values.NewSource(location, values.Format{}, data))
	}
	return documents, nil
}

// Write stores one complete edit to a path derived from its typed identity.
func (f Feed) Write(key values.Ref, content []byte) error {
	if f.root.Key() == "" {
		return nil
	}
	dir := filepath.Join(f.root.Key(), editsDirectory)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	hash := sha256.Sum256([]byte(refKey(key)))
	return replace(dir, hex.EncodeToString(hash[:])+".json", content)
}

func refKey(key values.Ref) string {
	path := ""
	for _, segment := range key.Path().Segments() {
		path += fmt.Sprintf("%q", refKey(segment.Ref()))
	}
	return fmt.Sprintf("%q%q%q", key.Kind(), key.ID(), path)
}

func replace(dir, name string, content []byte) error {
	file, err := os.CreateTemp(dir, ".edit-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := writeAndClose(file, content); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, name))
}

func writeAndClose(file *os.File, content []byte) error {
	_, writeErr := file.Write(content)
	if writeErr != nil {
		return errors.Join(writeErr, file.Close())
	}
	return errors.Join(file.Sync(), file.Close())
}
