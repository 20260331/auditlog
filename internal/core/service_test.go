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

func TestRetryAfterNonContiguousAcknowledgement(t *testing.T) {
	sink := &partialAcknowledgementSink{}
	svc := core.NewWithSink(sink)

	first, err := svc.Run(context.Background(), core.Request{})
	if !errors.Is(err, errPartialDelivery) {
		t.Errorf("first error=%v, want partial delivery error", err)
	}
	if !reflect.DeepEqual(first, core.Response{Delivered: []int{1, 3}, Cursor: 1}) {
		t.Errorf("first result=%#v, want acknowledgements 1 and 3 with cursor 1", first)
	}

	retry, err := svc.Run(context.Background(), core.Request{})
	if err != nil {
		t.Fatalf("retry error: %v", err)
	}
	if !reflect.DeepEqual(retry, core.Response{Delivered: []int{2}, Cursor: 3}) {
		t.Errorf("retry=%#v, want only event 2 and completed cursor", retry)
	}
	wantCalls := [][]int{{1, 2, 3}, {2}}
	if !reflect.DeepEqual(sink.calls, wantCalls) {
		t.Errorf("sink calls=%v, want %v", sink.calls, wantCalls)
	}
}

var errPartialDelivery = errors.New("partial delivery")

type partialAcknowledgementSink struct {
	calls [][]int
}

func (s *partialAcknowledgementSink) Deliver(_ context.Context, events []core.Event) ([]int, error) {
	call := make([]int, 0, len(events))
	for _, event := range events {
		call = append(call, event.ID)
	}
	s.calls = append(s.calls, call)
	if len(s.calls) == 1 {
		return []int{1, 3}, errPartialDelivery
	}
	return call, nil
}
