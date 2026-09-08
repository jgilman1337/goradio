package station

import (
	"io/fs"
	"path/filepath"
)

// WalkRecursive walks the filesystem recursively and returns a list of compatible audio files.
func WalkRecursive(root string) ([]string, error) {
	return walkRecursive(root, make([]string, 0))
}

// walkRecursive walks the filesystem recursively and returns a list of compatible audio files. This is a helper function for WalkRecursive.
func walkRecursive(root string, matches []string) ([]string, error) {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		// If there is an error, return it.
		if err != nil {
			return err
		}

		// If the entry is a directory, skip it.
		if entry.IsDir() {
			return nil
		}

		// If the entry is a file, check to see if it is a compatible audio file.
		if IsValidExtension(filepath.Ext(path)) {
			matches = append(matches, path)
		}

		// Return nil to continue walking the filesystem.
		return nil
	})

	// Return the matches and any error.
	return matches, err
}
