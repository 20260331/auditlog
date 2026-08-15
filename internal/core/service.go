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

type BatchSink interface {
	Deliver(context.Context, []Event) ([]int, error)
}

type BatchSinkFunc func(context.Context, []Event) ([]int, error)

func (f BatchSinkFunc) Deliver(ctx context.Context, events []Event) ([]int, error) {
	return f(ctx, events)
}

// Service forwards pending audit events to a downstream sink in order.
//
// The cursor is the largest contiguous prefix of acknowledged event IDs: it
// advances only while every event up to and including it has been confirmed by
// the sink. When the sink acknowledges a non-contiguous subset (for example
// events 1 and 3 while 2 is still outstanding), the cursor stops at the last
// confirmed gap boundary (1) and the separately-confirmed events (3) are
// remembered so they are neither redelivered nor allowed to advance the cursor
// until the gap (2) is filled.
type Service struct {
	mu     sync.Mutex
	events []Event
	// acked records every event ID the sink has confirmed, including those
	// acknowledged out of order beyond the contiguous cursor.
	acked  map[int]bool
	failed bool
	sink   BatchSink
}

func New() *Service {
	return NewWithSink(BatchSinkFunc(func(_ context.Context, events []Event) ([]int, error) {
		acknowledged := make([]int, 0, len(events))
		for _, event := range events {
			acknowledged = append(acknowledged, event.ID)
		}
		return acknowledged, nil
	}))
}

func NewWithSink(sink BatchSink) *Service {
	return &Service{
		events: []Event{{1}, {2}, {3}},
		acked:  make(map[int]bool),
		sink:   sink,
	}
}

func (s *Service) Run(ctx context.Context, r Request) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return Response{Delivered: []int{}, Cursor: s.cursor()}, err
	}
	pending := s.pending()
	if len(pending) == 0 {
		return Response{Delivered: []int{}, Cursor: s.cursor()}, nil
	}
	if r.FailFirst && !s.failed {
		s.failed = true
		return Response{Delivered: []int{}, Cursor: s.cursor()}, errors.New("sink rejected event " + strconv.Itoa(pending[0].ID))
	}

	acknowledged, err := s.sink.Deliver(ctx, pending)
	for _, eventID := range acknowledged {
		s.acked[eventID] = true
	}
	return Response{Delivered: acknowledged, Cursor: s.cursor()}, err
}

func (s *Service) pending() []Event {
	pending := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		if !s.acked[event.ID] {
			pending = append(pending, event)
		}
	}
	return pending
}

// cursor returns the largest contiguous prefix of acknowledged event IDs. It
// walks the events in order and stops at the first unacknowledged one, so an
// out-of-order acknowledgement beyond a gap can never advance the cursor on its
// own.
func (s *Service) cursor() int {
	cursor := 0
	for _, event := range s.events {
		if !s.acked[event.ID] {
			break
		}
		cursor = event.ID
	}
	return cursor
}
