package core

import (
	"context"
	"errors"
	"strconv"
	"sync"
)

type Request struct {
	FailFirst bool `json:"fail_first"`
}
type Response struct {
	Delivered []int `json:"delivered"`
	Cursor    int   `json:"cursor"`
}
type Event struct{ ID int }

type Sink interface {
	Deliver(context.Context, Event) error
}

type SinkFunc func(context.Context, Event) error

func (f SinkFunc) Deliver(ctx context.Context, event Event) error {
	return f(ctx, event)
}

type Service struct {
	mu        sync.Mutex
	events    []Event
	cursor    int
	delivered map[int]struct{}
	inflight  map[int]struct{}
	failed    bool
	sink      Sink
}

func New() *Service {
	return NewWithSink(SinkFunc(func(context.Context, Event) error { return nil }))
}

func NewWithSink(sink Sink) *Service {
	return &Service{
		events:    []Event{{1}, {2}, {3}},
		delivered: make(map[int]struct{}),
		inflight:  make(map[int]struct{}),
		sink:      sink,
	}
}

// Run forwards pending events to the sink. Each event is claimed, delivered,
// and committed one at a time so that concurrent callers never operate on the
// same event. Claiming reserves an event (marks it in-flight) before delivery;
// commit advances the cursor only after the sink accepts the event. If a run
// fails or is canceled before an event is accepted, the claimed event is
// released back to the available pool for a later caller or retry.
func (s *Service) Run(ctx context.Context, r Request) (Response, error) {
	out := []int{}
	for {
		if err := ctx.Err(); err != nil {
			return Response{Delivered: out, Cursor: s.snapshot()}, err
		}
		e, ok := s.claim()
		if !ok {
			break
		}
		if r.FailFirst && s.rejectFirst() {
			s.release(e.ID)
			return Response{Delivered: out, Cursor: s.snapshot()}, errors.New("sink rejected event " + strconv.Itoa(e.ID))
		}
		if err := s.sink.Deliver(ctx, e); err != nil {
			s.release(e.ID)
			return Response{Delivered: out, Cursor: s.snapshot()}, err
		}
		out = append(out, e.ID)
		s.commit(e.ID)
	}
	return Response{Delivered: out, Cursor: s.snapshot()}, nil
}

// claim atomically reserves the next available event so no concurrent caller
// can deliver it. It returns false when no event is both undelivered and
// unclaimed. The claim is held until commit or release.
func (s *Service) claim() (Event, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range s.events {
		if _, inflight := s.inflight[e.ID]; inflight {
			continue
		}
		if _, done := s.delivered[e.ID]; done {
			continue
		}
		s.inflight[e.ID] = struct{}{}
		return e, true
	}
	return Event{}, false
}

// commit marks a claimed event as delivered and advances the cursor over the
// contiguous run of delivered events starting just above it. The cursor never
// moves past an undelivered event, so it reflects only successfully delivered
// events even when deliveries complete out of order across callers.
func (s *Service) commit(eventID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.inflight, eventID)
	s.delivered[eventID] = struct{}{}
	for {
		next := s.cursor + 1
		if _, ok := s.delivered[next]; !ok {
			break
		}
		s.cursor = next
	}
}

// release returns a claimed-but-undelivered event to the available pool so a
// later caller (or retry) can pick it up. The cursor is untouched because the
// event was never accepted by the sink.
func (s *Service) release(eventID int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.inflight, eventID)
}

func (s *Service) rejectFirst() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failed {
		return false
	}
	s.failed = true
	return true
}

func (s *Service) snapshot() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cursor
}
