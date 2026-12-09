package kube

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	clientcmdapi "k8s.io/client-go/tools/clientcmd/api"
)

// ContextSummary describes an available cluster context without exposing any credentials.
type ContextSummary struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Cluster          string `json:"cluster,omitempty"`
	User             string `json:"user,omitempty"`
	Server           string `json:"server"`
	DefaultNamespace string `json:"defaultNamespace,omitempty"`
	Source           string `json:"source"` // "kubeconfig" | "oc-token" | "demo"
	IsCurrent        bool   `json:"isCurrent"`
	InsecureSkipTLS  bool   `json:"insecureSkipTls,omitempty"`
}

type tokenSession struct {
	summary ContextSummary
	config  *rest.Config
}

// Manager loads local kubeconfig contexts (read-only) and manages in-memory OC token sessions.
type Manager struct {
	mu              sync.RWMutex
	kubeconfigPath  string
	kubeconfigErr   string
	loadedPaths     []string
	activeContextID string

	rawConfig      clientcmdapi.Config
	kubeContexts   []ContextSummary
	tokenSessions  map[string]tokenSession
	demoSessions   map[string]tokenSession
	clientCache    map[string]*Client
	sessionCounter int
}

// NewManager creates a Manager and performs an initial read-only load of local kubeconfig files.
func NewManager(kubeconfigPath string) *Manager {
	m := &Manager{
		kubeconfigPath: strings.TrimSpace(kubeconfigPath),
		tokenSessions:  make(map[string]tokenSession),
		demoSessions:   make(map[string]tokenSession),
		clientCache:    make(map[string]*Client),
	}
	m.Reload()
	return m
}

// Reload re-reads kubeconfig files from disk (read-only) and clears cached clients,
// while preserving in-memory OC token sessions and demo contexts.
func (m *Manager) Reload() {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.clientCache = make(map[string]*Client)
	m.kubeContexts = nil
	m.kubeconfigErr = ""
	m.loadedPaths = nil

	rules := m.loadingRules()
	precedence := rules.GetLoadingPrecedence()
	for _, p := range precedence {
		if p == "" {
			continue
		}
		if _, err := os.Stat(p); err == nil {
			m.loadedPaths = append(m.loadedPaths, p)
		}
	}

	rawCfg, err := rules.Load()
	if err != nil {
		m.kubeconfigErr = err.Error()
		m.rawConfig = clientcmdapi.Config{}
		return
	}
	if rawCfg == nil {
		m.rawConfig = clientcmdapi.Config{}
		return
	}
	m.rawConfig = *rawCfg

	names := make([]string, 0, len(rawCfg.Contexts))
	for name := range rawCfg.Contexts {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool {
		if names[i] == rawCfg.CurrentContext {
			return true
		}
		if names[j] == rawCfg.CurrentContext {
			return false
		}
		return names[i] < names[j]
	})

	for _, name := range names {
		ctxObj := rawCfg.Contexts[name]
		if ctxObj == nil {
			continue
		}
		server := ""
		insecure := false
		if cl, ok := rawCfg.Clusters[ctxObj.Cluster]; ok && cl != nil {
			server = strings.TrimRight(cl.Server, "/")
			insecure = cl.InsecureSkipTLSVerify
		}
		m.kubeContexts = append(m.kubeContexts, ContextSummary{
			ID:               name,
			Name:             name,
			Cluster:          ctxObj.Cluster,
			User:             ctxObj.AuthInfo,
			Server:           server,
			DefaultNamespace: ctxObj.Namespace,
			Source:           "kubeconfig",
			IsCurrent:        name == rawCfg.CurrentContext,
			InsecureSkipTLS:  insecure,
		})
	}
}

func (m *Manager) loadingRules() *clientcmd.ClientConfigLoadingRules {
	rules := clientcmd.NewDefaultClientConfigLoadingRules()
	if m.kubeconfigPath != "" {
		rules.ExplicitPath = m.kubeconfigPath
	}
	return rules
}

// RegisterDemoContext registers a mock OpenShift/Kubernetes context for demo mode.
func (m *Manager) RegisterDemoContext(summary ContextSummary, restCfg *rest.Config) {
	m.mu.Lock()
	defer m.mu.Unlock()

	summary.Source = "demo"
	m.demoSessions[summary.ID] = tokenSession{
		summary: summary,
		config:  rest.CopyConfig(restCfg),
	}
	delete(m.clientCache, summary.ID)
}

