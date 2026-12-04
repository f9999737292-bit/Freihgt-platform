package httpredirect

import "testing"

func TestPinnedHeadersIncludeWriteGrant(t *testing.T) {
	found := false
	for _, h := range pinnedHeaders {
		if h == "X-Bintrans-Write-Grant" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("J-005: X-Bintrans-Write-Grant must be in httpredirect pinnedHeaders")
	}
}
