package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"kcptun-panel/service/store"
)

type apiError struct {
	Error string `json:"error"`
}

type addNodeRequest struct {
	Name       string `json:"name"`
	Remark     string `json:"remark"`
	VersionID  string `json:"version_id"`
	LocalPort  string `json:"local_port"`
	RemoteHost string `json:"remote_host"`
	RemotePort string `json:"remote_port"`
	Key        string `json:"key"`
	Mode       string `json:"mode"`
	Enable     bool   `json:"enable"`
}

func writeAPIError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, apiError{Error: err.Error()})
}

func writeNodeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, store.ErrNodeNotFound):
		status = http.StatusNotFound
	case errors.Is(err, store.ErrDuplicateNodeName):
		status = http.StatusConflict
	}
	writeAPIError(w, status, err)
}

func validatePort(port string) error {
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return fmt.Errorf("端口无效: %s", port)
	}
	return nil
}

func validateNodeInput(n *store.Node, st *store.Store) error {
	if n.Name == "" {
		return errors.New("请填写节点名称")
	}
	if len([]rune(n.Name)) > 64 {
		return errors.New("节点名称过长")
	}
	if len([]rune(n.Remark)) > 256 {
		return errors.New("备注过长")
	}
	if n.VersionID == "" {
		return errors.New("请选择版本")
	}
	if _, ok := st.VersionByID(n.VersionID); !ok {
		return errors.New("所选版本不存在，请先在版本管理中添加")
	}
	if n.LocalPort == "" {
		return errors.New("请填写本地端口")
	}
	if err := validatePort(n.LocalPort); err != nil {
		return fmt.Errorf("本地端口: %w", err)
	}
	if n.RemoteHost == "" {
		return errors.New("请填写远程地址")
	}
	if strings.ContainsAny(n.RemoteHost, " \t\r\n") {
		return errors.New("远程地址不能包含空格")
	}
	if n.RemotePort == "" {
		return errors.New("请填写远程端口")
	}
	if err := validatePort(n.RemotePort); err != nil {
		return fmt.Errorf("远程端口: %w", err)
	}
	if n.Key == "" {
		return errors.New("请填写密钥")
	}
	if n.Mode == "" {
		n.Mode = "fast2"
	}
	switch n.Mode {
	case "fast3", "fast2", "fast", "normal", "manual":
	default:
		return fmt.Errorf("不支持的模式: %s", n.Mode)
	}
	return nil
}

func handleListNodes(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, deps.Manager.List())
	}
}

func nodeFromRequest(req addNodeRequest) store.Node {
	return store.Node{
		Name:       strings.TrimSpace(req.Name),
		Remark:     strings.TrimSpace(req.Remark),
		VersionID:  strings.TrimSpace(req.VersionID),
		LocalPort:  strings.TrimSpace(req.LocalPort),
		RemoteHost: strings.TrimSpace(req.RemoteHost),
		RemotePort: strings.TrimSpace(req.RemotePort),
		Key:        strings.TrimSpace(req.Key),
		Mode:       strings.TrimSpace(req.Mode),
		Enable:     req.Enable,
	}
}

func handleAddNode(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req addNodeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, errors.New("无效的请求"))
			return
		}
		n := nodeFromRequest(req)
		if err := validateNodeInput(&n, deps.Store); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		created, err := deps.Store.AddNode(n)
		if err != nil {
			writeNodeError(w, err)
			return
		}
		if created.Enable {
			if err := deps.Manager.Start(created.ID); err != nil {
				log.Printf("start node %s (%s): %v", created.Name, created.ID, err)
			}
		}
		info, _ := deps.Manager.Info(created.ID)
		writeJSON(w, http.StatusCreated, info)
	}
}

func handleUpdateNode(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req addNodeRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
			writeAPIError(w, http.StatusBadRequest, errors.New("无效的请求"))
			return
		}
		n := nodeFromRequest(req)
		if err := validateNodeInput(&n, deps.Store); err != nil {
			writeAPIError(w, http.StatusBadRequest, err)
			return
		}
		info, err := deps.Manager.Update(r.PathValue("id"), n)
		if err != nil {
			writeNodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, info)
	}
}

func handleDeleteNode(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := deps.Manager.Delete(r.PathValue("id")); err != nil {
			writeNodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleStartNode(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := deps.Manager.Start(r.PathValue("id")); err != nil {
			writeNodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}

func handleStopNode(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := deps.Manager.Stop(r.PathValue("id")); err != nil {
			writeNodeError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	}
}
