package releasestore

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"

	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/delivery/release"
)

// LocalBundleStore 复用 EasyAdmin 内容寻址本地存储保存不可变 Release Bundle。
type LocalBundleStore struct {
	local *storage.Local
}

// NewLocalBundleStore 包装 EasyAdmin storage.Local。
func NewLocalBundleStore(local *storage.Local) (*LocalBundleStore, error) {
	if local == nil {
		return nil, fmt.Errorf("releasestore: EasyAdmin storage is required")
	}
	return &LocalBundleStore{local: local}, nil
}

// SaveBundle 写入 Bundle 并校验内容寻址摘要与期望摘要一致。
func (s *LocalBundleStore) SaveBundle(ctx context.Context, digest string, bundle []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if hashBytes(bundle) != digest {
		return fmt.Errorf("releasestore: bundle digest mismatch: want %s", digest)
	}
	_, sum, _, err := s.local.Put(bytes.NewReader(bundle))
	if err != nil {
		return err
	}
	if sum != digest {
		return fmt.Errorf("releasestore: stored bundle digest %s does not match %s", sum, digest)
	}
	return nil
}

// LoadBundle 按内容寻址摘要读取 Bundle。
func (s *LocalBundleStore) LoadBundle(ctx context.Context, digest string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if len(digest) != 64 {
		return nil, fmt.Errorf("%w: %s", ErrBundleNotFound, digest)
	}
	reader, err := s.local.Open(digest[:2] + "/" + digest)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %v", ErrBundleNotFound, digest, err)
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	return data, nil
}

var _ release.BundleStore = (*LocalBundleStore)(nil)

func hashBytes(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
