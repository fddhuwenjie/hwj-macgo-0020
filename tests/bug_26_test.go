package tests

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/query"
)

type batchAggregate struct {
	version     int64
	quarantined bool
}

func (a *batchAggregate) Version() int64 { return a.version }
func (a *batchAggregate) Clone() application.Aggregate {
	copy := *a
	return &copy
}
func (a *batchAggregate) Open(time.Time, string) error                      { return nil }
func (a *batchAggregate) Close(time.Time, string) error                     { return nil }
func (a *batchAggregate) AppendResult(time.Time, bool, time.Time) error     { return nil }
func (a *batchAggregate) Probe(time.Time) error                             { return nil }
func (a *batchAggregate) Recover(time.Time, application.RecoveryPlan) error { return nil }
func (a *batchAggregate) Quarantine(time.Time, string) error {
	if a.quarantined {
		return application.ErrInvalidTransition
	}
	a.quarantined = true
	a.version++
	return nil
}

type batchTx struct{}

func (batchTx) Commit(context.Context) error   { return nil }
func (batchTx) Rollback(context.Context) error { return nil }

type batchRepo struct {
	mu       sync.Mutex
	items    map[string]*batchAggregate
	failOnce map[string]bool
}

func newBatchRepo(ids []string) *batchRepo {
	repo := &batchRepo{items: map[string]*batchAggregate{}, failOnce: map[string]bool{}}
	for _, id := range ids {
		repo.items[id] = &batchAggregate{version: 1}
	}
	return repo
}

func (r *batchRepo) Begin(context.Context) (application.Tx, error) { return batchTx{}, nil }
func (r *batchRepo) Load(_ context.Context, _ application.Tx, id string) (application.Aggregate, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.items[id].Clone(), nil
}
func (r *batchRepo) Save(_ context.Context, _ application.Tx, id string, base int64, value application.Aggregate) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.failOnce[id] {
		delete(r.failOnce, id)
		return application.ErrVersionConflict
	}
	if r.items[id].version != base {
		return application.ErrVersionConflict
	}
	r.items[id] = value.(*batchAggregate)
	return nil
}

type batchAudit struct {
	mu     sync.Mutex
	events []application.AuditEvent
}

func (a *batchAudit) Record(_ context.Context, event application.AuditEvent) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.events = append(a.events, event)
	return nil
}

func (a *batchAudit) successful() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	count := 0
	for _, event := range a.events {
		if event.Version > 0 {
			count++
		}
	}
	return count
}

func TestBug26BatchQuarantineReportsPartialFailures(t *testing.T) {
	ids := []string{"fleet-1", "fleet-2", "fleet-3", "fleet-4", "fleet-5"}
	repo := newBatchRepo(ids)
	repo.failOnce["fleet-2"] = true
	auditLog := &batchAudit{}
	service := application.New(repo, auditLog)
	items := make([]application.BatchQuarantineItem, 0, len(ids))
	for _, id := range ids {
		items = append(items, application.BatchQuarantineItem{ServiceID: id, Reason: "telemetry-risk"})
	}
	cmd := application.BatchQuarantineCommand{Items: items}

	first, err := service.BatchQuarantine(context.Background(), cmd)
	if !errors.Is(err, application.ErrPartialFailure) {
		t.Errorf("first batch error = %v, want partial failure", err)
	}
	if len(first.Items) != 5 {
		t.Errorf("first batch returned %d result slots, want 5", len(first.Items))
	} else {
		groups := query.GroupBy(first.Items, func(item application.BatchQuarantineItemResult) bool { return item.Success })
		if len(groups[true]) != 4 || len(groups[false]) != 1 {
			t.Errorf("first batch success/failure groups = %d/%d, want 4/1", len(groups[true]), len(groups[false]))
		}
	}
	for _, id := range []string{"fleet-3", "fleet-4", "fleet-5"} {
		if !repo.items[id].quarantined {
			t.Errorf("%s was not executed after the second item failed", id)
		}
	}

	retry, err := service.BatchQuarantine(context.Background(), cmd)
	if err != nil {
		t.Errorf("retry failed: %v", err)
	}
	if len(retry.Items) != 5 {
		t.Errorf("retry returned %d result slots, want 5", len(retry.Items))
	} else {
		gotOrder := query.Select(retry.Items, func(item application.BatchQuarantineItemResult) string { return item.ServiceID })
		if !reflect.DeepEqual(gotOrder, ids) {
			t.Errorf("retry result order = %v, want %v", gotOrder, ids)
		}
		for _, item := range retry.Items {
			if !item.Success || item.Version != 2 {
				t.Errorf("retry item %+v is not the stable successful result", item)
			}
		}
	}
	if got := auditLog.successful(); got != 5 {
		t.Errorf("successful audit events = %d, want exactly one per device", got)
	}
	for _, id := range ids {
		if got := repo.items[id].version; got != 2 {
			t.Errorf("%s version = %d, want 2 after idempotent retry", id, got)
		}
	}
}
