package main

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
)

// Runner produces one pattern's comparison output.
type Runner interface {
	Compare(id string) ([]byte, error)
}

// Store reads and writes each pattern's committed results file.
type Store interface {
	Read(id string) ([]byte, error)
	Write(id string, data []byte) error
}

// update runs the comparison of every id and writes its results file. In check mode it writes
// nothing and returns the ids whose committed file is missing or differs.
func update(ids []string, r Runner, s Store, check bool) ([]string, error) {
	var stale []string
	for _, id := range ids {
		got, err := r.Compare(id)
		if err != nil {
			return stale, fmt.Errorf("%s: %w", id, err)
		}
		have, readErr := s.Read(id)
		if readErr == nil && bytes.Equal(have, got) {
			continue
		}
		stale = append(stale, id)
		if check {
			continue
		}
		if err := s.Write(id, got); err != nil {
			return stale, fmt.Errorf("%s: %w", id, err)
		}
	}
	return stale, nil
}

// choose returns the requested ids, or every known id when none are requested.
func choose(known, requested []string) ([]string, error) {
	if len(requested) == 0 {
		if len(known) == 0 {
			return nil, errors.New("no pattern has a compare.go")
		}
		return known, nil
	}
	for _, id := range requested {
		if !slices.Contains(known, id) {
			return nil, fmt.Errorf("%s has no compare.go", id)
		}
	}
	return requested, nil
}

// orphans lists the ids that have a results file but no compare.go.
func orphans(withCompare, withResults []string) []string {
	var out []string
	for _, id := range withResults {
		if !slices.Contains(withCompare, id) {
			out = append(out, id)
		}
	}
	return out
}
