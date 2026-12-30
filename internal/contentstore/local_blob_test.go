package contentstore

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/content"
)

func TestLocalBlobStoreRoundTrip(t *testing.T) {
	local, err := storage.NewLocal(t.TempDir(), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	blobs, err := NewLocalBlobStore(local)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	data := []byte("content asset bytes")
	storedKey, err := blobs.Put(ctx, "assets/demo/aa/checksum", data)
	if err != nil {
		t.Fatalf("Put: %v", err)
	}
	if storedKey == "" {
		t.Fatal("Put must return the content-addressed object key")
	}
	got, err := blobs.Get(ctx, storedKey)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("Get = %q, want %q", got, data)
	}
	if _, err := blobs.Get(ctx, "aa/missing"); !errors.Is(err, content.ErrNotFound) {
		t.Fatalf("missing blob must wrap ErrNotFound, got %v", err)
	}
}
