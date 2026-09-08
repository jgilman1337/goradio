package io

import (
	"io/fs"
	"path/filepath"
)

// WalkRecursive walks the filesystem recursively and returns paths for which
// match returns true.
func WalkRecursive(root string, match func(path string) bool) ([]string, error) {
	return walkRecursive(root, match, make([]string, 0))
}

// walkRecursive is the recursive implementation for WalkRecursive.
func walkRecursive(root string, match func(path string) bool, matches []string) ([]string, error) {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		// If there is an error, return it.
		if err != nil {
			return err
		}

		// If the entry is a directory, skip it.
		if entry.IsDir() {
			return nil
		}

		// If the entry is a matching file, add it to the results.
		if match(path) {
			matches = append(matches, path)
		}

		// Return nil to continue walking the filesystem.
		return nil
	})

	// Return the matches and any error.
	return matches, err
}
