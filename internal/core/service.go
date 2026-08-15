package core

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"sync"
)

type Request struct {
	FailFirst bool `json:"fail_first"`
	Limit     int  `json:"limit,omitempty"`
}
type Response struct {
	Delivered []int `json:"delivered"`
	Cursor    int   `json:"cursor"`
}
type Event struct{ ID int }
type Service struct {
	mu     sync.Mutex
	events []Event
	cursor int
	failed bool
}

func New() *Service {
	return NewWithEvents([]Event{{1}, {2}, {3}})
}

func NewWithEvents(events []Event) *Service {
	copied := append([]Event(nil), events...)
	sort.Slice(copied, func(i, j int) bool { return copied[i].ID < copied[j].ID })
	return &Service{events: copied}
}

func (s *Service) Run(ctx context.Context, r Request) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	out := []int{}
	for _, e := range s.page(r.Limit) {
		if err := ctx.Err(); err != nil {
			return Response{Delivered: out, Cursor: s.cursor}, err
		}
		if r.FailFirst && !s.failed {
			s.failed = true
			return Response{Delivered: out, Cursor: s.cursor}, errors.New("sink rejected event " + strconv.Itoa(e.ID))
		}
		out = append(out, e.ID)
		s.cursor = e.ID
	}
	return Response{Delivered: out, Cursor: s.cursor}, nil
}

func (s *Service) page(limit int) []Event {
	// Cursor is an opaque, monotonically increasing event ID, not a slice
	// index. IDs are monotonic but not guaranteed to be contiguous, so locate
	// the first event whose ID exceeds the cursor and serve up to limit events
	// from there. Run advances the cursor after each delivery, so a failed or
	// canceled page re-includes the in-flight event on retry.
	start := sort.Search(len(s.events), func(i int) bool {
		return s.events[i].ID > s.cursor
	})
	end := len(s.events)
	if limit > 0 && start+limit < end {
		end = start + limit
	}
	return s.events[start:end]
}
