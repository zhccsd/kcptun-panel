package node

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"kcptun-panel/service/store"
)

const (
	StatusStopped    = "stopped"
	StatusRunning    = "running"
	StatusRestarting = "restarting"
	StatusError      = "error"
)

type Info struct {
	store.Node
	Version     string `json:"version"`
	VersionName string `json:"version_name,omitempty"`
	Status      string `json:"status"`
	LastError   string `json:"last_error,omitempty"`
	Restarts    int    `json:"restarts"`
}

type nodeRuntime struct {
	node      store.Node
	cmd       *exec.Cmd
	done      chan struct{}
	status    string
	lastError string
	restarts  int
	desired   bool
	stopCh    chan struct{}
}

type trackedProcess struct {
	PID int    `json:"pid"`
	Exe string `json:"exe"`
}

type Manager struct {
	mu        sync.Mutex
	store     *store.Store
	runtimes  map[string]*nodeRuntime
	statePath string
	tracked   map[int]string
}

func NewManager(st *store.Store) *Manager {
	m := &Manager{
		store:    st,
		runtimes: make(map[string]*nodeRuntime),
		tracked:  make(map[int]string),
	}
	if dir, err := store.BaseDir(); err == nil {
		m.statePath = filepath.Join(dir, "kcptun-panel.pids.json")
	}
	return m
}

func (m *Manager) StartAll() {
	m.cleanupStale()
	for _, n := range m.store.ListNodes() {
		if !n.Enable {
			continue
		}
		if err := m.Start(n.ID); err != nil {
			log.Printf("start node %s (%s): %v", n.Name, n.ID, err)
		}
	}
}

func (m *Manager) Start(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.store.GetNode(id)
	if !ok {
		return store.ErrNodeNotFound
	}
	rt := m.runtimes[id]
	if rt == nil {
		rt = &nodeRuntime{node: n, status: StatusStopped}
		m.runtimes[id] = rt
	}
	rt.node = n
	if rt.desired {
		return nil
	}
	rt.desired = true
	rt.restarts = 0
	rt.stopCh = make(chan struct{})
	if err := m.launchLocked(rt); err != nil {
		rt.desired = false
		rt.status = StatusError
		rt.lastError = err.Error()
		close(rt.stopCh)
		rt.stopCh = nil
		return err
	}
	return nil
}

func (m *Manager) launchLocked(rt *nodeRuntime) error {
	ver, ok := m.store.VersionByID(rt.node.VersionID)
	if !ok {
		return fmt.Errorf("版本不存在: %s", rt.node.VersionID)
	}
	cmd := exec.Command(ver.Path, buildNodeArgs(rt.node)...)
	configureProcess(cmd)
	buf := &tailBuffer{max: 2048}
	cmd.Stdout = buf
	cmd.Stderr = buf
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan struct{})
	rt.cmd = cmd
	rt.done = done
	rt.status = StatusRunning
	rt.lastError = ""
	m.trackLocked(cmd, ver.Path)
	go m.supervise(rt, cmd, buf, done)
	return nil
}

func (m *Manager) supervise(rt *nodeRuntime, cmd *exec.Cmd, buf *tailBuffer, done chan struct{}) {
	err := cmd.Wait()
	close(done)
	pid := cmd.Process.Pid

	m.mu.Lock()
	m.untrackLocked(pid)
	if rt.cmd != cmd {
		m.mu.Unlock()
		return
	}
	rt.cmd = nil
	rt.done = nil
	if !rt.desired {
		rt.status = StatusStopped
		m.mu.Unlock()
		return
	}
	rt.status = StatusRestarting
	output := strings.TrimSpace(buf.String())
	if err != nil {
		if output != "" {
			rt.lastError = fmt.Sprintf("%v: %s", err, output)
		} else {
			rt.lastError = err.Error()
		}
	} else {
		rt.lastError = "进程已退出"
	}
	rt.restarts++
	delay := time.Second << min(rt.restarts-1, 4)
	stopCh := rt.stopCh
	m.mu.Unlock()

	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-stopCh:
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if !rt.desired || rt.stopCh != stopCh {
		return
	}
	if err := m.launchLocked(rt); err != nil {
		rt.desired = false
		rt.status = StatusError
		rt.lastError = err.Error()
	}
}

func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.store.GetNode(id); !ok {
		return store.ErrNodeNotFound
	}
	if rt := m.runtimes[id]; rt != nil {
		m.stopLocked(rt)
	}
	return nil
}

func (m *Manager) stopLocked(rt *nodeRuntime) {
	rt.desired = false
	if rt.stopCh != nil {
		close(rt.stopCh)
		rt.stopCh = nil
	}
	cmd := rt.cmd
	done := rt.done
	rt.cmd = nil
	rt.done = nil
	if cmd != nil {
		if cmd.Process != nil {
			m.untrackLocked(cmd.Process.Pid)
		}
		if done == nil {
			done = make(chan struct{})
			close(done)
		}
		terminateProcess(cmd, done)
	}
	rt.status = StatusStopped
	rt.lastError = ""
}

