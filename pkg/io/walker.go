package io

import (
	"errors"
	"io/fs"
	"os"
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
		// Unreadable files and directories are skipped so one 600-mode
		// album folder cannot abort the whole library scan.
		if err != nil {
			if isWalkPermission(err) {
				if entry != nil && entry.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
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

// isWalkPermission reports errors from a path the process cannot stat or open.
func isWalkPermission(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, fs.ErrPermission)
}
