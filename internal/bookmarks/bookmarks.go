package bookmarks

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Entry struct {
	Title   string    `json:"title"`
	URL     string    `json:"url"`
	AddedAt time.Time `json:"addedAt"`
}

type Store struct {
	mu      sync.Mutex
	path    string
	entries []Entry
}

func DefaultPath() (string, error) {
	if path := os.Getenv("ASAGAO_BOOKMARKS_FILE"); path != "" {
		return path, nil
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "asagao-browser", "bookmarks.json"), nil
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	if path == "" {
		return s, nil
	}

	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, &s.entries); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) List() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()

	return append([]Entry(nil), s.entries...)
}

func (s *Store) Contains(url string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.index(url) >= 0
}

func (s *Store) Add(title, url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if url == "" {
		return false, errors.New("bookmark URL is empty")
	}
	if s.index(url) >= 0 {
		return false, nil
	}
	if title == "" {
		title = url
	}

	s.entries = append(s.entries, Entry{
		Title:   title,
		URL:     url,
		AddedAt: time.Now(),
	})
	if err := s.save(); err != nil {
		s.entries = s.entries[:len(s.entries)-1]
		return false, err
	}
	return true, nil
}

func (s *Store) Remove(url string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	index := s.index(url)
	if index < 0 {
		return false, nil
	}

	old := append([]Entry(nil), s.entries...)
	s.entries = append(s.entries[:index], s.entries[index+1:]...)
	if err := s.save(); err != nil {
		s.entries = old
		return false, err
	}
	return true, nil
}

func (s *Store) Update(url, title string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if title == "" {
		return false, errors.New("bookmark title is empty")
	}

	index := s.index(url)
	if index < 0 {
		return false, nil
	}

	oldTitle := s.entries[index].Title
	s.entries[index].Title = title
	if err := s.save(); err != nil {
		s.entries[index].Title = oldTitle
		return false, err
	}
	return true, nil
}

// Edit changes the URL and/or title of the entry stored under oldURL,
// preserving its position in the list and its AddedAt timestamp. An
// empty title keeps the existing one. It reports an error when the
// new URL is empty or already used by another entry.
func (s *Store) Edit(oldURL, newURL, title string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if newURL == "" {
		return false, errors.New("bookmark URL is empty")
	}

	index := s.index(oldURL)
	if index < 0 {
		return false, nil
	}

	if newURL != oldURL && s.index(newURL) >= 0 {
		return false, errors.New("bookmark URL already exists")
	}

	oldEntry := s.entries[index]
	s.entries[index].URL = newURL
	if title != "" {
		s.entries[index].Title = title
	}
	if err := s.save(); err != nil {
		s.entries[index] = oldEntry
		return false, err
	}
	return true, nil
}

func (s *Store) index(url string) int {
	for i, entry := range s.entries {
		if entry.URL == url {
			return i
		}
	}
	return -1
}

func (s *Store) save() error {
	if s.path == "" {
		return nil
	}

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(s.entries, "", "  ")
	if err != nil {
		return err
	}

	file, err := os.CreateTemp(dir, ".bookmarks-*.tmp")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tempPath)
		}
	}()

	if err := file.Chmod(0o600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := os.Rename(tempPath, s.path); err != nil {
		return err
	}

	cleanup = false
	return nil
}
