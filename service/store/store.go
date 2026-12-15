package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Version struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Remark  string    `json:"remark"`
	Version string    `json:"version"`
	Path    string    `json:"path"`
	AddedAt time.Time `json:"added_at"`
}

type Node struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Remark     string    `json:"remark"`
	VersionID  string    `json:"version_id"`
	LocalPort  string    `json:"local_port"`
	RemoteHost string    `json:"remote_host"`
	RemotePort string    `json:"remote_port"`
	Key        string    `json:"key"`
	Mode       string    `json:"mode"`
	Enable     bool      `json:"enable"`
	CreatedAt  time.Time `json:"created_at"`
}

type Config struct {
	KcptunVersions []Version `json:"kcptun_versions"`
	Nodes          []Node    `json:"nodes"`
}

type Store struct {
	mu     sync.RWMutex
	path   string
	config Config
}

// BaseDir returns the directory containing the running executable,
// so data files are colocated with the binary regardless of the working directory (e.g. under systemd).
func BaseDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Dir(exe), nil
}

func DefaultPath() (string, error) {
	dir, err := BaseDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "config.json"), nil
}

func Load(path string) (*Store, error) {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return s, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(data, &s.config); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) ListVersions() []Version {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Version, len(s.config.KcptunVersions))
	copy(out, s.config.KcptunVersions)
	return out
}

var (
	ErrDuplicateVersion = errors.New("该路径已添加")
	ErrVersionNotFound  = errors.New("版本不存在")
)

func (s *Store) AddVersion(v Version) (Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.config.KcptunVersions {
		if filepath.Clean(existing.Path) == filepath.Clean(v.Path) {
			return Version{}, ErrDuplicateVersion
		}
	}
	if v.ID == "" {
		v.ID = newID()
	}
	if v.AddedAt.IsZero() {
		v.AddedAt = time.Now()
	}
	s.config.KcptunVersions = append(s.config.KcptunVersions, v)
	if err := s.saveLocked(); err != nil {
		s.config.KcptunVersions = s.config.KcptunVersions[:len(s.config.KcptunVersions)-1]
		return Version{}, err
	}
	return v, nil
}

func (s *Store) UpdateVersion(v Version) (Version, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, existing := range s.config.KcptunVersions {
		if existing.ID == v.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Version{}, ErrVersionNotFound
	}
	for i, existing := range s.config.KcptunVersions {
		if i != idx && filepath.Clean(existing.Path) == filepath.Clean(v.Path) {
			return Version{}, ErrDuplicateVersion
		}
	}
	old := s.config.KcptunVersions[idx]
	v.AddedAt = old.AddedAt
	s.config.KcptunVersions[idx] = v
	if err := s.saveLocked(); err != nil {
		s.config.KcptunVersions[idx] = old
		return Version{}, err
	}
	return v, nil
}

func (s *Store) saveLocked() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.config, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) VersionByID(id string) (Version, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.config.KcptunVersions {
		if v.ID == id {
			return v, true
		}
	}
	return Version{}, false
}

var (
	ErrNodeNotFound      = errors.New("节点不存在")
	ErrDuplicateNodeName = errors.New("节点名称已存在")
)

func (s *Store) ListNodes() []Node {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Node, len(s.config.Nodes))
	copy(out, s.config.Nodes)
	return out
}

func (s *Store) GetNode(id string) (Node, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, n := range s.config.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return Node{}, false
}

func newID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (s *Store) AddNode(n Node) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, existing := range s.config.Nodes {
		if existing.Name == n.Name {
			return Node{}, ErrDuplicateNodeName
		}
	}
	if n.ID == "" {
		n.ID = newID()
	}
	if n.CreatedAt.IsZero() {
		n.CreatedAt = time.Now()
	}
	s.config.Nodes = append(s.config.Nodes, n)
	if err := s.saveLocked(); err != nil {
		s.config.Nodes = s.config.Nodes[:len(s.config.Nodes)-1]
		return Node{}, err
	}
	return n, nil
}

func (s *Store) UpdateNode(n Node) (Node, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, existing := range s.config.Nodes {
		if existing.ID == n.ID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return Node{}, ErrNodeNotFound
	}
	for i, existing := range s.config.Nodes {
		if i != idx && existing.Name == n.Name {
			return Node{}, ErrDuplicateNodeName
		}
	}
	old := s.config.Nodes[idx]
	n.CreatedAt = old.CreatedAt
	s.config.Nodes[idx] = n
	if err := s.saveLocked(); err != nil {
		s.config.Nodes[idx] = old
		return Node{}, err
	}
	return n, nil
}

func (s *Store) DeleteNode(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := -1
	for i, n := range s.config.Nodes {
		if n.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrNodeNotFound
	}
	removed := s.config.Nodes[idx]
	s.config.Nodes = append(s.config.Nodes[:idx], s.config.Nodes[idx+1:]...)
	if err := s.saveLocked(); err != nil {
		s.config.Nodes = append(s.config.Nodes, Node{})
		copy(s.config.Nodes[idx+1:], s.config.Nodes[idx:])
		s.config.Nodes[idx] = removed
		return err
	}
	return nil
}
