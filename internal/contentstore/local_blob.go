package contentstore

import (
	"bytes"
	"context"
	"fmt"
	"io"

	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/content"
)

// LocalBlobStore 复用 EasyAdmin 的本地内容寻址对象存储作为素材 Blob 端口。
type LocalBlobStore struct {
	local *storage.Local
}

// NewLocalBlobStore 包装 EasyAdmin storage.Local。
func NewLocalBlobStore(local *storage.Local) (*LocalBlobStore, error) {
	if local == nil {
		return nil, fmt.Errorf("contentstore: EasyAdmin storage is required")
	}
	return &LocalBlobStore{local: local}, nil
}

// Put 写入素材对象并返回内容寻址后的实际对象 Key。
func (s *LocalBlobStore) Put(ctx context.Context, key string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	_ = key
	storedKey, _, _, err := s.local.Put(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	return storedKey, nil
}

// Get 按对象 Key 读取素材对象。
func (s *LocalBlobStore) Get(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reader, err := s.local.Open(key)
	if err != nil {
		return nil, fmt.Errorf("%w: blob %s: %v", content.ErrNotFound, key, err)
	}
	defer func() { _ = reader.Close() }()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	return data, nil
}

var _ content.BlobStore = (*LocalBlobStore)(nil)
