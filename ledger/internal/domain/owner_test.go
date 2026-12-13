package domain

import "testing"

func TestOwner(t *testing.T) {
	base := t.Context()
	first := WithOwner(base, 1)
	second := WithOwner(base, 2)
	if Owner(base) != 0 || Owner(first) != 1 || Owner(second) != 2 {
		t.Fatal("owner leaked between requests")
	}
}