func (m *Manager) Update(id string, updated store.Node) (Info, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.store.GetNode(id); !ok {
		return Info{}, store.ErrNodeNotFound
	}
	updated.ID = id
	saved, err := m.store.UpdateNode(updated)
	if err != nil {
		return Info{}, err
	}
	rt := m.runtimes[id]
	if rt != nil {
		wasActive := rt.desired
		rt.node = saved
		if wasActive {
			m.stopLocked(rt)
			rt.desired = true
			rt.restarts = 0
			rt.stopCh = make(chan struct{})
			if err := m.launchLocked(rt); err != nil {
				rt.desired = false
				rt.status = StatusError
				rt.lastError = err.Error()
			}
		}
	}
	return m.infoLocked(saved), nil
}

func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if rt := m.runtimes[id]; rt != nil {
		m.stopLocked(rt)
		delete(m.runtimes, id)
	}
	return m.store.DeleteNode(id)
}

func (m *Manager) StopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, rt := range m.runtimes {
		m.stopLocked(rt)
	}
}

func (m *Manager) Info(id string) (Info, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	n, ok := m.store.GetNode(id)
	if !ok {
		return Info{}, false
	}
	return m.infoLocked(n), true
}

func (m *Manager) List() []Info {
	m.mu.Lock()
	defer m.mu.Unlock()
	nodes := m.store.ListNodes()
	out := make([]Info, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, m.infoLocked(n))
	}
	return out
}

func (m *Manager) infoLocked(n store.Node) Info {
	info := Info{Node: n, Status: StatusStopped}

	if ver, ok := m.store.VersionByID(n.VersionID); ok {
		info.Version = ver.Version
		info.VersionName = ver.Name
	}
	if rt := m.runtimes[n.ID]; rt != nil {
		info.Status = rt.status
		info.LastError = rt.lastError
		info.Restarts = rt.restarts
	}
	return info
}

func (m *Manager) trackLocked(cmd *exec.Cmd, exe string) {
	if cmd.Process == nil {
		return
	}
	m.tracked[cmd.Process.Pid] = exe
	m.saveTrackedLocked()
}

func (m *Manager) untrackLocked(pid int) {
	if _, ok := m.tracked[pid]; !ok {
		return
	}
	delete(m.tracked, pid)
	m.saveTrackedLocked()
}

func (m *Manager) saveTrackedLocked() {
	if m.statePath == "" {
		return
	}
	if len(m.tracked) == 0 {
		if err := os.Remove(m.statePath); err != nil && !os.IsNotExist(err) {
			log.Printf("remove pid state %s: %v", m.statePath, err)
		}
		return
	}
	entries := make([]trackedProcess, 0, len(m.tracked))
	for pid, exe := range m.tracked {
		entries = append(entries, trackedProcess{PID: pid, Exe: exe})
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].PID < entries[j].PID })
	data, err := json.Marshal(entries)
	if err != nil {
		log.Printf("marshal pid state: %v", err)
		return
	}
	tmp := m.statePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		log.Printf("write pid state %s: %v", tmp, err)
		return
	}
	if err := os.Rename(tmp, m.statePath); err != nil {
		log.Printf("rename pid state %s: %v", m.statePath, err)
	}
}

func (m *Manager) cleanupStale() {
	if m.statePath == "" {
		return
	}
	data, err := os.ReadFile(m.statePath)
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("read pid state %s: %v", m.statePath, err)
		}
		return
	}
	var entries []trackedProcess
	if err := json.Unmarshal(data, &entries); err != nil {
		log.Printf("parse pid state %s: %v", m.statePath, err)
		_ = os.Remove(m.statePath)
		return
	}
	for _, entry := range entries {
		if entry.PID <= 0 || entry.Exe == "" {
			continue
		}
		if !processMatchesExecutable(entry.PID, entry.Exe) {
			continue
		}
		log.Printf("killing stale kcptun process %d (%s)", entry.PID, entry.Exe)
		killStaleProcess(entry.PID)
		waitStaleExit(entry.PID, entry.Exe, 2*time.Second)
	}
	if err := os.Remove(m.statePath); err != nil && !os.IsNotExist(err) {
		log.Printf("remove pid state %s: %v", m.statePath, err)
	}
}

func waitStaleExit(pid int, exe string, timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for processMatchesExecutable(pid, exe) {
		if time.Now().After(deadline) {
			log.Printf("stale kcptun process %d still alive after timeout", pid)
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func buildNodeArgs(n store.Node) []string {
	return []string{
		"-l", ":" + n.LocalPort,
		"-r", net.JoinHostPort(n.RemoteHost, n.RemotePort),
		"-key", n.Key,
		"-mode", n.Mode,
	}
}

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.max {
		b.buf = b.buf[len(b.buf)-b.max:]
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(b.buf)
}
