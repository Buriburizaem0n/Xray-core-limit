package stats

import (
	"sync"
	"sync/atomic"
	"time"
)

const (
	localhostIPv4 = "127.0.0.1"
	localhostIPv6 = "::1"
)

type ipEntry struct {
	refCount int
	lastSeen int64
}

// OnlineMap is a refcount-based implementation of stats.OnlineMap.
// IPs are tracked by reference counting: AddIP increments, RemoveIP decrements.
// An IP is removed from the map when its reference count reaches zero.
type onlineMapImpl struct {
	entries map[string]ipEntry
	access  sync.Mutex
	count   atomic.Int64
	maxIPs  int
}

// NewOnlineMap creates a new OnlineMap instance.
func NewOnlineMap() *onlineMapImpl {
	return &onlineMapImpl{
		entries: make(map[string]ipEntry),
	}
}

// AddIP implements stats.OnlineMap.
func (om *onlineMapImpl) AddIP(ip string) {
	if ip == localhostIPv4 || ip == localhostIPv6 {
		return
	}
	now := time.Now().Unix()
	om.access.Lock()
	defer om.access.Unlock()
	if e, ok := om.entries[ip]; ok {
		e.refCount++
		e.lastSeen = now
		om.entries[ip] = e
	} else {
		om.entries[ip] = ipEntry{
			refCount: 1,
			lastSeen: now,
		}
		om.count.Add(1)
	}
}

// TryAddIP atomically checks if an IP can be added and adds it if allowed.
func (om *onlineMapImpl) TryAddIP(ip string) bool {
	if ip == localhostIPv4 || ip == localhostIPv6 {
		return true
	}

	om.access.Lock()
	defer om.access.Unlock()

	if e, ok := om.entries[ip]; ok {
		e.refCount++
		e.lastSeen = time.Now().Unix()
		om.entries[ip] = e
		return true
	}

	if om.maxIPs > 0 && len(om.entries) >= om.maxIPs {
		return false
	}

	om.entries[ip] = ipEntry{
		refCount: 1,
		lastSeen: time.Now().Unix(),
	}
	om.count.Add(1)
	return true
}

// SetMaxIPs sets the maximum concurrent IPs allowed.
func (om *onlineMapImpl) SetMaxIPs(max int) {
	om.access.Lock()
	defer om.access.Unlock()
	om.maxIPs = max
}

// RemoveIP implements stats.OnlineMap.
func (om *onlineMapImpl) RemoveIP(ip string) {
	om.access.Lock()
	defer om.access.Unlock()
	e, ok := om.entries[ip]
	if !ok {
		return
	}
	e.refCount--
	if e.refCount <= 0 {
		delete(om.entries, ip)
		om.count.Add(-1)
	} else {
		om.entries[ip] = e
	}
}

// Count implements stats.OnlineMap.
func (om *onlineMapImpl) Count() int {
	return int(om.count.Load())
}

// List implements stats.OnlineMap.
func (om *onlineMapImpl) List() []string {
	om.access.Lock()
	defer om.access.Unlock()
	ips := make([]string, 0, len(om.entries))
	for ip := range om.entries {
		ips = append(ips, ip)
	}
	return ips
}

// ForEach calls fn for each online IP. If fn returns false, iteration stops.
func (om *onlineMapImpl) ForEach(fn func(string, int64) bool) {
	om.access.Lock()
	defer om.access.Unlock()
	for ip, e := range om.entries {
		if !fn(ip, e.lastSeen) {
			break
		}
	}
}
