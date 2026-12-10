package serverless

import (
	"context"
	"os"
	"testing"
)

// Every function of an instance builds on one pool, so bot web, which
// serves them all from one process, stays within the database's
// connections.
func TestSharedStoreIsOnePool(t *testing.T) {
	url := os.Getenv("TEST_DB_POSTGRES_URL")
	if url == "" {
		t.Skip("TEST_DB_POSTGRES_URL is not set")
	}
	ctx := context.Background()
	first, err := sharedStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sharedStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatal("two functions opened two pools; want one shared pool")
	}
}
