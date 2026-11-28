package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// Statuses an application can be in.
var Statuses = []string{"Applied", "Interviewing", "Offer", "Rejected", "Ghosted", "Withdrawn"}

type Job struct {
	ID          int       `json:"id"`
	Company     string    `json:"company"`
	Title       string    `json:"title"`
	URL         string    `json:"url"`
	DateApplied time.Time `json:"date_applied"`
	Status      string    `json:"status"`
	Notes       string    `json:"notes"`
	// ResumeFile is the name of the stored file inside the resumes directory.
	ResumeFile string `json:"resume_file,omitempty"`
	// ResumeName is the original filename the user uploaded.
	ResumeName string `json:"resume_name,omitempty"`
	// Interviews are scheduled interviews, sorted by time.
	Interviews []Interview `json:"interviews,omitempty"`
	CreatedAt  time.Time   `json:"created_at"`
	UpdatedAt  time.Time   `json:"updated_at"`
}

type Interview struct {
	At       time.Time `json:"at"`
	Round    string    `json:"round,omitempty"`    // e.g. "Phone screen", "Onsite"
	Location string    `json:"location,omitempty"` // address or meeting link
}

// NextInterview returns the first interview at or after now, if any.
func (j Job) NextInterview() *Interview {
	now := time.Now()
	for i := range j.Interviews {
		if !j.Interviews[i].At.Before(now) {
			return &j.Interviews[i]
		}
	}
	return nil
}

var ErrNotFound = errors.New("job not found")

// Store keeps jobs in memory and persists them to a JSON file.
type Store struct {
	mu     sync.RWMutex
	path   string
	nextID int
	jobs   map[int]*Job
}

type storeFile struct {
	NextID int    `json:"next_id"`
	Jobs   []*Job `json:"jobs"`
}

func OpenStore(path string) (*Store, error) {
	s := &Store{path: path, nextID: 1, jobs: map[int]*Job{}}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	var f storeFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, err
	}
	for _, j := range f.Jobs {
		s.jobs[j.ID] = j
		if j.ID >= s.nextID {
			s.nextID = j.ID + 1
		}
	}
	if f.NextID > s.nextID {
		s.nextID = f.NextID
	}
	return s, nil
}

// save writes the store atomically. Caller must hold the write lock.
func (s *Store) save() error {
	f := storeFile{NextID: s.nextID, Jobs: s.sortedLocked()}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

// sortedLocked returns jobs newest-applied first. Caller must hold a lock.
func (s *Store) sortedLocked() []*Job {
	out := make([]*Job, 0, len(s.jobs))
	for _, j := range s.jobs {
		out = append(out, j)
	}
	sort.Slice(out, func(a, b int) bool {
		if !out[a].DateApplied.Equal(out[b].DateApplied) {
			return out[a].DateApplied.After(out[b].DateApplied)
		}
		return out[a].ID > out[b].ID
	})
	return out
}

func (s *Store) List() []Job {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sorted := s.sortedLocked()
	out := make([]Job, len(sorted))
	for i, j := range sorted {
		out[i] = *j
	}
	return out
}

func (s *Store) Get(id int) (Job, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	return *j, nil
}

// Create assigns an ID to j, stores it and returns the stored copy.
func (s *Store) Create(j Job) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	j.ID = s.nextID
	j.CreatedAt, j.UpdatedAt = now, now
	s.nextID++
	s.jobs[j.ID] = &j
	if err := s.save(); err != nil {
		delete(s.jobs, j.ID)
		return Job{}, err
	}
	return j, nil
}

func (s *Store) Update(j Job) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, ok := s.jobs[j.ID]
	if !ok {
		return ErrNotFound
	}
	j.CreatedAt = old.CreatedAt
	j.UpdatedAt = time.Now()
	s.jobs[j.ID] = &j
	if err := s.save(); err != nil {
		s.jobs[j.ID] = old
		return err
	}
	return nil
}

func (s *Store) Delete(id int) (Job, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.jobs[id]
	if !ok {
		return Job{}, ErrNotFound
	}
	delete(s.jobs, id)
	if err := s.save(); err != nil {
		s.jobs[id] = j
		return Job{}, err
	}
	return *j, nil
}
