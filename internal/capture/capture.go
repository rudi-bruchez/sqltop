// Package capture owns the life of one session capture: when it starts, the
// seven things that end it, the goroutine that drains it while nobody is
// looking, and the JSON Lines file it leaves behind.
package capture

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/rudi-bruchez/sqltop/internal/model"
	"github.com/rudi-bruchez/sqltop/internal/outdir"
	"github.com/rudi-bruchez/sqltop/internal/source"
)

// recentKept bounds what the panel is handed on each poll. The file keeps
// everything; ten minutes of a chatty session would otherwise be shipped
// whole every second.
const recentKept = 500

// lostAfter failed polls in a row. A single failure is not an ending: the
// source replaces a dead connection by itself and the next tick retries.
// Thirty is a minute at the default interval.
const lostAfter = 30

// lastReadTimeout bounds the read made on stopping: the user is waiting for
// the key to answer, or for the program to exit.
const lastReadTimeout = 5 * time.Second

// Manager runs at most one capture at a time. The version and the instance
// are held because the file's header record names both and nothing below
// this package knows them.
type Manager struct {
	src      source.Capturer
	version  string
	instance string

	// Replaced in tests, where waiting ten real minutes is not an option.
	dir      func() (string, error)
	interval time.Duration
	cap      time.Duration

	// One toggle at a time: two tabs pressing the key together would
	// otherwise leave a capture running with nothing holding it.
	toggling sync.Mutex

	mu  sync.Mutex
	run *run
	// shown is the capture st and rows describe. It outlives run, because a
	// stopping capture still has one read to add to them.
	shown *run
	st    model.CaptureState
	rows  []model.CapturedStatement
}

// run is one capture. Everything but reason belongs to the drain goroutine;
// reason is written by Stop under the manager's mutex.
type run struct {
	handle source.CaptureHandle
	login  time.Time
	cancel context.CancelFunc
	done   chan struct{}
	file   *os.File
	enc    *json.Encoder

	mark       int64
	statements int
	missed     int64
	dropped    int64
	unknown    bool
	writeErr   error

	reason model.StopReason
}

func New(c source.Capturer, version, instance string) *Manager {
	return &Manager{
		src:      c,
		version:  version,
		instance: instance,
		dir:      func() (string, error) { return outdir.Beside("traces") },
		interval: 2 * time.Second,
		cap:      10 * time.Minute,
	}
}

// SetIdentity names the server the header record records. It arrives after
// New because the collector builds the manager before the server has been
// identified, and a capture only ever starts long after that.
func (m *Manager) SetIdentity(version, instance string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.version, m.instance = version, instance
}

// Toggle starts a capture on spid, or stops the running one when it is
// already watching that session.
func (m *Manager) Toggle(ctx context.Context, spid int64) error {
	m.toggling.Lock()
	defer m.toggling.Unlock()

	m.mu.Lock()
	running := m.run
	m.mu.Unlock()
	if running != nil {
		if err := m.Stop(ctx, model.StopByKey); err != nil {
			return err
		}
		if running.handle.SessionID == spid {
			return nil
		}
	}
	return m.start(ctx, spid)
}

func (m *Manager) start(ctx context.Context, spid int64) error {
	login, ok, err := m.src.WatchedSession(ctx, spid)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("session %d is no longer running", spid)
	}
	dir, err := m.dir()
	if err != nil {
		return err
	}
	h, err := m.src.StartCapture(ctx, spid)
	if err != nil {
		return err
	}
	base := fmt.Sprintf("capture-%d-%s", spid, h.Started.Format("2006-01-02-150405"))
	f, path, err := outdir.Create(dir, base, ".jsonl")
	if err != nil {
		_ = m.src.StopCapture(ctx, h)
		return err
	}
	m.mu.Lock()
	version, instance := m.version, m.instance
	m.mu.Unlock()

	r := &run{handle: h, login: login, done: make(chan struct{}), file: f, enc: json.NewEncoder(f)}
	r.write(headerRecord{
		Record:       "header",
		Version:      version,
		Instance:     instance,
		SessionID:    spid,
		LoginTime:    login,
		EventSession: h.Name,
		StartedAt:    h.Started,
	})

	// Not the caller's context: a capture outlives the request that asked
	// for it, and only Stop ends it.
	dctx, cancel := context.WithCancel(context.Background())
	r.cancel = cancel

	m.mu.Lock()
	m.run, m.shown = r, r
	m.rows = nil
	m.st = model.CaptureState{Active: true, SessionID: spid, StartedAt: h.Started, File: path}
	interval, limit := m.interval, m.cap
	m.mu.Unlock()

	go m.drain(dctx, r, interval, limit)
	return nil
}

