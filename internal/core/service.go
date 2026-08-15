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

type Service struct {
	mu           sync.Mutex
	events       []Event
	cursor       int
	acknowledged map[int]struct{}
	failed       bool
	sink         BatchSink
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
		events:       []Event{{1}, {2}, {3}},
		acknowledged: make(map[int]struct{}),
		sink:         sink,
	}
}

func (s *Service) Run(ctx context.Context, r Request) (Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := ctx.Err(); err != nil {
		return Response{Delivered: []int{}, Cursor: s.cursor}, err
	}
	pending := s.pending()
	if len(pending) == 0 {
		return Response{Delivered: []int{}, Cursor: s.cursor}, nil
	}
	if r.FailFirst && !s.failed {
		s.failed = true
		return Response{Delivered: []int{}, Cursor: s.cursor}, errors.New("sink rejected event " + strconv.Itoa(pending[0].ID))
	}

	acknowledged, err := s.sink.Deliver(ctx, pending)
	for _, eventID := range acknowledged {
		s.acknowledged[eventID] = struct{}{}
	}
	s.advanceCursor()
	return Response{Delivered: acknowledged, Cursor: s.cursor}, err
}

func (s *Service) pending() []Event {
	pending := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		if event.ID <= s.cursor {
			continue
		}
		if _, acknowledged := s.acknowledged[event.ID]; acknowledged {
			continue
		}
		pending = append(pending, event)
	}
	return pending
}

func (s *Service) advanceCursor() {
	for _, event := range s.events {
		if event.ID <= s.cursor {
			continue
		}
		if _, acknowledged := s.acknowledged[event.ID]; !acknowledged {
			return
		}
		s.cursor = event.ID
		delete(s.acknowledged, event.ID)
	}
}
