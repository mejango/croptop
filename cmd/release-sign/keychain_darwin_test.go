//go:build darwin && cgo

package main

import "testing"

// The normal test suite must never attempt to create a release key.
func TestReleaseSeedLength(t *testing.T) {
	for _, size := range []int{0, 32, 63, 65} {
		if err := storeSeeds(make([]byte, size)); err == nil {
			t.Fatalf("accepted %d bytes of release seeds", size)
		}
	}
}