// Stop ends the running capture, if there is one, and is safe to call twice
// and from the drain itself. The run is taken and cleared under the mutex,
// which is released before the wait: waiting while holding it would deadlock
// against a State call the drain is blocked behind.
func (m *Manager) Stop(ctx context.Context, reason model.StopReason) error {
	return m.stop(ctx, reason, nil)
}

// stop ends the running capture. When only is non-nil it ends that capture and
// no other: a drain goroutine deciding to stop hands its own run in, because
// between its decision and this call a toggle can have replaced the capture,
// and ending a stranger's work under someone else's reason is worse than
// doing nothing.
func (m *Manager) stop(ctx context.Context, reason model.StopReason, only *run) error {
	m.mu.Lock()
	r := m.run
	if r == nil || (only != nil && r != only) {
		m.mu.Unlock()
		return nil
	}
	m.run = nil
	r.reason = reason
	m.st.Active = false
	m.st.Stopped = reason.String()
	m.mu.Unlock()

	r.cancel()
	<-r.done
	return m.src.StopCapture(ctx, r.handle)
}

// State is answered whether or not a capture is running, because "ended
// because the session was reused" is what a reader needs and an empty panel
// is not.
func (m *Manager) State(ctx context.Context) model.CaptureState {
	m.mu.Lock()
	st := m.st
	m.mu.Unlock()

	if ok, why, err := m.src.CanCapture(ctx); err != nil {
		st.Why = err.Error()
	} else {
		st.Available, st.Why = ok, why
	}
	// Our own capture is excluded by name, not by session id. Two people
	// watching one session is exactly what this list exists to report, and
	// filtering on the id would hide the second alongside the first.
	mine := m.runningName()
	others := []model.CaptureNote{}
	if got, err := m.src.RunningCaptures(ctx); err == nil {
		for _, n := range got {
			if n.Name != mine {
				others = append(others, n)
			}
		}
	}
	st.Others = others
	return st
}

// Recent is the statements the panel shows, copied under the mutex the drain
// appends under.
func (m *Manager) Recent() []model.CapturedStatement {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]model.CapturedStatement(nil), m.rows...)
}

// drain reads the capture whether or not the panel is open. A capture nobody
// drains fills its buffer and loses events in silence.
func (m *Manager) drain(ctx context.Context, r *run, interval, limit time.Duration) {
	defer close(r.done)
	t := time.NewTicker(interval)
	defer t.Stop()

	fails, ending := 0, false
	for {
		select {
		case <-ctx.Done():
			m.lastRead(r)
			m.finish(r)
			return
		case <-t.C:
		}
		if ending {
			continue
		}
		if reason, over := m.tick(ctx, r, limit, &fails); over {
			ending = true
			// From a fresh goroutine: Stop waits on this one.
			go m.stop(context.Background(), reason, r)
		}
	}
}

// tick does one read and reports the reason to end on, if this is one of the
// ends the drain itself can see.
func (m *Manager) tick(ctx context.Context, r *run, limit time.Duration, fails *int) (model.StopReason, bool) {
	if time.Since(r.handle.Started) >= limit {
		return model.StopByTimeCap, true
	}
	reason, err := m.read(ctx, r)
	if err != nil {
		*fails++
		if *fails >= lostAfter {
			return model.StopByServerLost, true
		}
		return model.StopNotStopped, false
	}
	*fails = 0
	return reason, reason != model.StopNotStopped
}

// read takes what the buffer holds past the mark. Whose session it is gets
// checked after the poll: checked before, a session handed over between the
// two calls would put the next owner's statements in this trace. An error
// from either call leaves the mark alone, so the next read sees it all again.
func (m *Manager) read(ctx context.Context, r *run) (model.StopReason, error) {
	rows, prog, err := m.src.PollCapture(ctx, r.handle, r.mark)
	if err != nil {
		return model.StopNotStopped, err
	}
	login, ok, err := m.src.WatchedSession(ctx, r.handle.SessionID)
	if err != nil {
		return model.StopNotStopped, err
	}
	if ok && !login.Equal(r.login) {
		// Nothing separates the two owners in what was just read.
		r.unknown = r.unknown || len(rows) > 0
		return model.StopBySessionReused, nil
	}
	m.record(r, rows, prog)
	if !ok {
		return model.StopBySessionGone, nil
	}
	return model.StopNotStopped, nil
}

