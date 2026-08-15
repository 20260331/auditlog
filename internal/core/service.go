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
	s.mu.Lock()
	defer s.mu.Unlock()

	out := []int{}
	for _, e := range s.events {
		if err := ctx.Err(); err != nil {
			return Response{Delivered: out, Cursor: s.cursor}, err
		}
		if e.ID <= s.cursor {
			continue
		}
		if r.FailFirst && !s.failed {
			s.failed = true
			return Response{Delivered: out, Cursor: s.cursor}, errors.New("sink rejected event " + strconv.Itoa(e.ID))
		}
		if err := s.sink.Deliver(ctx, e); err != nil {
			return Response{Delivered: out, Cursor: s.cursor}, err
		}
		// Persist acknowledged progress immediately so that a subsequent
		// cancellation or sink error cannot discard already-confirmed events.
		// Without this, a mid-batch cancellation returns the uncommitted cursor
		// and the next retry re-delivers acknowledged events.
		out = append(out, e.ID)
		s.cursor = e.ID
	}
	return Response{Delivered: out, Cursor: s.cursor}, nil
}
