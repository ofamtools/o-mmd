package fs

import (
	"os"
	"path/filepath"

	"ofam.dev/o-mmd/subsystems/values"
)

// Stage gives a file-producing adapter a private output with the expected basename.
type Stage struct {
	directory    string
	destination  string
	path         string
	mode         os.FileMode
	preserveMode bool
}

func (Store) Stage(location values.Location) (Stage, error) {
	return createStage(location.Key())
}

func createStage(destination string) (Stage, error) {
	mode, exists, err := outputMode(destination)
	if err != nil {
		return Stage{}, err
	}
	parent := filepath.Dir(destination)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Stage{}, err
	}
	directory, err := os.MkdirTemp(parent, ".o-mmd-export-*")
	if err != nil {
		return Stage{}, err
	}
	return Stage{directory: directory, destination: destination, path: filepath.Join(directory, filepath.Base(destination)), mode: mode, preserveMode: exists}, nil
}

func (s Stage) Location() values.Location { return fileLocation(s.path) }

func (s Stage) Commit() error {
	file, err := os.Open(s.path)
	if err != nil {
		return err
	}
	defer file.Close()
	return commitFile(file, s.destination, s.mode, s.preserveMode)
}

func (s Stage) Close() error { return os.RemoveAll(s.directory) }
