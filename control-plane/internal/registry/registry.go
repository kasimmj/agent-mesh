// Package registry tracks the live agents in the mesh.
package registry

import (
	"sync"
	"time"
)

// AgentInfo describes a registered agent.
type AgentInfo struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Capabilities []string          `json:"capabilities"`
	Models       []string          `json:"models"`
	Metadata     map[string]string `json:"metadata,omitempty"`
	LastSeen     time.Time         `json:"last_seen"`
}

// Registry is the live agent directory.
type Registry struct {
	mu     sync.RWMutex
	agents map[string]*AgentInfo
}

// New returns an empty registry.
func New() *Registry {
	return &Registry{agents: map[string]*AgentInfo{}}
}

// Heartbeat registers or refreshes an agent.
func (r *Registry) Heartbeat(info AgentInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	info.LastSeen = time.Now()
	r.agents[info.Name] = &info
}

// Get fetches an agent by name.
func (r *Registry) Get(name string) (*AgentInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	a, ok := r.agents[name]
	return a, ok
}

// All returns a snapshot of all live agents.
func (r *Registry) All() []*AgentInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*AgentInfo, 0, len(r.agents))
	for _, a := range r.agents {
		out = append(out, a)
	}
	return out
}

// PruneStale removes agents not seen within ttl.
func (r *Registry) PruneStale(ttl time.Duration) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	cutoff := time.Now().Add(-ttl)
	removed := 0
	for name, a := range r.agents {
		if a.LastSeen.Before(cutoff) {
			delete(r.agents, name)
			removed++
		}
	}
	return removed
}