func (m *Manager) record(r *run, rows []model.CapturedStatement, prog model.CaptureProgress) {
	// Seen, never Total: on a truncated read Total steps over the tail the
	// document could not carry, and nothing comes back for it.
	r.mark = prog.Seen
	for _, s := range rows {
		r.write(eventRecord{Record: "event", CapturedStatement: s})
	}
	r.statements += len(rows)
	if prog.Missed > 0 || prog.Dropped > r.dropped {
		r.write(gapRecord{
			Record:  "gap",
			At:      time.Now(),
			Lost:    prog.Missed,
			Dropped: prog.Dropped - r.dropped,
		})
	}
	r.missed += prog.Missed
	r.dropped = prog.Dropped
	r.unknown = r.unknown || prog.Truncated
	m.publish(r, rows)
}

// publish shows what the capture has gathered, and only while it is still the
// one on screen: a drain finishing beside a capture that has already started
// must not write into it.
func (m *Manager) publish(r *run, rows []model.CapturedStatement) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.shown != r {
		return
	}
	m.rows = append(m.rows, rows...)
	if len(m.rows) > recentKept {
		m.rows = append([]model.CapturedStatement(nil), m.rows[len(m.rows)-recentKept:]...)
	}
	m.st.Statements = r.statements
	m.st.Missed = r.missed
	m.st.Dropped = r.dropped
	m.st.Unknown = r.unknown
	if r.writeErr != nil {
		m.st.WriteError = r.writeErr.Error()
	}
}

// lastRead collects what arrived since the last poll, which the DROP that
// follows would destroy. The event session is still running, and reading its
// target makes the server deliver what it had not dispatched yet.
func (m *Manager) lastRead(r *run) {
	m.mu.Lock()
	reason := r.reason
	m.mu.Unlock()

	switch reason {
	case model.StopBySessionGone, model.StopBySessionReused:
		return // the read that found this out was the last one
	case model.StopByServerLost:
		r.unknown = true
		return
	}
	// Not the drain's context, which is what was just cancelled.
	ctx, cancel := context.WithTimeout(context.Background(), lastReadTimeout)
	defer cancel()
	if _, err := m.read(ctx, r); err != nil {
		r.unknown = true
	}
}

func (m *Manager) finish(r *run) {
	m.mu.Lock()
	reason := r.reason
	m.mu.Unlock()

	r.write(endRecord{
		Record:     "end",
		At:         time.Now(),
		Reason:     reason.String(),
		Statements: r.statements,
		Missed:     r.missed,
		Dropped:    r.dropped,
		Unknown:    r.unknown,
	})
	if err := r.file.Close(); err != nil && r.writeErr == nil {
		r.writeErr = err
	}
	m.publish(r, nil)
}

// The record field, not kind: the statement already spends kind on batch
// versus rpc, and two keys of one name in a flat object are not a parse
// error but something worse, a decoder keeping the last of them.
type headerRecord struct {
	Record    string `json:"record"`
	Version   string `json:"version"`
	Instance  string `json:"instance"`
	SessionID int64  `json:"session_id"`
	// LoginTime is what the capture will watch for a change: a pooled reset
	// moves it, and the statements after that belong to somebody else.
	LoginTime    time.Time `json:"login_time"`
	EventSession string    `json:"event_session"`
	StartedAt    time.Time `json:"started_at"`
}

// The embedded statement flattens into the same object, so a line stays one
// self-describing record.
type eventRecord struct {
	Record string `json:"record"`
	model.CapturedStatement
}

// Two losses, never collapsed: lost passed through the buffer between two
// reads, dropped never reached it.
type gapRecord struct {
	Record  string    `json:"record"`
	At      time.Time `json:"at"`
	Lost    int64     `json:"lost,omitempty"`
	Dropped int64     `json:"dropped,omitempty"`
}

type endRecord struct {
	Record     string    `json:"record"`
	At         time.Time `json:"at"`
	Reason     string    `json:"reason"`
	Statements int       `json:"statements"`
	Missed     int64     `json:"missed"`
	Dropped    int64     `json:"dropped"`
	Unknown    bool      `json:"unknown"`
}

// write keeps going after a write error: the trace is a by-product, and
// losing the capture over a full disk would cost the user the session too.
// The first error is kept, so the state can say the file is not whole.
func (r *run) write(v any) {
	if err := r.enc.Encode(v); err != nil && r.writeErr == nil {
		r.writeErr = err
	}
}

// runningName is the source's name for the capture this manager is running,
// or the empty string when it is running none.
func (m *Manager) runningName() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.run == nil {
		return ""
	}
	return m.run.handle.Name
}
