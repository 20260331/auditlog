package core_test

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"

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

func TestCancellationPreservesAcknowledgedProgress(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	sink := &cancelAfterFirstSink{cancel: cancel}
	svc := core.NewWithSink(sink)

	first, err := svc.Run(ctx, core.Request{})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("first error=%v, want context canceled", err)
	}

	retry, err := svc.Run(context.Background(), core.Request{})
	if err != nil {
		t.Fatalf("retry error: %v", err)
	}
	if !reflect.DeepEqual(first, core.Response{Delivered: []int{1}, Cursor: 1}) {
		t.Fatalf("first result=%#v, want event 1 acknowledged at cursor 1", first)
	}
	if !reflect.DeepEqual(retry, core.Response{Delivered: []int{2, 3}, Cursor: 3}) {
		t.Fatalf("retry=%#v, want only unacknowledged events", retry)
	}
	if !reflect.DeepEqual(sink.delivered, []int{1, 2, 3}) {
		t.Fatalf("sink deliveries=%v, want each event exactly once", sink.delivered)
	}
}

type cancelAfterFirstSink struct {
	cancel    context.CancelFunc
	delivered []int
}

func (s *cancelAfterFirstSink) Deliver(_ context.Context, event core.Event) error {
	s.delivered = append(s.delivered, event.ID)
	if len(s.delivered) == 1 {
		s.cancel()
	}
	return nil
}

func TestConcurrentRunsDeliverEachEventOnce(t *testing.T) {
	const callers = 128

	svc := core.New()
	start := make(chan struct{})
	results := make(chan core.Response, callers)
	errs := make(chan error, callers)
	for range callers {
		go func() {
			<-start
			res, err := svc.Run(context.Background(), core.Request{})
			results <- res
			errs <- err
		}()
	}
	close(start)

	var delivered []int
	for range callers {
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
