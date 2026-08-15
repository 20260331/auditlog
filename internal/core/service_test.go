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

func TestSparseEventIDsContinueAcrossPages(t *testing.T) {
	svc := core.NewWithEvents([]core.Event{{ID: 50}, {ID: 10}, {ID: 35}, {ID: 20}})
	wants := []core.Response{
		{Delivered: []int{10, 20}, Cursor: 20},
		{Delivered: []int{35}, Cursor: 35},
		{Delivered: []int{50}, Cursor: 50},
		{Delivered: []int{}, Cursor: 50},
	}
	limits := []int{2, 1, 2, 2}

	for i, want := range wants {
		got, err := svc.Run(context.Background(), core.Request{Limit: limits[i]})
		if err != nil {
			t.Fatalf("page %d error: %v", i+1, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("page %d=%#v, want %#v", i+1, got, want)
		}
	}
}
