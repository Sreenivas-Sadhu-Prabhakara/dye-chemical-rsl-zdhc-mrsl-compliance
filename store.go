package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/dye-chemical-rsl-zdhc-mrsl-compliance/internal/chem"
)

// Store keeps the register in memory and on disk in one plain JSON file.
//
// There is no database and no server. The file sits wherever the operator
// points -data at, so it can live in a folder that is already being backed up.
// Writes go to a temporary file in the same directory and are then renamed over
// the old one, so a crash, a full disk or a closed laptop leaves the previous
// good file intact rather than half of a new one.
//
// Note what the Store does NOT have: there is no update and no delete. The only
// mutation it offers is Append, because the register is append-only all the way
// down to the file.
type Store struct {
	mu       sync.RWMutex
	path     string
	register *chem.Register
}

// OpenStore loads the data file, or starts an empty register if there is not
// one yet. It does not create the file until something is saved, so running the
// tool to look at it leaves nothing behind.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, register: chem.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := chem.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		// A register that will not parse is not an empty register. Refusing to
		// start is the only honest thing to do: starting with a blank one would
		// look exactly like a factory that has not entered anything yet.
		return nil, fmt.Errorf("the data file %s is not valid JSON, so this tool will not start: %w — move it aside and keep it, because it is your register", absolute, err)
	}
	loaded.Normalise()
	s.register = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the operator always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the register under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(r *chem.Register)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.register)
}

// Append validates and chains one entry, then saves. Nothing is written if the
// entry is refused, and the domain validates before it touches the chain, so a
// rejected entry leaves memory untouched too.
func (s *Store) Append(entry chem.Entry) (chem.Entry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	saved, err := s.register.Append(entry)
	if err != nil {
		return chem.Entry{}, err
	}
	if err := s.save(); err != nil {
		// The entry is in memory but not on disk. Say so rather than report a
		// success: the operator needs to know the row they just made may not
		// be there after a restart.
		return chem.Entry{}, fmt.Errorf("entry %d was accepted but could not be saved: %w", saved.Seq, err)
	}
	return saved, nil
}

// SetFactory stores the factory's own details, which are settings rather than
// evidence and so are not part of the chain.
func (s *Store) SetFactory(factory chem.Factory) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.register.Factory = factory
	return s.save()
}

// save writes the data file atomically: a temporary file in the same directory,
// flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.register, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// The register holds a factory's suppliers, its formulations and its test
	// reports. It is readable by its owner and nobody else.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
