package workspace

import (
	"slices"
	"sync"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

// Manager coordinates multiple open repository projects, their active selection, and op_heads watchers.
type Manager struct {
	mu      sync.RWMutex
	factory WatcherFactory
	order   []string
	byID    map[string]*Project
	active  string
}

// NewManager creates a Manager using factory for repository op_heads watching (nil disables watching).
func NewManager(factory WatcherFactory) *Manager {
	return &Manager{
		factory: factory,
		byID:    make(map[string]*Project),
	}
}

// Open registers (or activates if already open) entry and starts its op_heads watcher.
// It returns the Project and whether it was newly added.
func (m *Manager) Open(entry config.ProjectEntry, runner jj.Runner, onOpChanged func(project *Project, newOpID string)) (*Project, bool) {
	m.mu.Lock()
	if existing, ok := m.byID[entry.ID]; ok {
		m.active = entry.ID
		m.mu.Unlock()
		return existing, false
	}

	proj := NewProject(entry, runner)
	m.byID[entry.ID] = proj
	m.order = append(m.order, entry.ID)
	m.active = entry.ID
	factory := m.factory
	m.mu.Unlock()

	if factory != nil {
		_ = proj.StartWatch(factory, func(id, opID string) {
			if onOpChanged != nil && m.Get(id) == proj {
				onOpChanged(proj, opID)
			}
		})
		if m.Get(entry.ID) != proj {
			proj.StopWatch()
		}
	}
	return proj, true
}

// SetActive switches the active project to id if open.
func (m *Manager) SetActive(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[id]; !ok {
		return false
	}
	m.active = id
	return true
}

// Close stops watching id, removes it from the open tab list, and returns the new active project ID.
func (m *Manager) Close(id string) string {
	m.mu.Lock()
	proj, ok := m.byID[id]
	if !ok {
		active := m.active
		m.mu.Unlock()
		return active
	}
	delete(m.byID, id)
	idx := slices.Index(m.order, id)
	if idx >= 0 {
		m.order = append(m.order[:idx], m.order[idx+1:]...)
	}
	if m.active == id {
		if len(m.order) == 0 {
			m.active = ""
		} else if idx >= 0 && idx < len(m.order) {
			m.active = m.order[idx]
		} else {
			m.active = m.order[len(m.order)-1]
		}
	}
	nextActive := m.active
	m.mu.Unlock()

	proj.StopWatch()
	return nextActive
}

// CloseAll stops watchers for all open projects.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*Project, 0, len(m.byID))
	for _, p := range m.byID {
		all = append(all, p)
	}
	m.byID = make(map[string]*Project)
	m.order = nil
	m.active = ""
	m.mu.Unlock()

	for _, p := range all {
		p.StopWatch()
	}
}

// Active returns the currently active Project, or nil if none.
func (m *Manager) Active() *Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.byID[m.active]
}

// Get returns the open Project with id, or nil if not open.
func (m *Manager) Get(id string) *Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.byID[id]
}

// List returns all open projects in tab order.
func (m *Manager) List() []*Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Project, 0, len(m.order))
	for _, id := range m.order {
		if p := m.byID[id]; p != nil {
			out = append(out, p)
		}
	}
	return out
}
