package discoverystore

import (
	"fmt"
	"io"

	"github.com/iotames/easyadmin/infra/storage"
	"github.com/iotames/sitecreator/lib/discovery"
)

// LocalObjectStore 将 EasyAdmin 的内容寻址本地存储适配为 discovery.ObjectStore。
type LocalObjectStore struct {
	local *storage.Local
}

func NewLocalObjectStore(local *storage.Local) (*LocalObjectStore, error) {
	if local == nil {
		return nil, fmt.Errorf("discoverystore: EasyAdmin storage is required")
	}
	return &LocalObjectStore{local: local}, nil
}

var _ discovery.ObjectStore = (*LocalObjectStore)(nil)

func (s *LocalObjectStore) Put(reader io.Reader) (string, string, int64, error) {
	return s.local.Put(reader)
}

func (s *LocalObjectStore) Open(objectKey string) (io.ReadCloser, error) {
	return s.local.Open(objectKey)
}

func (s *LocalObjectStore) Delete(objectKey string) error {
	return s.local.Delete(objectKey)
}

func (s *LocalObjectStore) Exists(objectKey string) bool {
	return s.local.Exists(objectKey)
}
