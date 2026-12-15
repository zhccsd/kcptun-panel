package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"kcptun-panel/service/node"
	"kcptun-panel/service/store"
)

type Deps struct {
	Store   *store.Store
	Manager *node.Manager
	Version string
}

func Register(mux *http.ServeMux, deps Deps) {
	mux.HandleFunc("GET /api/overview", handleOverview(deps))

	mux.HandleFunc("GET /api/versions", handleListVersions(deps.Store))
	mux.HandleFunc("POST /api/versions", handleAddVersion(deps.Store))
	mux.HandleFunc("PUT /api/versions/{id}", handleUpdateVersion(deps.Store))
	mux.HandleFunc("POST /api/versions/test", handleTestVersion)

	mux.HandleFunc("GET /api/nodes", handleListNodes(deps))
	mux.HandleFunc("POST /api/nodes", handleAddNode(deps))
	mux.HandleFunc("PUT /api/nodes/{id}", handleUpdateNode(deps))
	mux.HandleFunc("DELETE /api/nodes/{id}", handleDeleteNode(deps))
	mux.HandleFunc("POST /api/nodes/{id}/start", handleStartNode(deps))
	mux.HandleFunc("POST /api/nodes/{id}/stop", handleStopNode(deps))
}

type versionTestResult struct {
	OK      bool   `json:"ok"`
	Version string `json:"version,omitempty"`
	Error   string `json:"error,omitempty"`
}

type versionRequest struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Remark string `json:"remark"`
}

func validateVersionInput(name, remark string) error {
	if name == "" {
		return errors.New("请填写版本名称")
	}
	if len([]rune(name)) > 64 {
		return errors.New("版本名称过长")
	}
	if len([]rune(remark)) > 256 {
		return errors.New("备注过长")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func firstLine(s string) string {
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			return line
		}
	}
	return ""
}

func testVersionBinary(rawPath string) (string, error) {
	path := strings.TrimSpace(rawPath)
	if path == "" {
		return "", errors.New("请填写二进制路径")
	}
	path = filepath.Clean(path)

	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("文件不存在: %s", path)
		}
		return "", err
	}
	if info.IsDir() {
		return "", errors.New("路径是目录，不是可执行文件")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "-v").CombinedOutput()
	if ctx.Err() == context.DeadlineExceeded {
		return "", errors.New("执行超时")
	}
	text := strings.TrimSpace(string(out))
	if err != nil {
		if text != "" {
			return "", fmt.Errorf("执行失败: %v: %s", err, firstLine(text))
		}
		return "", fmt.Errorf("执行失败: %v", err)
	}
	version := firstLine(text)
	if version == "" {
		return "", errors.New("未获取到版本信息")
	}
	return version, nil
}

func handleListVersions(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, st.ListVersions())
	}
}

func handleTestVersion(w http.ResponseWriter, r *http.Request) {
	var req versionRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, versionTestResult{Error: "无效的请求"})
		return
	}
	version, err := testVersionBinary(req.Path)
	if err != nil {
		writeJSON(w, http.StatusOK, versionTestResult{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, versionTestResult{OK: true, Version: version})
}

func handleAddVersion(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req versionRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: "无效的请求"})
			return
		}
		name := strings.TrimSpace(req.Name)
		remark := strings.TrimSpace(req.Remark)
		if err := validateVersionInput(name, remark); err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: err.Error()})
			return
		}
		version, err := testVersionBinary(req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: err.Error()})
			return
		}
		entry := store.Version{
			Name:    name,
			Remark:  remark,
			Version: version,
			Path:    filepath.Clean(strings.TrimSpace(req.Path)),
			AddedAt: time.Now(),
		}
		if _, err := st.AddVersion(entry); err != nil {
			writeVersionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, versionTestResult{OK: true, Version: version})
	}
}

func writeVersionError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, store.ErrVersionNotFound):
		status = http.StatusNotFound
	case errors.Is(err, store.ErrDuplicateVersion):
		status = http.StatusConflict
	}
	writeJSON(w, status, versionTestResult{Error: err.Error()})
}

func handleUpdateVersion(st *store.Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req versionRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: "无效的请求"})
			return
		}
		name := strings.TrimSpace(req.Name)
		remark := strings.TrimSpace(req.Remark)
		if err := validateVersionInput(name, remark); err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: err.Error()})
			return
		}
		version, err := testVersionBinary(req.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, versionTestResult{Error: err.Error()})
			return
		}
		entry := store.Version{
			ID:      r.PathValue("id"),
			Name:    name,
			Remark:  remark,
			Version: version,
			Path:    filepath.Clean(strings.TrimSpace(req.Path)),
		}
		if _, err := st.UpdateVersion(entry); err != nil {
			writeVersionError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, versionTestResult{OK: true, Version: version})
	}
}
