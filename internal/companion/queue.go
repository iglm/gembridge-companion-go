// Package companion implements the mission-queue core of the GemBridge
// companion in Go: missions with explicit states, leases with heartbeat,
// coded blockers, evidence requirements and a verifier that must differ
// from the producer. It uses only the standard library.
package companion

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Status is the lifecycle state of a mission.
type Status string

const (
	StatusReady      Status = "lista"
	StatusInProgress Status = "en_curso"
	StatusBlocked    Status = "bloqueada"
	StatusVerifying  Status = "verificacion"
	StatusDone       Status = "terminada"
)

// Size is the S/M/L sizing used to order the queue.
type Size string

const (
	SizeS Size = "S"
	SizeM Size = "M"
	SizeL Size = "L"
)

func (s Size) rank() int {
	switch s {
	case SizeS:
		return 0
	case SizeM:
		return 1
	default:
		return 2
	}
}

// Mission is one unit of work in the queue.
type Mission struct {
	ID          string
	Title       string
	Size        Size
	Status      Status
	Assignee    string
	Producer    string
	Verifier    string
	BlockerCode string
	Evidence    []string
	CreatedAt   time.Time
	LeaseUntil  time.Time
	HeartbeatAt time.Time
}

var (
	ErrNotFound         = errors.New("mission not found")
	ErrDuplicate        = errors.New("mission id already exists")
	ErrInvalidState     = errors.New("invalid state transition")
	ErrLeaseHeld        = errors.New("mission lease held by another agent")
	ErrSameVerifier     = errors.New("verifier must differ from producer")
	ErrEvidenceRequired = errors.New("evidence is required to complete a mission")
	ErrBlockerRequired  = errors.New("a coded blocker (B-*) is required")
)

// Queue is a concurrency-safe in-memory mission queue. Persistence and
// transport (MCP, HTTP) live in outer layers, mirroring the Python
// companion where the queue rules are separate from the server.
type Queue struct {
	mu       sync.Mutex
	missions map[string]*Mission
	now      func() time.Time
}

// NewQueue returns an empty queue using the real clock.
func NewQueue() *Queue {
	return &Queue{missions: make(map[string]*Mission), now: time.Now}
}

// Create adds a mission in StatusReady.
func (q *Queue) Create(id, title string, size Size) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if _, ok := q.missions[id]; ok {
		return Mission{}, ErrDuplicate
	}
	m := &Mission{ID: id, Title: title, Size: size, Status: StatusReady, CreatedAt: q.now()}
	q.missions[id] = m
	return *m, nil
}

// Claim assigns a ready mission to an agent with a lease.
func (q *Queue) Claim(id, agent string, lease time.Duration) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	now := q.now()
	if m.Status == StatusInProgress && m.Assignee != agent && now.Before(m.LeaseUntil) {
		return Mission{}, ErrLeaseHeld
	}
	if m.Status != StatusReady && m.Status != StatusInProgress {
		return Mission{}, fmt.Errorf("%w: %s -> %s", ErrInvalidState, m.Status, StatusInProgress)
	}
	m.Status = StatusInProgress
	m.Assignee = agent
	m.Producer = agent
	m.LeaseUntil = now.Add(lease)
	m.HeartbeatAt = now
	return *m, nil
}

// Heartbeat renews the lease of the agent holding the mission.
func (q *Queue) Heartbeat(id, agent string, lease time.Duration) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	if m.Status != StatusInProgress || m.Assignee != agent {
		return Mission{}, ErrLeaseHeld
	}
	now := q.now()
	m.HeartbeatAt = now
	m.LeaseUntil = now.Add(lease)
	return *m, nil
}

// Block parks a mission with a coded blocker such as B-DATOS or B-ACCESO.
func (q *Queue) Block(id, code string) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	if len(code) < 3 || code[:2] != "B-" {
		return Mission{}, ErrBlockerRequired
	}
	if m.Status == StatusDone {
		return Mission{}, fmt.Errorf("%w: %s -> %s", ErrInvalidState, m.Status, StatusBlocked)
	}
	m.Status = StatusBlocked
	m.BlockerCode = code
	return *m, nil
}

// SubmitForVerification moves an in-progress mission to verification with
// at least one piece of evidence (path, hash, link or test result).
func (q *Queue) SubmitForVerification(id string, evidence []string) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	if m.Status != StatusInProgress {
		return Mission{}, fmt.Errorf("%w: %s -> %s", ErrInvalidState, m.Status, StatusVerifying)
	}
	if len(evidence) == 0 {
		return Mission{}, ErrEvidenceRequired
	}
	m.Evidence = append([]string(nil), evidence...)
	m.Status = StatusVerifying
	return *m, nil
}

// Verify closes a mission. The verifier must differ from the producer:
// whoever produces never approves their own work.
func (q *Queue) Verify(id, verifier string, approved bool) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	if m.Status != StatusVerifying {
		return Mission{}, fmt.Errorf("%w: %s -> %s", ErrInvalidState, m.Status, StatusDone)
	}
	if verifier == m.Producer {
		return Mission{}, ErrSameVerifier
	}
	m.Verifier = verifier
	if approved {
		m.Status = StatusDone
	} else {
		m.Status = StatusReady
		m.Assignee = ""
	}
	return *m, nil
}

// Next returns the next ready mission, smallest first (S -> M -> L),
// FIFO within the same size.
func (q *Queue) Next() (Mission, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var ready []*Mission
	for _, m := range q.missions {
		if m.Status == StatusReady {
			ready = append(ready, m)
		}
	}
	if len(ready) == 0 {
		return Mission{}, false
	}
	sort.Slice(ready, func(i, j int) bool {
		if ready[i].Size.rank() != ready[j].Size.rank() {
			return ready[i].Size.rank() < ready[j].Size.rank()
		}
		return ready[i].CreatedAt.Before(ready[j].CreatedAt)
	})
	return *ready[0], true
}

// Get returns a copy of one mission.
func (q *Queue) Get(id string) (Mission, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	m, ok := q.missions[id]
	if !ok {
		return Mission{}, ErrNotFound
	}
	return *m, nil
}
