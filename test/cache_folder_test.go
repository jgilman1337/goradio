package test

import (
	"fmt"
	"os"
	"testing"
)

// TestUserCacheFold prints the current user's cache directory.
func TestUserCacheFold(t *testing.T) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		// os.UserCacheDir failed; still print whatever path we got.
	}
	fmt.Println("User cache directory:", cacheDir)
}
