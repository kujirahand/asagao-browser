//go:build asagao_js

package scripting

import (
	"bytes"
	"crypto/sha256"
	"encoding/gob"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const maxIDBFile = 32 << 20

// Keep a versioned, private representation of the structured clone values.
type diskIDBRecord struct{ Key, Value any }
type diskIDBIndex struct {
	Name                         string
	KeyPath                      []string
	Compound, Unique, MultiEntry bool
}
type diskIDBStore struct {
	Name                             string
	KeyPath                          []string
	Compound, HasPath, AutoIncrement bool
	KeyGen                           int64
	Records                          []diskIDBRecord
	Indexes                          []diskIDBIndex
}
type diskIDB struct {
	Name    string
	Version int64
	Stores  []diskIDBStore
}

func init() {
	gob.Register([]any{})
	gob.Register(map[string]any{})
	gob.Register(time.Time{})
}

func (s *jswaniSession) idbDirectory() string {
	path := s.store.LocalPath()
	origin := corsSerializedOrigin(s.pageURL)
	if !idbDiskSupported || path == "" || origin == "null" {
		return ""
	}
	return filepath.Join(path+".indexeddb-v1", fmt.Sprintf("%x", sha256.Sum256([]byte(origin))))
}

func idbFile(dir, name string) string {
	return filepath.Join(dir, fmt.Sprintf("%x.idb", sha256.Sum256([]byte(name))))
}

func readIDBFile(path string) ([]byte, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxIDBFile+1))
	if len(data) > maxIDBFile {
		return nil, errors.New("IndexedDB file exceeds the size limit")
	}
	if err == nil && len(data) == 0 {
		return nil, errors.New("IndexedDB file is empty")
	}
	return data, err
}

func loadIDB(path string) (*idbDatabaseData, error) {
	data, err := readIDBFile(path)
	if err != nil || data == nil {
		return nil, err
	}
	var file diskIDB
	if err := gob.NewDecoder(bytes.NewReader(data)).Decode(&file); err != nil {
		return nil, err
	}
	if file.Version < 1 || filepath.Base(path) != filepath.Base(idbFile("", file.Name)) {
		return nil, errors.New("invalid IndexedDB metadata")
	}
	db := &idbDatabaseData{name: file.Name, version: file.Version,
		stores: make(map[string]*idbStoreData), revision: sha256.Sum256(data)}
	for _, store := range file.Stores {
		st := &idbStoreData{name: store.Name, keyPath: store.KeyPath, isCompound: store.Compound,
			hasKeyPath: store.HasPath, autoIncrement: store.AutoIncrement, keyGen: store.KeyGen,
			indexes: make(map[string]*idbIndexData)}
		for _, r := range store.Records {
			st.records = append(st.records, idbRecord{key: r.Key, val: r.Value})
		}
		for _, ix := range store.Indexes {
			st.indexes[ix.Name] = &idbIndexData{name: ix.Name, keyPath: ix.KeyPath,
				isCompound: ix.Compound, unique: ix.Unique, multiEntry: ix.MultiEntry}
			st.indexOrder = append(st.indexOrder, ix.Name)
		}
		db.stores[st.name] = st
		db.storeOrder = append(db.storeOrder, st.name)
	}
	return db, nil
}

// commitIDB compares the disk snapshot under a profile file lock, so an old
// connection cannot overwrite a write made by another browser session.
func commitIDB(dir string, db *idbDatabaseData, remove bool) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	path := idbFile(dir, db.name)
	lock, err := lockIDBFile(path + ".lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	before, err := readIDBFile(path)
	if err != nil {
		return err
	}
	var revision [32]byte
	if before != nil {
		revision = sha256.Sum256(before)
	}
	if revision != db.revision {
		return errors.New("IndexedDB changed in another connection; reopen the database and retry")
	}
	if remove {
		if before == nil {
			return nil
		}
		return os.Remove(path)
	}
	file := diskIDB{Name: db.name, Version: db.version}
	for _, name := range db.storeOrder {
		st := db.stores[name]
		store := diskIDBStore{Name: name, KeyPath: st.keyPath, Compound: st.isCompound,
			HasPath: st.hasKeyPath, AutoIncrement: st.autoIncrement, KeyGen: st.keyGen}
		for _, r := range st.records {
			store.Records = append(store.Records, diskIDBRecord{Key: r.key, Value: r.val})
		}
		for _, name := range st.indexOrder {
			ix := st.indexes[name]
			store.Indexes = append(store.Indexes, diskIDBIndex{Name: name, KeyPath: ix.keyPath,
				Compound: ix.isCompound, Unique: ix.unique, MultiEntry: ix.multiEntry})
		}
		file.Stores = append(file.Stores, store)
	}
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(file); err != nil {
		return err
	}
	data := buffer.Bytes()
	if len(data) > maxIDBFile {
		return errors.New("IndexedDB file exceeds the size limit")
	}
	temp, err := os.CreateTemp(dir, ".indexeddb-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(data)
	if writeErr == nil {
		writeErr = temp.Sync()
	}
	closeErr := temp.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(temp.Name(), path); err != nil {
		return err
	}
	db.revision = sha256.Sum256(data)
	return nil
}
