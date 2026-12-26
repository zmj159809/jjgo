package workspace

import (
	"slices"
	"sync"

	"jjgo/internal/config"
	"jjgo/internal/jj"
)

// Manager 协调多个已打开的仓库项目、当前活动项选择及 op_heads 文件监听。
type Manager struct {
	mu      sync.RWMutex
	factory WatcherFactory
	order   []string
	byID    map[string]*Project
	active  string
}

// NewManager 使用 factory 创建负责监听仓库 op_heads 的 Manager（传 nil 表示禁用监听）。
func NewManager(factory WatcherFactory) *Manager {
	return &Manager{
		factory: factory,
		byID:    make(map[string]*Project),
	}
}

// Open 注册（若已打开则直接激活）entry 并启动其 op_heads 监听。
// 返回对应的 Project 以及本次是否为新打开。
// 监听回调与 StopWatch 校验均在锁外执行，避免与 Close/Open 竞态产生死锁或幽灵通知。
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

// SetActive 若 id 已打开，则将其设为当前活动项目。
func (m *Manager) SetActive(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.byID[id]; !ok {
		return false
	}
	m.active = id
	return true
}

// Close 停止监听 id，将其从打开标签页列表移除，并返回新的活动项目 ID。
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

// CloseAll 停止所有已打开项目的监听器。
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

// Active 返回当前活动 Project；无活动项目时返回 nil。
func (m *Manager) Active() *Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.byID[m.active]
}

// Get 返回指定 id 的已打开 Project；未打开时返回 nil。
func (m *Manager) Get(id string) *Project {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.byID[id]
}

// List 按标签页顺序返回所有已打开的项目。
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
