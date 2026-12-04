package moveverify

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"go.klarlabs.de/tokenops/internal/contexts/coaching/moveverdict"
)

type randomizedArchive struct {
	Counts []moveverdict.RandomizedCount `json:"counts"`
	// Seen fingerprints the session and tool call IDs so a failed prune
	// or a resumed session cannot count the same assignment twice.
	Seen map[string]bool `json:"seen"`
}

func (s Store) randomizedPath() string { return filepath.Join(s.Dir, "randomized.json") }

// RetainedRandomized reads counts from expired sessions for inspection.
func (s Store) RetainedRandomized() ([]moveverdict.RandomizedCount, error) {
	if s.Dir == "" {
		return nil, nil
	}
	archive, err := s.readRandomized()
	return archive.Counts, err
}

// RandomizedEvidence reads the archived counts and the cumulative counts.
// Read files before the archive so a concurrent prune can only cause a
// duplicate, which the archive fingerprints remove.
func (s Store) RandomizedEvidence() (retained, cumulative []moveverdict.RandomizedCount, err error) {
	if s.Dir == "" {
		return nil, nil, nil
	}
	sessions := s.sessions(time.Time{}, false, true)
	archive, err := s.readRandomized()
	if err != nil {
		return nil, nil, err
	}
	retained = append(retained, archive.Counts...)
	for _, session := range sessions {
		archive.add(session.Session, eligibleRandomized(session.Calls))
	}
	return retained, archive.Counts, nil
}

func (s Store) readRandomized() (randomizedArchive, error) {
	var archive randomizedArchive
	b, err := os.ReadFile(s.randomizedPath()) //nolint:gosec // tokenops' own state
	if errors.Is(err, os.ErrNotExist) {
		return archive, nil
	}
	if err != nil {
		return archive, err
	}
	return archive, json.Unmarshal(b, &archive)
}

func (s Store) pruneSession(path string, now time.Time) error {
	return s.withLock(".sessions.lock", func() error {
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if now.Sub(info.ModTime()) <= moveverdict.Lookback+moveverdict.MaxRun {
			return nil
		}
		raw, err := os.ReadFile(path) //nolint:gosec // tokenops' own state
		if err != nil {
			return err
		}
		var session SessionFile
		if err := json.Unmarshal(raw, &session); err != nil {
			return err
		}
		if err := s.archiveRandomized(session); err != nil {
			return err
		}
		return os.Remove(path)
	})
}

func eligibleRandomized(calls []moveverdict.Observation) []moveverdict.Observation {
	var eligible []moveverdict.Observation
	for _, o := range calls {
		a := o.Assignment
		if a != nil && a.HoldoutPercent > 0 && a.AssignedFrom != "" && a.AssignedTo != "" &&
			o.Kind != "" && o.Ref != "" && o.Moved != o.Held && o.Trials == 1 && (o.Bad == 0 || o.Bad == 1) {
			eligible = append(eligible, o)
		}
	}
	return eligible
}

func (s Store) archiveRandomized(session SessionFile) error {
	eligible := eligibleRandomized(session.Calls)
	if len(eligible) == 0 {
		return nil
	}
	archive, err := s.readRandomized()
	if err != nil {
		return err
	}
	if !archive.add(session.Session, eligible) {
		return nil
	}
	b, err := json.Marshal(archive)
	if err != nil {
		return err
	}
	return writeAtomic(s.randomizedPath(), b)
}

func (a *randomizedArchive) add(session string, calls []moveverdict.Observation) bool {
	if len(calls) == 0 {
		return false
	}
	type cohort struct {
		kind string
		moveverdict.RandomAssignment
	}
	index := make(map[cohort]int, len(a.Counts))
	for i, c := range a.Counts {
		index[cohort{c.Kind, c.RandomAssignment}] = i
	}
	if a.Seen == nil {
		a.Seen = make(map[string]bool)
	}
	changed := false
	for _, o := range calls {
		digest := sha256.Sum256([]byte(session + "\x00" + o.Ref))
		fingerprint := hex.EncodeToString(digest[:])
		if a.Seen[fingerprint] {
			continue
		}
		a.Seen[fingerprint] = true
		changed = true
		key := cohort{o.Kind, *o.Assignment}
		i, ok := index[key]
		if !ok {
			i = len(a.Counts)
			index[key] = i
			a.Counts = append(a.Counts, moveverdict.RandomizedCount{Kind: key.kind, RandomAssignment: key.RandomAssignment})
		}
		if o.Held {
			a.Counts[i].Held++
			a.Counts[i].HeldBad += o.Bad
		} else {
			a.Counts[i].Moved++
			a.Counts[i].MovedBad += o.Bad
		}
	}
	return changed
}
