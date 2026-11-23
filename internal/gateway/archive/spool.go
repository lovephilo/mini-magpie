package archive

import (
	"io"
	"os"
)

// Spool keeps a body whole beyond the in-memory diagnostic limit: in a
// temporary file, not in memory, up to Limit bytes; past that only its total
// size is counted. A negative Limit keeps every byte. A file that cannot be
// written leaves what was kept so far, marked cut.
type Spool struct {
	Pattern string // empty defaults to "magpie-archive-*"
	Limit   int64  // negative keeps every byte

	f      *os.File
	kept   int64
	size   int64 // every byte that came, kept or not
	failed bool
}

// Add appends p to the spool up to Limit.
func (s *Spool) Add(p []byte) {
	s.size += int64(len(p))
	if s.failed || (s.Limit >= 0 && s.kept >= s.Limit) || len(p) == 0 {
		return
	}
	if s.f == nil {
		pattern := s.Pattern
		if pattern == "" {
			pattern = "magpie-archive-*"
		}
		f, err := os.CreateTemp("", pattern)
		if err != nil {
			s.failed = true
			return
		}
		s.f = f
	}
	n := int64(len(p))
	if s.Limit >= 0 {
		n = min(n, s.Limit-s.kept)
	}
	if _, err := s.f.Write(p[:n]); err != nil {
		s.failed = true
		return
	}
	s.kept += n
}

// Size returns the total number of bytes passed to Add (kept or dropped).
func (s *Spool) Size() int64 { return s.size }

// Cut reports whether less than the whole body was kept.
func (s *Spool) Cut() bool { return s.kept < s.size }

// Read returns what was kept and removes the temporary file afterwards.
func (s *Spool) Read() ([]byte, error) {
	if s.f == nil {
		return nil, nil
	}
	defer s.Discard()
	if _, err := s.f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return io.ReadAll(io.LimitReader(s.f, s.kept))
}

// Discard closes and removes the temporary file if created.
func (s *Spool) Discard() {
	if s.f != nil {
		s.f.Close()
		os.Remove(s.f.Name())
		s.f = nil
	}
}
