package test

import (
	"fmt"
	"os"
	"testing"
)

func TestUserCacheFold(t *testing.T) {
	cacheDir, err := os.UserCacheDir()
	if err != nil {
		// Handle error
	}
	fmt.Println("User cache directory:", cacheDir)
}
