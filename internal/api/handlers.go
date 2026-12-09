package api

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"oc-lite/internal/kube"
)

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"demoMode": s.demoMode,
	})
}

func (s *Server) handleListContexts(w http.ResponseWriter, r *http.Request) {
	snap := s.manager.Snapshot()
	ocInfo, _ := kube.DetectLocalOCSession(r.Context())

	writeJSON(w, http.StatusOK, map[string]any{
		"contexts":        snap.Contexts,
		"currentContext":  snap.CurrentContext,
		"loadedPaths":     snap.LoadedPaths,
		"kubeconfigError": snap.KubeconfigErr,
		"localOc":         ocInfo,
		"demoMode":        s.demoMode,
	})
}

func (s *Server) handleReloadContexts(w http.ResponseWriter, r *http.Request) {
	s.manager.Reload()
	s.handleListContexts(w, r)
}

func (s *Server) handleAddOCToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            string `json:"name"`
		RawCommand      string `json:"rawCommand"`
		Server          string `json:"server"`
		Token           string `json:"token"`
		Namespace       string `json:"namespace"`
		InsecureSkipTLS bool   `json:"insecureSkipTls"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	var parsed kube.OCLoginParsed
	if strings.TrimSpace(req.RawCommand) != "" {
		var err error
		parsed, err = kube.ParseOCLoginCommand(req.RawCommand)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "InvalidCommand", err.Error())
			return
		}
		if req.Namespace != "" && parsed.Namespace == "" {
			parsed.Namespace = strings.TrimSpace(req.Namespace)
		}
		if req.InsecureSkipTLS {
			parsed.InsecureSkipTLS = true
		}
	} else {
		parsed = kube.OCLoginParsed{
			Server:          strings.TrimRight(strings.TrimSpace(req.Server), "/"),
			Token:           strings.TrimSpace(req.Token),
			Namespace:       strings.TrimSpace(req.Namespace),
			InsecureSkipTLS: req.InsecureSkipTLS,
		}
	}

	summary, err := s.manager.AddTokenSession(r.Context(), req.Name, parsed)
	if err != nil {
		writeClientError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"context": summary,
	})
}

func (s *Server) handleImportLocalOC(w http.ResponseWriter, r *http.Request) {
	parsed, err := kube.ReadLocalOCToken(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "LocalOCUnavailable", err.Error())
		return
	}

	var req struct {
		Name string `json:"name"`
	}
	_ = decodeJSONBodyOptional(r, &req)

	summary, err := s.manager.AddTokenSession(r.Context(), req.Name, parsed)
	if err != nil {
		writeClientError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"context": summary,
	})
}

func (s *Server) handleDeleteTokenSession(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.URL.Query().Get("id"))
	if id == "" {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", "query parameter `id` is required")
		return
	}
	if !s.manager.RemoveTokenSession(id) {
		writeJSONError(w, http.StatusNotFound, "NotFound", "ephemeral oc-token session not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListNamespaces(w http.ResponseWriter, r *http.Request) {
	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.ListNamespaces(r.Context())
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListResources(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	namespace := strings.TrimSpace(r.URL.Query().Get("namespace"))

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.ListResources(r.Context(), kind, namespace)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetYAML(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	includeManagedFields := r.URL.Query().Get("managedFields") == "true"

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.GetResourceYAML(r.Context(), kind, namespace, name, includeManagedFields)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetSecretDecoded(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.GetSecretDecoded(r.Context(), namespace, name)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGetConfigMapDetail(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.GetConfigMapDetail(r.Context(), namespace, name)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleRolloutRestart(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Context   string `json:"context"`
		Kind      string `json:"kind"`
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	ctxID := strings.TrimSpace(req.Context)
	if ctxID == "" {
		ctxID = r.URL.Query().Get("context")
	}

	client, _, err := s.manager.GetClient(ctxID)
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.RolloutRestart(r.Context(), req.Kind, req.Namespace, req.Name)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleScaleResource(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Context   string `json:"context"`
		Kind      string `json:"kind"`
		Namespace string `json:"namespace"`
		Name      string `json:"name"`
		Replicas  int32  `json:"replicas"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	ctxID := strings.TrimSpace(req.Context)
	if ctxID == "" {
		ctxID = r.URL.Query().Get("context")
	}

	client, _, err := s.manager.GetClient(ctxID)
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.ScaleResource(r.Context(), req.Kind, req.Namespace, req.Name, req.Replicas)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDeletePod(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")

	client, _, err := s.manager.GetClient(r.URL.Query().Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	res, err := client.DeletePod(r.Context(), namespace, name)
	if err != nil {
		writeClientError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleStreamPodLogs(w http.ResponseWriter, r *http.Request) {
	namespace := r.PathValue("namespace")
	name := r.PathValue("name")
	q := r.URL.Query()

	client, _, err := s.manager.GetClient(q.Get("context"))
	if err != nil {
		writeClientError(w, err)
		return
	}

	tailLines := 200
	if tl := strings.TrimSpace(q.Get("tailLines")); tl != "" {
		if parsed, convErr := strconv.Atoi(tl); convErr == nil && parsed > 0 && parsed <= 5000 {
			tailLines = parsed
		}
	}

	opts := kube.LogOptions{
		Container:  strings.TrimSpace(q.Get("container")),
		TailLines:  tailLines,
		Follow:     q.Get("follow") != "false",
		Previous:   q.Get("previous") == "true",
		Timestamps: q.Get("timestamps") != "false",
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	flusher, _ := w.(http.Flusher)

	resp, err := client.StreamPodLogs(r.Context(), namespace, name, opts)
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
	defer resp.Body.Close()

	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, ": connected\n\n")
	if flusher != nil {
		flusher.Flush()
	}

	lineCh := make(chan string, 512)
	errCh := make(chan error, 1)

	go func() {
		defer close(lineCh)
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := truncateLogLine(scanner.Text())
			select {
			case lineCh <- line:
			case <-r.Context().Done():
				return
			}
		}
		if scanErr := scanner.Err(); scanErr != nil {
			errCh <- scanErr
		}
	}()

	const maxBatchSize = 64
	batch := make([]string, 0, maxBatchSize)
	flushTicker := time.NewTicker(40 * time.Millisecond)
	defer flushTicker.Stop()
	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	flushBatch := func() {
		if len(batch) == 0 {
			return
		}
		if len(batch) == 1 {
			writeSSEEvent(w, "log", map[string]string{"line": batch[0]})
		} else {
			writeSSEEvent(w, "log", map[string]any{"lines": batch})
		}
		if flusher != nil {
			flusher.Flush()
		}
		batch = batch[:0]
	}

loop:
	for {
		select {
		case line, ok := <-lineCh:
			if !ok {
				flushBatch()
				break loop
			}
			batch = append(batch, line)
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

	select {
	case scanErr := <-errCh:
		if scanErr != nil && r.Context().Err() == nil {
			writeSSEEvent(w, "error", map[string]any{"message": scanErr.Error()})
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
	default:
	}

	if r.Context().Err() == nil {
		writeSSEEvent(w, "done", map[string]any{"eof": true})
		if flusher != nil {
			flusher.Flush()
		}
	}
}

const maxLogLineChars = 32 * 1024

func truncateLogLine(line string) string {
	if len(line) <= maxLogLineChars {
		return line
	}
	return line[:maxLogLineChars] + " … [truncated]"
}

func writeSSEEvent(w io.Writer, event string, payload any) {
	b, _ := json.Marshal(payload)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, string(b))
}

func decodeJSONBody(r *http.Request, dst any) error {
	if r.Body == nil {
		return errors.New("request body is empty")
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024*1024))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func decodeJSONBodyOptional(r *http.Request, dst any) error {
	if r.Body == nil {
		return nil
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1024*1024))
	err := dec.Decode(dst)
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, reason, msg string) {
	writeJSON(w, status, kube.APIError{
		StatusCode:   status,
		Reason:       reason,
		Message:      msg,
		TokenExpired: status == http.StatusUnauthorized,
		Forbidden:    status == http.StatusForbidden,
		NotFound:     status == http.StatusNotFound,
	})
}

func writeClientError(w http.ResponseWriter, err error) {
	var apiErr *kube.APIError
	if errors.As(err, &apiErr) {
		status := apiErr.StatusCode
		if status < 400 || status > 599 {
			status = http.StatusBadGateway
		}
		writeJSON(w, status, apiErr)
		return
	}
	writeJSONError(w, http.StatusBadGateway, "ClusterConnectionError", err.Error())
}
