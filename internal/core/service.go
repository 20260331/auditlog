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
	runMu  sync.Mutex
	mu     sync.Mutex
	events []Event
	cursor int
	failed bool
	sink   Sink
}

func New() *Service {
	return NewWithSink(SinkFunc(func(context.Context, Event) error { return nil }))
}

func NewWithSink(sink Sink) *Service {
	return &Service{events: []Event{{1}, {2}, {3}}, sink: sink}
}

func (s *Service) Run(ctx context.Context, r Request) (Response, error) {
	// Keep selection, delivery, and cursor advancement in one ownership window.
	s.runMu.Lock()
	defer s.runMu.Unlock()

	pending, cursor := s.pending()
	out := []int{}
	for _, e := range pending {
		if err := ctx.Err(); err != nil {
			return Response{Delivered: out, Cursor: cursor}, err
		}
		if r.FailFirst && s.rejectFirst() {
			return Response{Delivered: out, Cursor: cursor}, errors.New("sink rejected event " + strconv.Itoa(e.ID))
		}
		if err := s.sink.Deliver(ctx, e); err != nil {
			return Response{Delivered: out, Cursor: cursor}, err
		}
		out = append(out, e.ID)
		cursor = s.commit(e.ID)
	}
	return Response{Delivered: out, Cursor: cursor}, nil
}

func (s *Service) pending() ([]Event, int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	pending := make([]Event, 0, len(s.events))
	for _, event := range s.events {
		if event.ID > s.cursor {
			pending = append(pending, event)
		}
	}
	return pending, s.cursor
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

func (s *Service) commit(eventID int) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if eventID > s.cursor {
		s.cursor = eventID
	}
	return s.cursor
}