// AddTokenSession validates connectivity with a bearer token and registers an ephemeral in-memory context.
func (m *Manager) AddTokenSession(ctx context.Context, name string, parsed OCLoginParsed) (ContextSummary, error) {
	if err := ValidateServerURL(parsed.Server); err != nil {
		return ContextSummary{}, err
	}
	if strings.TrimSpace(parsed.Token) == "" {
		return ContextSummary{}, errors.New("bearer token is required")
	}

	restCfg := &rest.Config{
		Host:        strings.TrimRight(parsed.Server, "/"),
		BearerToken: strings.TrimSpace(parsed.Token),
		TLSClientConfig: rest.TLSClientConfig{
			Insecure: parsed.InsecureSkipTLS,
		},
	}

	client, err := buildClientFromREST(restCfg, parsed.Namespace)
	if err != nil {
		return ContextSummary{}, fmt.Errorf("create cluster client: %w", err)
	}
	if err := client.Ping(ctx); err != nil {
		return ContextSummary{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	m.sessionCounter++
	hostLabel := parsed.Server
	if u, err := url.Parse(parsed.Server); err == nil && u.Host != "" {
		hostLabel = u.Host
	}
	displayName := strings.TrimSpace(name)
	if displayName == "" {
		displayName = fmt.Sprintf("oc-token (%s)", hostLabel)
	}
	id := fmt.Sprintf("oc-token-%d", m.sessionCounter)

	summary := ContextSummary{
		ID:               id,
		Name:             displayName,
		Cluster:          hostLabel,
		User:             "oc-token",
		Server:           strings.TrimRight(parsed.Server, "/"),
		DefaultNamespace: strings.TrimSpace(parsed.Namespace),
		Source:           "oc-token",
		IsCurrent:        false,
		InsecureSkipTLS:  parsed.InsecureSkipTLS,
	}

	m.tokenSessions[id] = tokenSession{
		summary: summary,
		config:  restCfg,
	}
	m.clientCache[id] = client
	m.activeContextID = id
	return summary, nil
}

// RemoveTokenSession deletes an in-memory OC token session. Kubeconfig contexts are never modified or deleted.
func (m *Manager) RemoveTokenSession(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, ok := m.tokenSessions[id]; !ok {
		return false
	}
	delete(m.tokenSessions, id)
	delete(m.clientCache, id)
	if m.activeContextID == id {
		m.activeContextID = ""
	}
	return true
}

// ContextsSnapshot contains safe metadata about all available contexts.
type ContextsSnapshot struct {
	Contexts       []ContextSummary `json:"contexts"`
	CurrentContext string           `json:"currentContext"`
	LoadedPaths    []string         `json:"loadedPaths"`
	KubeconfigErr  string           `json:"kubeconfigError,omitempty"`
}

// Snapshot returns all contexts (ephemeral oc-token sessions, kubeconfig contexts, and demo contexts).
func (m *Manager) Snapshot() ContextsSnapshot {
	m.mu.RLock()
	defer m.mu.RUnlock()

	out := make([]ContextSummary, 0, len(m.tokenSessions)+len(m.kubeContexts)+len(m.demoSessions))

	// Put ephemeral oc-token sessions first so freshly added tokens are immediately visible.
	tokenIDs := make([]string, 0, len(m.tokenSessions))
	for id := range m.tokenSessions {
		tokenIDs = append(tokenIDs, id)
	}
	sort.Strings(tokenIDs)
	for _, id := range tokenIDs {
		out = append(out, m.tokenSessions[id].summary)
	}

	// Demo sessions
	demoIDs := make([]string, 0, len(m.demoSessions))
	for id := range m.demoSessions {
		demoIDs = append(demoIDs, id)
	}
	sort.Slice(demoIDs, func(i, j int) bool {
		si := m.demoSessions[demoIDs[i]].summary
		sj := m.demoSessions[demoIDs[j]].summary
		if si.IsCurrent != sj.IsCurrent {
			return si.IsCurrent
		}
		return si.ID < sj.ID
	})
	for _, id := range demoIDs {
		out = append(out, m.demoSessions[id].summary)
	}

	// Kubeconfig contexts
	out = append(out, m.kubeContexts...)

	current := ""
	if m.activeContextID != "" {
		for _, c := range out {
			if c.ID == m.activeContextID {
				current = c.ID
				break
			}
		}
	}
	if current == "" {
		for _, c := range out {
			if c.IsCurrent {
				current = c.ID
				break
			}
		}
	}
	if current == "" && len(out) > 0 {
		current = out[0].ID
	}

	paths := make([]string, len(m.loadedPaths))
	copy(paths, m.loadedPaths)

	return ContextsSnapshot{
		Contexts:       out,
		CurrentContext: current,
		LoadedPaths:    paths,
		KubeconfigErr:  m.kubeconfigErr,
	}
}

// GetClient returns a cached or newly constructed *Client for the given context ID.
func (m *Manager) GetClient(contextID string) (*Client, ContextSummary, error) {
	contextID = strings.TrimSpace(contextID)
	if contextID == "" {
		snap := m.Snapshot()
		if snap.CurrentContext == "" {
			return nil, ContextSummary{}, &APIError{
				StatusCode: http.StatusBadRequest,
				Reason:     "NoContext",
				Message:    "No Kubernetes or OpenShift context available. Run `oc login` or add a token via `+ OC Token`.",
			}
		}
		contextID = snap.CurrentContext
	}

	m.mu.RLock()
	if client, ok := m.clientCache[contextID]; ok {
		if sum, found := m.findSummaryLocked(contextID); found {
			m.mu.RUnlock()
			return client, sum, nil
		}
	}
	m.mu.RUnlock()

	m.mu.Lock()
	defer m.mu.Unlock()

	// Re-check under write lock.
	if client, ok := m.clientCache[contextID]; ok {
		if sum, found := m.findSummaryLocked(contextID); found {
			return client, sum, nil
		}
	}

	if sess, ok := m.tokenSessions[contextID]; ok {
		client, err := buildClientFromREST(sess.config, sess.summary.DefaultNamespace)
		if err != nil {
			return nil, ContextSummary{}, err
		}
		m.clientCache[contextID] = client
		return client, sess.summary, nil
	}

	if sess, ok := m.demoSessions[contextID]; ok {
		client, err := buildClientFromREST(sess.config, sess.summary.DefaultNamespace)
		if err != nil {
			return nil, ContextSummary{}, err
		}
		m.clientCache[contextID] = client
		return client, sess.summary, nil
	}

	// Build from kubeconfig
	var foundSummary *ContextSummary
	for i := range m.kubeContexts {
		if m.kubeContexts[i].ID == contextID {
			foundSummary = &m.kubeContexts[i]
			break
		}
	}
	if foundSummary == nil {
		return nil, ContextSummary{}, &APIError{
			StatusCode: http.StatusNotFound,
			Reason:     "ContextNotFound",
			Message:    fmt.Sprintf("context %q not found", contextID),
		}
	}

	rules := m.loadingRules()
	clientConfig := clientcmd.NewNonInteractiveClientConfig(
		m.rawConfig,
		contextID,
		&clientcmd.ConfigOverrides{},
		rules,
	)
	restCfg, err := clientConfig.ClientConfig()
	if err != nil {
		return nil, ContextSummary{}, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "InvalidContext",
			Message:    fmt.Sprintf("failed to build client config for %q: %v", contextID, err),
		}
	}

	client, err := buildClientFromREST(restCfg, foundSummary.DefaultNamespace)
	if err != nil {
		return nil, ContextSummary{}, err
	}
	m.clientCache[contextID] = client
	return client, *foundSummary, nil
}

func (m *Manager) findSummaryLocked(id string) (ContextSummary, bool) {
	if s, ok := m.tokenSessions[id]; ok {
		return s.summary, true
	}
	if s, ok := m.demoSessions[id]; ok {
		return s.summary, true
	}
	for _, c := range m.kubeContexts {
		if c.ID == id {
			return c, true
		}
	}
	return ContextSummary{}, false
}

func buildClientFromREST(restCfg *rest.Config, defaultNS string) (*Client, error) {
	cfg := rest.CopyConfig(restCfg)
	// Do not enforce a global httpClient.Timeout so streaming pod logs can remain open indefinitely.
	cfg.Timeout = 0
	if cfg.Dial == nil {
		dialer := &net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}
		cfg.Dial = dialer.DialContext
	}
	httpClient, err := rest.HTTPClientFor(cfg)
	if err != nil {
		return nil, err
	}
	tuneHTTPTransport(httpClient.Transport)
	httpClient.Timeout = 0
	return NewClient(cfg.Host, httpClient, defaultNS), nil
}

func tuneHTTPTransport(rt http.RoundTripper) {
	for rt != nil {
		if t, ok := rt.(*http.Transport); ok {
			t.MaxIdleConns = 64
			t.MaxIdleConnsPerHost = 32
			t.IdleConnTimeout = 90 * time.Second
			t.TLSHandshakeTimeout = 30 * time.Second
			t.ExpectContinueTimeout = 2 * time.Second
			return
		}
		if unwrapper, ok := rt.(interface{ WrappedRoundTripper() http.RoundTripper }); ok {
			rt = unwrapper.WrappedRoundTripper()
			continue
		}
		return
	}
}
