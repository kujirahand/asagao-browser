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
	"sort"
	"time"
)

const maxIDBFile = 32 << 20

// errIDBChangedElsewhere reports that the on-disk database no longer
// matches the revision a connection loaded. commitIDB returns it so a
// stale connection can never silently overwrite a newer commit;
// commitIDBWithMerge turns it into a reload, merge and retry for
// ordinary transaction commits.
var errIDBChangedElsewhere = errors.New("IndexedDB changed in another connection; reopen the database and retry")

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
		return errIDBChangedElsewhere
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

// commitIDBWithMerge commits a transaction's working state the way a
// real browser does: another connection committing first is not an
// error (Issue #836). When commitIDB reports errIDBChangedElsewhere,
// the latest on-disk state is reloaded, this transaction's per-store
// delta (relative to the snapshots taken when it started) is merged on
// top of it with mergeIDBStoreDelta, stores outside the transaction's
// scope are adopted from the reloaded state, and the commit is
// retried, at most three attempts in total.
//
// Two invariants keep the retry safe. First, db itself is never
// mutated until a commit succeeds: every retry merges the transaction's
// original delta onto the freshly reloaded state in a throwaway
// candidate, so a change another connection made can never be mistaken
// for this transaction's own delta on a later attempt, and a failed
// commit leaves the caller's state untouched. Second, only readwrite
// transactions merge. A versionchange transaction changes the schema,
// and real browsers serialize upgrades against other connections
// instead of merging them; if the base moved under an upgrade, the
// strict check's error stands and the upgrade fails, as it did before
// this change, rather than mixing schema changes onto a moved base.
//
// The strict revision check in commitIDB itself also stays: it is what
// keeps a stale snapshot from silently overwriting newer data, and
// paths that have no delta to merge (deleteDatabase) still use it
// directly. The merge is refused, keeping the original error, when the
// database was deleted by the other connection, when its version no
// longer matches this transaction's, or when a scoped store or its
// start snapshot is missing from the reloaded state.
func commitIDBWithMerge(dir string, db *idbDatabaseData, snapshots map[string]idbStoreSnapshot, scope map[string]bool, mode string) error {
	for attempt := 0; ; attempt++ {
		err := commitIDB(dir, db, false)
		if !errors.Is(err, errIDBChangedElsewhere) {
			return err
		}
		if attempt >= 2 || mode != "readwrite" {
			return err
		}
		// Another connection is actively committing; give it a
		// moment before reloading so the retry does not spin
		// through its attempts inside the same burst.
		time.Sleep(time.Duration(attempt+1) * 10 * time.Millisecond)
		latest, loadErr := loadIDB(idbFile(dir, db.name))
		if loadErr != nil {
			return loadErr
		}
		if latest == nil || latest.version != db.version {
			return err
		}
		candidate := *db
		stores := make(map[string]*idbStoreData, len(latest.stores))
		for name, store := range latest.stores {
			if !scope[name] {
				stores[name] = store
			}
		}
		for name := range scope {
			work := db.stores[name]
			cur := latest.stores[name]
			base, ok := snapshots[name]
			if work == nil || cur == nil || !ok {
				return err
			}
			merged, mergeErr := mergeIDBStoreDelta(base, work, cur)
			if mergeErr != nil {
				return mergeErr
			}
			stores[name] = merged
		}
		order := make([]string, 0, len(stores))
		for name := range stores {
			order = append(order, name)
		}
		sort.Strings(order)
		candidate.stores = stores
		candidate.storeOrder = order
		candidate.revision = latest.revision
		if err := commitIDB(dir, &candidate, false); err != nil {
			if errors.Is(err, errIDBChangedElsewhere) && attempt < 2 {
				continue
			}
			return err
		}
		*db = candidate
		return nil
	}
}
