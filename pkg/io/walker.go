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
		if err != nil {
			return err
		}

		// WalkDir already descends; only files are candidates for match.
		if entry.IsDir() {
			return nil
		}

		if match(path) {
			matches = append(matches, path)
		}

		return nil
	})

	return matches, err
}
