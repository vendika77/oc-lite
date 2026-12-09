package api

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"oc-lite/internal/kube"
)

func (s *Server) handleListWorkloadPods(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	pods, err := client.ListWorkloadPods(r.Context(), kind, namespace, name)
	if err != nil {
		writeClientError(w, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"kind":      kind,
		"namespace": namespace,
		"name":      name,
		"pods":      pods,
	})
}

func (s *Server) handleGetPodOverview(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.GetPodOverview(r.Context(), namespace, name)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdateYAML(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req struct {
		YAML string `json:"yaml"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.UpdateResourceYAML(r.Context(), kind, namespace, name, req.YAML)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdateConfigMapData(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req struct {
		Data map[string]string `json:"data"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}
	if req.Data == nil {
		req.Data = map[string]string{}
	}

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.UpdateConfigMapData(r.Context(), namespace, name, req.Data)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleUpdateSecretData(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	var req struct {
		Entries    map[string]string `json:"entries"`
		RemoveKeys []string          `json:"removeKeys"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.UpdateSecretData(r.Context(), namespace, name, req.Entries, req.RemoveKeys)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// handleStreamWorkloadLogs multiplexes live SSE logs from all pods belonging to a workload.
func (s *Server) handleStreamWorkloadLogs(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	q := r.URL.Query()

	client, _, err := s.manager.GetClient(q.Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	tailLines := 100
	if tl := strings.TrimSpace(q.Get("tailLines")); tl != "" {
		if parsed, convErr := strconv.Atoi(tl); convErr == nil && parsed > 0 && parsed <= 2000 {
			tailLines = parsed
		}
	}
	follow := q.Get("follow") != "false"
	timestamps := q.Get("timestamps") != "false"
	onlyPod := strings.TrimSpace(q.Get("pod"))
	onlyContainer := strings.TrimSpace(q.Get("container"))

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	flusher, _ := w.(http.Flusher)

	pods, err := client.ListWorkloadPods(r.Context(), kind, namespace, name)
	if err != nil {
		w.WriteHeader(http.StatusOK)
		var apiErr *kube.APIError
		if errors.As(err, &apiErr) {
			writeSSEEvent(w, "error", apiErr)
		} else {
			writeSSEEvent(w, "error", map[string]any{"message": err.Error()})
		}
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	// Filter to selected pod if requested and cap at 20 pods for safety.
	selected := make([]kube.PodItem, 0, len(pods))
	for _, p := range pods {
		if onlyPod != "" && p.Name != onlyPod {
			continue
		}
		selected = append(selected, p)
		if len(selected) >= 20 {
			break
		}
	}

	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")

	type podMetaSummary struct {
		Name       string   `json:"name"`
		Status     string   `json:"status"`
		Containers []string `json:"containers"`
	}
	metaPods := make([]podMetaSummary, 0, len(pods))
	for _, p := range pods {
		cnames := make([]string, 0, len(p.Containers))
		for _, c := range p.Containers {
			if !c.IsInit {
				cnames = append(cnames, c.Name)
			}
		}
		metaPods = append(metaPods, podMetaSummary{
			Name:       p.Name,
			Status:     p.Status,
			Containers: cnames,
		})
	}
	writeSSEEvent(w, "meta", map[string]any{"pods": metaPods})
	if flusher != nil {
		flusher.Flush()
	}

	if len(selected) == 0 {
		writeSSEEvent(w, "done", map[string]any{"eof": true, "message": "No pods found for this workload"})
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	type aggEntry struct {
		Pod       string `json:"pod"`
		Container string `json:"container"`
		Line      string `json:"line"`
	}

	streamCtx, cancel := context.WithCancel(r.Context())
	defer cancel()

	entryCh := make(chan aggEntry, 512)
	var wg sync.WaitGroup

	for _, pod := range selected {
		targetContainers := make([]string, 0, len(pod.Containers))
		for _, c := range pod.Containers {
			if c.IsInit {
				continue
			}
			if onlyContainer != "" && c.Name != onlyContainer {
				continue
			}
			targetContainers = append(targetContainers, c.Name)
		}
		if len(targetContainers) == 0 {
			if onlyContainer != "" {
				targetContainers = append(targetContainers, onlyContainer)
			} else {
				targetContainers = append(targetContainers, "")
			}
		}

		for _, cname := range targetContainers {
			wg.Add(1)
			go func(podName, containerName string) {
				defer wg.Done()
				resp, streamErr := client.StreamPodLogs(streamCtx, namespace, podName, kube.LogOptions{
					Container:  containerName,
					TailLines:  tailLines,
					Follow:     follow,
					Timestamps: timestamps,
				})
				if streamErr != nil {
					if streamCtx.Err() == nil {
						select {
						case entryCh <- aggEntry{
							Pod:       podName,
							Container: containerName,
							Line:      fmt.Sprintf("[stream warning] %v", streamErr),
						}:
						case <-streamCtx.Done():
						}
					}
					return
				}
				defer resp.Body.Close()

				scanner := bufio.NewScanner(resp.Body)
				scanner.Buffer(make([]byte, 64*1024), 1024*1024)
				for scanner.Scan() {
					select {
					case entryCh <- aggEntry{
						Pod:       podName,
						Container: containerName,
						Line:      truncateLogLine(scanner.Text()),
					}:
					case <-streamCtx.Done():
						return
					}
				}
			}(pod.Name, cname)
		}
	}

	go func() {
		wg.Wait()
		close(entryCh)
	}()

	const maxBatchSize = 64
	batch := make([]aggEntry, 0, maxBatchSize)
	flushTicker := time.NewTicker(40 * time.Millisecond)
	defer flushTicker.Stop()
	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	flushBatch := func() {
		if len(batch) == 0 {
			return
		}
		if len(batch) == 1 {
			writeSSEEvent(w, "log", batch[0])
		} else {
			writeSSEEvent(w, "log", map[string]any{"entries": batch})
		}
		if flusher != nil {
			flusher.Flush()
		}
		batch = batch[:0]
	}

loop:
	for {
		select {
		case entry, ok := <-entryCh:
			if !ok {
				flushBatch()
				break loop
			}
			batch = append(batch, entry)
			if len(batch) >= maxBatchSize {
				flushBatch()
			}
		case <-flushTicker.C:
			flushBatch()
		case <-pingTicker.C:
			fmt.Fprint(w, ": ping\n\n")
			if flusher != nil {
				flusher.Flush()
			}
		case <-r.Context().Done():
			return
		}
	}

	if r.Context().Err() == nil {
		writeSSEEvent(w, "done", map[string]any{"eof": true})
		if flusher != nil {
			flusher.Flush()
		}
	}
}
