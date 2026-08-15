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
type Service struct {
	mu     sync.Mutex
	events []Event
	cursor int
	failed bool
}

func New() *Service { return &Service{events: []Event{{1}, {2}, {3}}} }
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
		out = append(out, e.ID)
		s.cursor = e.ID
	}
	return Response{Delivered: out, Cursor: s.cursor}, nil
}
