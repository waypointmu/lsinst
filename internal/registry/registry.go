package registry

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/waypointmu/lsinst/internal/record"
)

type Store struct {
	Base string
}

func New(base string) (*Store, error) {
	if base == "" || !filepath.IsAbs(base) {
		return nil, fmt.Errorf("registry: state base must be absolute: %q", base)
	}
	return &Store{Base: filepath.Clean(base)}, nil
}

func (s *Store) RecordPath(app string) (string, error) {
	return record.RecordPath(s.Base, app)
}

func (s *Store) Save(r record.Record) error {
	path, err := s.RecordPath(r.App)
	if err != nil {
		return err
	}
	return record.Save(path, r)
}

func (s *Store) Load(app string) (record.Record, error) {
	path, err := s.RecordPath(app)
	if err != nil {
		return record.Record{}, err
	}
	return record.Load(path)
}

func (s *Store) Delete(app string) error {
	path, err := s.RecordPath(app)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

func (s *Store) List() ([]record.Record, error) {
	pattern := filepath.Join(s.Base, "lsinst", "records", "*.json")
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	out := make([]record.Record, 0, len(paths))
	for _, path := range paths {
		r, err := record.Load(path)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].App < out[j].App })
	return out, nil
}

func (s *Store) BackupPath(name string) (string, error) {
	dir := filepath.Join(s.Base, "lsinst", "backups")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	return filepath.Join(dir, name), nil
}
