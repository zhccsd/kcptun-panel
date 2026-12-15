package api

import (
	"net/http"

	"kcptun-panel/service/node"
)

type overviewInfo struct {
	ServiceVersion  string `json:"service_version"`
	VersionCount    int    `json:"version_count"`
	NodeCount       int    `json:"node_count"`
	EnabledCount    int    `json:"enabled_count"`
	RunningCount    int    `json:"running_count"`
	StoppedCount    int    `json:"stopped_count"`
	RestartingCount int    `json:"restarting_count"`
	ErrorCount      int    `json:"error_count"`
}

func handleOverview(deps Deps) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		nodes := deps.Manager.List()
		info := overviewInfo{
			ServiceVersion: deps.Version,
			VersionCount:   len(deps.Store.ListVersions()),
			NodeCount:      len(nodes),
		}
		for _, n := range nodes {
			if n.Enable {
				info.EnabledCount++
			}
			switch n.Status {
			case node.StatusRunning:
				info.RunningCount++
			case node.StatusRestarting:
				info.RestartingCount++
			case node.StatusError:
				info.ErrorCount++
			default:
				info.StoppedCount++
			}
		}
		writeJSON(w, http.StatusOK, info)
	}
}
