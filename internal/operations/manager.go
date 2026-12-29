package operations

import (
	"context"
	"fmt"
	"path/filepath"
	"sync/atomic"
	"time"
)

// Manager runs mutation jobs strictly one at a time. Jobs are enqueued from
// anywhere; progress, conflict questions, and results are published as
// events the application consumes. Question answering and cancellation are
// safe from any goroutine.
type Manager struct {
	events chan Event
	queue  chan *job
	active atomic.Pointer[job]

	// inFlight counts jobs from enqueue until finish.
	inFlight atomic.Int64

	// progressEvery is the minimum gap between intra-item byte progress
	// publications, so a huge copy cannot flood the consumer.
	progressEvery atomic.Int64 // nanoseconds
}

// progressInterval is the default minimum gap between byte progress events.
const progressInterval = 100 * time.Millisecond

// SetProgressInterval overrides the minimum gap between intra-item byte
// progress publications; zero publishes on every callback.
func (m *Manager) SetProgressInterval(d time.Duration) {
	m.progressEvery.Store(int64(d))
}

func (m *Manager) progressGap() time.Duration {
	return time.Duration(m.progressEvery.Load())
}

// Event is one manager publication: progress, a conflict question, or a
// finished result.
type Event interface {
	OpID() string
}

// ProgressEvent reports advancement of the active job. One event announces
// an item when it starts, one closes it when it finishes, and a copy item
// publishes byte-level intra-item progress between the two.
type ProgressEvent struct {
	ID     string
	Kind   Kind
	Done   int
	Total  int
	Target string
	// ItemBytes and ItemBytesTotal describe the running item's byte
	// progress. Both are zero when the item has no measurable size.
	ItemBytes      int64
	ItemBytesTotal int64
}

// OpID identifies the job the progress belongs to.
func (e ProgressEvent) OpID() string { return e.ID }

// QuestionEvent asks the user how to resolve an existing target. The
// answer must eventually be sent on AnswerCh, or the job stays blocked.
// The manager is serial, so the question belongs to the active job.
type QuestionEvent struct {
	Target   string
	AnswerCh chan<- Answer
}

// OpID is empty: the manager is serial, so the question belongs to the
// active job the application already tracks.
func (e QuestionEvent) OpID() string { return "" }

// FinishedEvent carries the final, accurate result of a job.
type FinishedEvent struct {
	ID     string
	Result Result
}

// OpID identifies the job the result belongs to.
func (e FinishedEvent) OpID() string { return e.ID }

type job struct {
	op    Operation
	hooks jobHooks
}

// jobHooks let the manager cancel a running job.
type jobHooks struct {
	cancel context.CancelFunc
}

// Operation is a requested mutation.
type Operation struct {
	ID    string
	Kind  Kind
	Items []Item
}

// queueCapacity bounds the pending job backlog. It is generous for
// interactive use; overflow is reported to the caller instead of stalling
// the enqueueing goroutine.
const queueCapacity = 64

// NewManager starts the serial job worker.
func NewManager() *Manager {
	// The event stream is unbuffered: progress events synchronize the
	// worker with the consumer, which makes cancellation deterministic.
	// The queue is bounded and sent to synchronously, so the worker
	// receives jobs exactly in enqueue order.
	m := &Manager{
		events: make(chan Event),
		queue:  make(chan *job, queueCapacity),
	}
	m.progressEvery.Store(int64(progressInterval))

	go m.worker()

	return m
}

// Events exposes the event stream for the application to consume.
func (m *Manager) Events() <-chan Event { return m.events }

// Enqueue adds a job to the serial queue after validating it. Copy, move,
// and rename destinations inside their own source tree are rejected before
// anything runs.
func (m *Manager) Enqueue(op Operation) error {
	if err := validateOperation(op); err != nil {
		return err
	}

	// The counter rises before the job becomes visible to the worker so
	// Busy can never miss a job, and falls back if the queue is full.
	m.inFlight.Add(1)
	select {
	case m.queue <- &job{op: op}:
		return nil
	default:
		m.inFlight.Add(-1)

		return ErrQueueFull
	}
}

// validateOperation enforces the per-kind contracts every job must satisfy.
func validateOperation(op Operation) error {
	if len(op.Items) == 0 {
		return fmt.Errorf("%w: %q", ErrEmptyOperation, op.ID)
	}

	switch op.Kind {
	case OpCopy, OpMove:
		// Only these kinds carry a meaningful source-target pair. Create,
		// trash, and delete items leave one side empty, and an empty path
		// resolves to the process working directory, which would reject
		// every operation at or beneath the launch location.
		return ValidateDestinations(op.Items)
	case OpRename:
		if err := validateNames(op.Items); err != nil {
			return err
		}

		return validateRenameDestinations(op.Items)
	case OpCreateFile, OpCreateDir:
		return validateNames(op.Items)
	case OpTrash, OpDelete:
		// Single-sided operations have no destination to validate.
	}

	return nil
}

// validateNames checks the names the user is about to introduce. Copies
// and moves keep names that already exist on disk and are not checked.
func validateNames(items []Item) error {
	for _, item := range items {
		if err := validateName(filepath.Base(item.Target)); err != nil {
			return err
		}
	}

	return nil
}

// Busy reports whether any job is queued or running.
func (m *Manager) Busy() bool {
	return m.inFlight.Load() > 0
}

// CancelActive cancels the running job, if any. Queued jobs are not
// affected; each is cancellable once it starts.
func (m *Manager) CancelActive() {
	for _, j := range m.current() {
		j.hooks.cancel()
	}
}

// current snapshots the single running job, if any. The serial worker
// guarantees at most one.
func (m *Manager) current() []*job {
	if j := m.active.Load(); j != nil {
		return []*job{j}
	}

	return nil
}

func (m *Manager) worker() {
	for j := range m.queue {
		m.runJob(j)
	}
}

// publish sends a progress or question event, synchronously waiting for
// the application to consume the previous one. When the job is cancelled
// the event is dropped; finished results are always delivered with
// publishResult.
func (m *Manager) publish(ctx context.Context, ev Event) error {
	select {
	case m.events <- ev:
		return nil
	case <-ctx.Done():
		//nolint:wrapcheck // callers match this with errors.Is(context.Canceled)
		return ctx.Err()
	}
}

// publishResult delivers the final result of a job unconditionally.
func (m *Manager) publishResult(ev Event) {
	m.events <- ev
}
