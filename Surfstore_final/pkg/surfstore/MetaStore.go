package surfstore

import (
	context "context"
	"sync"

	emptypb "google.golang.org/protobuf/types/known/emptypb"
)

// address of meta store and block store

type MetaStore struct {
	FileMetaMap map[string]*FileMetaData
	RWMutex     sync.RWMutex
	//BlockStoreAddr string
	BlockStoreAddrs    []string
	ConsistentHashRing *ConsistentHashRing
	UnimplementedMetaStoreServer
}

func (m *MetaStore) GetFileInfoMap(ctx context.Context, _ *emptypb.Empty) (*FileInfoMap, error) {
	m.RWMutex.RLock()
	defer m.RWMutex.RUnlock()
	// Return a copy: the original may change while the reply is being sent
	fileInfoMap := make(map[string]*FileMetaData, len(m.FileMetaMap))
	for name, fileMetaData := range m.FileMetaMap {
		fileInfoMap[name] = fileMetaData
	}
	return &FileInfoMap{FileInfoMap: fileInfoMap}, nil
}

// UpdateFile stores a newer version of a file. It answers with version -1 if the
// stored version is already as new, which means that another client was faster.
func (m *MetaStore) UpdateFile(ctx context.Context, fileMetaData *FileMetaData) (*Version, error) {
	m.RWMutex.Lock()
	defer m.RWMutex.Unlock()
	current, exists := m.FileMetaMap[fileMetaData.Filename]
	if exists && fileMetaData.Version <= current.Version {
		return &Version{Version: -1}, nil
	}
	m.FileMetaMap[fileMetaData.Filename] = fileMetaData
	return &Version{Version: fileMetaData.Version}, nil
}

// Given a list of block hashes,
// find out which block server they belong to.
// Returns a mapping from block server address to block hashes.
func (m *MetaStore) GetBlockStoreMap(ctx context.Context, blockHashesIn *BlockHashes) (*BlockStoreMap, error) {
	// BlockStoreMap map[string]*BlockHashes
	blockStoreMap := make(map[string]*BlockHashes)
	for _, blockHash := range blockHashesIn.Hashes {
		blockStoreAddr := m.ConsistentHashRing.GetResponsibleServer(blockHash)
		if _, exists := blockStoreMap[blockStoreAddr]; !exists {
			blockStoreMap[blockStoreAddr] = &BlockHashes{Hashes: []string{}}
		}
		blockStoreMap[blockStoreAddr].Hashes = append(blockStoreMap[blockStoreAddr].Hashes, blockHash)
	}
	return &BlockStoreMap{BlockStoreMap: blockStoreMap}, nil
}

func (m *MetaStore) GetBlockStoreAddrs(ctx context.Context, _ *emptypb.Empty) (*BlockStoreAddrs, error) {
	//message BlockStoreAddrs {
	//	repeated string blockStoreAddrs = 1;
	//}
	return &BlockStoreAddrs{BlockStoreAddrs: m.BlockStoreAddrs}, nil
}

// This line guarantees all method for MetaStore are implemented
var _ MetaStoreInterface = new(MetaStore)

// func NewMetaStore(blockStoreAddr string) *MetaStore {
func NewMetaStore(blockStoreAddrs []string) *MetaStore {
	return &MetaStore{
		FileMetaMap: map[string]*FileMetaData{},
		//BlockStoreAddr: blockStoreAddr,
		BlockStoreAddrs:    blockStoreAddrs,
		ConsistentHashRing: NewConsistentHashRing(blockStoreAddrs),
	}
}
