package core_test

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"example.com/auditlog/internal/core"
)

func TestRetryAfterRejectionDeliversAllEvents(t *testing.T) {
	svc := core.New()
	failed, err := svc.Run(context.Background(), core.Request{FailFirst: true})
	if err == nil {
		t.Fatal("first attempt succeeded, want sink rejection")
	}
	if !reflect.DeepEqual(failed, core.Response{Delivered: []int{}, Cursor: 0}) {
		t.Fatalf("first attempt=%#v, want no delivery and unchanged cursor", failed)
	}

	res, err := svc.Run(context.Background(), core.Request{})
	if err != nil || !reflect.DeepEqual(res.Delivered, []int{1, 2, 3}) {
		t.Fatalf("retry=(%#v,%v), want all events", res, err)
	}
}

func TestHealthyDelivery(t *testing.T) {
	res, err := core.New().Run(context.Background(), core.Request{})
	if err != nil || !reflect.DeepEqual(res.Delivered, []int{1, 2, 3}) {
		t.Fatalf("result=(%#v,%v)", res, err)
	}
}

func TestCanceledRunDoesNotAdvanceCursor(t *testing.T) {
	svc := core.New()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	res, err := svc.Run(ctx, core.Request{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want context canceled", err)
	}
	if !reflect.DeepEqual(res, core.Response{Delivered: []int{}, Cursor: 0}) {
		t.Fatalf("canceled result=%#v, want no delivery and unchanged cursor", res)
	}

	retry, err := svc.Run(context.Background(), core.Request{})
	if err != nil || !reflect.DeepEqual(retry.Delivered, []int{1, 2, 3}) {
		t.Fatalf("retry=(%#v,%v), want all events", retry, err)
	}
}

func TestConcurrentRunsDeliverEachEventOnce(t *testing.T) {
	sink := newRendezvousSink()
	svc := core.NewWithSink(sink)
	results := make(chan core.Response, 2)
	errs := make(chan error, 2)

	go runService(svc, results, errs)
	<-sink.firstEntered
	go runService(svc, results, errs)

	var delivered []int
	for range 2 {
		res := <-results
		delivered = append(delivered, res.Delivered...)
		if err := <-errs; err != nil {
			t.Fatalf("concurrent run error: %v", err)
		}
	}
	sort.Ints(delivered)
	if !reflect.DeepEqual(delivered, []int{1, 2, 3}) {
		t.Fatalf("delivered=%v, want each event exactly once", delivered)
	}
}

func runService(svc *core.Service, results chan<- core.Response, errs chan<- error) {
	res, err := svc.Run(context.Background(), core.Request{})
	results <- res
	errs <- err
}

type rendezvousSink struct {
	firstEntered chan struct{}
	releaseFirst chan struct{}
	first        sync.Once
	release      sync.Once
}

func newRendezvousSink() *rendezvousSink {
	return &rendezvousSink{
		firstEntered: make(chan struct{}),
		releaseFirst: make(chan struct{}),
	}
}

func (s *rendezvousSink) Deliver(context.Context, core.Event) error {
	isFirst := false
	s.first.Do(func() {
		isFirst = true
		close(s.firstEntered)
	})
	if isFirst {
		select {
		case <-s.releaseFirst:
		case <-time.After(200 * time.Millisecond):
		}
	} else {
		s.release.Do(func() { close(s.releaseFirst) })
	}
	return nil
}
