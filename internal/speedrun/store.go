package speedrun

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"

	"poe2filter/internal/prices"
)

// Store keeps the book in dataDir/data/speedrun.json. The book holds where
// the reading of the log stopped, so a book saved a little behind is only
// read on from there.
type Store struct {
	path string

	mu     sync.Mutex
	book   *Book
	dirty  bool
	saved  time.Time
	failed error
}

// saveEvery is how often a book that changed is written out at most.
const saveEvery = 20 * time.Second

// NewStore opens the store at dataDir/data/speedrun.json; the file is read
// on first use.
func NewStore(dataDir string) *Store {
	return &Store{path: filepath.Join(dataDir, "data", "speedrun.json")}
}

func (s *Store) load() *Book {
	if s.book == nil {
		b := &Book{}
		if raw, err := os.ReadFile(s.path); err == nil {
			_ = json.Unmarshal(raw, b)
		}
		s.book = b
	}
	return s.book
}

// With runs f on the book under the store's lock; f returns whether it
// changed the book.
func (s *Store) With(f func(*Book) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f(s.load()) {
		s.dirty = true
		s.saveLocked(false)
	}
}

// Read reads on what the log at path added, and tells whether anything was
// read. The book is written out at most every saveEvery.
func (s *Store) Read(path string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	read, err := s.load().Read(path)
	if read {
		s.dirty = true
	}
	s.saveLocked(true)
	return read, err
}

// Flush writes out a book that changed.
func (s *Store) Flush() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saveLocked(false)
	return s.failed
}

func (s *Store) saveLocked(throttle bool) {
	if !s.dirty || throttle && time.Since(s.saved) < saveEvery {
		return
	}
	s.saved = time.Now()
	raw, err := json.Marshal(s.book)
	if err == nil {
		err = os.MkdirAll(filepath.Dir(s.path), 0o755)
	}
	if err == nil {
		err = prices.WriteFileAtomic(s.path, raw)
	}
	s.failed = err
	if err == nil {
		s.dirty = false
	}
}
