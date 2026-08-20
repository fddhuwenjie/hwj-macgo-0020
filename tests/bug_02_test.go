package tests

import (
	"context"
	"errors"
	"testing"
	"time"

	"hwj-macgo-0020/application"
	"hwj-macgo-0020/repository"
)

type probeAggregate struct{ version int64 }

func (a *probeAggregate) Version() int64 { return a.version }
func (a *probeAggregate) Clone() application.Aggregate { copy := *a; return &copy }
func (a *probeAggregate) Open(time.Time, string) error { return nil }
func (a *probeAggregate) Close(time.Time, string) error { return nil }
func (a *probeAggregate) AppendResult(time.Time, bool, time.Time) error { return nil }
func (a *probeAggregate) Probe(time.Time) error { a.version++; return nil }
func (a *probeAggregate) Quarantine(time.Time, string) error { return nil }
func (a *probeAggregate) Recover(time.Time, application.RecoveryPlan) error { return nil }

type failingTx struct{ commitErr error }

func (t *failingTx) Commit(context.Context) error { return t.commitErr }
func (t *failingTx) Rollback(context.Context) error { return nil }

type failingProbeRepo struct {
	aggregate application.Aggregate
	commitErr error
}

func (r *failingProbeRepo) Begin(context.Context) (application.Tx, error) {
	return &failingTx{commitErr: r.commitErr}, nil
}
func (r *failingProbeRepo) Load(context.Context, application.Tx, string) (application.Aggregate, error) {
	return r.aggregate, nil
}
func (r *failingProbeRepo) Save(context.Context, application.Tx, string, int64, application.Aggregate) error {
	return nil
}

func TestBug02ConcurrentProbeReservationRollback(t *testing.T) {
	ctx := context.Background()
	store, err := repository.NewRepoLocalStore(repository.RepoLocalOptions{Root: t.TempDir()})
	if err != nil { t.Fatalf("new local store: %v", err) }
	if err := store.Create(ctx, "services", "sms-probe", 1, map[string]string{"owner": "initial"}); err != nil {
		t.Fatalf("create permit: %v", err)
	}

	first, _ := store.Begin(ctx)
	second, _ := store.Begin(ctx)
	if err := first.Write(ctx, "services", "sms-probe", 1, 2, map[string]string{"owner": "worker-a"}); err != nil { t.Fatal(err) }
	if err := second.Write(ctx, "services", "sms-probe", 1, 2, map[string]string{"owner": "worker-b"}); err != nil { t.Fatal(err) }
	if err := first.Commit(ctx); err != nil { t.Fatalf("first reservation: %v", err) }
	if err := second.Commit(ctx); !errors.Is(err, repository.RepoErrVersionConflict) {
		t.Errorf("second concurrent reservation must conflict, got %v", err)
	}
	var durable map[string]string
	if err := store.Read(ctx, "services", "sms-probe", &durable); err != nil { t.Fatal(err) }
	if durable["owner"] != "worker-a" {
		t.Errorf("failed reservation overwrote durable winner: %q", durable["owner"])
	}

	commitFailure := errors.New("injected durable write failure")
	service := application.New(&failingProbeRepo{aggregate: &probeAggregate{version: 1}, commitErr: commitFailure})
	result, err := service.Probe(ctx, application.ProbeCommand{ServiceID: "sms", LeaseID: "lease-a"})
	if err == nil || !errors.Is(err, commitFailure) {
		t.Errorf("persistence failure must be returned, got %v", err)
	}
	if result.Granted {
		t.Errorf("failed transaction exposed granted lease: %+v", result)
	}

	result, err = application.New(&failingProbeRepo{aggregate: &probeAggregate{version: 1}}).Probe(
		ctx, application.ProbeCommand{ServiceID: "sms", LeaseID: "lease-b"},
	)
	if err != nil || !result.Granted {
		t.Fatalf("later legal probe must still succeed: result=%+v err=%v", result, err)
	}
}
