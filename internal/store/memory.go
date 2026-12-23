package store

import (
	"context"
	"sync"

	"github.com/akzhol/saqbol/internal/detector"
)

// Memory is an in-memory Storage for the local dev server and tests.
type Memory struct {
	mu       sync.Mutex
	checks   map[string]*Check
	cache    map[string]*detector.Result
	stats    map[string]int
	phones   map[string]int
	reported map[string]bool
}

func NewMemory() *Memory {
	return &Memory{checks: map[string]*Check{}, cache: map[string]*detector.Result{}, stats: map[string]int{}, phones: map[string]int{}, reported: map[string]bool{}}
}

func (m *Memory) PutCheck(_ context.Context, c *Check) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.checks[c.ID] = c
	return nil
}

func (m *Memory) GetCheck(_ context.Context, id string) (*Check, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c, ok := m.checks[id]; ok {
		return c, nil
	}
	return nil, ErrNotFound
}

func (m *Memory) GetCache(_ context.Context, h string) (*detector.Result, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r, ok := m.cache[h]; ok {
		return r, nil
	}
	return nil, ErrNotFound
}

func (m *Memory) PutCache(_ context.Context, h string, r *detector.Result) error {
	if r.Mode != "hybrid" {
		return nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cache[h] = r
	return nil
}

func (m *Memory) Count(_ context.Context, fields ...string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, f := range fields {
		m.stats[f]++
	}
	return nil
}

func (m *Memory) Stats(context.Context) (map[string]int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]int{}
	for k, v := range m.stats {
		out[k] = v
	}
	return out, nil
}

func (m *Memory) PhoneReports(_ context.Context, h string) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.phones[h], nil
}

func (m *Memory) AddPhoneReport(_ context.Context, h, reporter string) (bool, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	k := h + "#" + reporter
	if m.reported[k] {
		return false, m.phones[h], nil
	}
	m.reported[k] = true
	m.phones[h]++
	return true, m.phones[h], nil
}
