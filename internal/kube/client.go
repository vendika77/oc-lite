package kube

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"sigs.k8s.io/yaml"
)

// APIError captures Kubernetes / OpenShift REST API error responses cleanly.
type APIError struct {
	StatusCode   int    `json:"statusCode"`
	Reason       string `json:"reason,omitempty"`
	Message      string `json:"message"`
	TokenExpired bool   `json:"tokenExpired,omitempty"`
	Forbidden    bool   `json:"forbidden,omitempty"`
	NotFound     bool   `json:"notFound,omitempty"`
}

func (e *APIError) Error() string {
	if e.Reason != "" {
		return fmt.Sprintf("HTTP %d (%s): %s", e.StatusCode, e.Reason, e.Message)
	}
	return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Message)
}

// ResourceSpec defines an allowlisted Kubernetes/OpenShift resource endpoint.
type ResourceSpec struct {
	Kind        string
	GroupPath   string
	Resource    string
	OpenShift   bool
	Restartable bool
	Scalable    bool
	Deletable   bool
}

var allowedResources = map[string]ResourceSpec{
	"deployments": {
		Kind:        "deployments",
		GroupPath:   "/apis/apps/v1",
		Resource:    "deployments",
		Restartable: true,
		Scalable:    true,
	},
	"deploymentconfigs": {
		Kind:        "deploymentconfigs",
		GroupPath:   "/apis/apps.openshift.io/v1",
		Resource:    "deploymentconfigs",
		OpenShift:   true,
		Restartable: true,
		Scalable:    true,
	},
	"statefulsets": {
		Kind:        "statefulsets",
		GroupPath:   "/apis/apps/v1",
		Resource:    "statefulsets",
		Restartable: true,
		Scalable:    true,
	},
	"daemonsets": {
		Kind:        "daemonsets",
		GroupPath:   "/apis/apps/v1",
		Resource:    "daemonsets",
		Restartable: true,
	},
	"pods": {
		Kind:      "pods",
		GroupPath: "/api/v1",
		Resource:  "pods",
		Deletable: true,
	},
	"secrets": {
		Kind:      "secrets",
		GroupPath: "/api/v1",
		Resource:  "secrets",
	},
	"configmaps": {
		Kind:      "configmaps",
		GroupPath: "/api/v1",
		Resource:  "configmaps",
	},
	"routes": {
		Kind:      "routes",
		GroupPath: "/apis/route.openshift.io/v1",
		Resource:  "routes",
		OpenShift: true,
	},
	"services": {
		Kind:      "services",
		GroupPath: "/api/v1",
		Resource:  "services",
	},
	"events": {
		Kind:      "events",
		GroupPath: "/api/v1",
		Resource:  "events",
	},
}

// GetResourceSpec returns the allowlisted spec for a resource kind.
func GetResourceSpec(kind string) (ResourceSpec, bool) {
	spec, ok := allowedResources[strings.ToLower(strings.TrimSpace(kind))]
	return spec, ok
}

// Client talks directly to a Kubernetes/OpenShift API server using a preconfigured http.Client.
type Client struct {
	host       string
	httpClient *http.Client
	defaultNS  string
}

// NewClient creates a new REST API client for a cluster context.
func NewClient(host string, httpClient *http.Client, defaultNS string) *Client {
	return &Client{
		host:       strings.TrimRight(strings.TrimSpace(host), "/"),
		httpClient: httpClient,
		defaultNS:  strings.TrimSpace(defaultNS),
	}
}

type NamespaceItem struct {
	Name        string `json:"name"`
	DisplayName string `json:"displayName,omitempty"`
	Phase       string `json:"phase,omitempty"`
}

type NamespacesResponse struct {
	Items         []NamespaceItem `json:"items"`
	IsOpenShift   bool            `json:"isOpenShift"`
	LimitedAccess bool            `json:"limitedAccess"`
	Message       string          `json:"message,omitempty"`
}

type ResourceListResponse struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Supported bool   `json:"supported"`
	Items     []any  `json:"items"`
}

type WorkloadItem struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Kind              string            `json:"kind"`
	ReadyReplicas     int64             `json:"readyReplicas"`
	DesiredReplicas   int64             `json:"desiredReplicas"`
	AvailableReplicas int64             `json:"availableReplicas"`
	UpdatedReplicas   int64             `json:"updatedReplicas"`
	Images            []string          `json:"images"`
	RestartedAt       string            `json:"restartedAt,omitempty"`
	LatestVersion     int64             `json:"latestVersion,omitempty"`
	Paused            bool              `json:"paused,omitempty"`
	Labels            map[string]string `json:"labels,omitempty"`
	CreationTimestamp string            `json:"creationTimestamp"`
}

type ContainerInfo struct {
	Name         string `json:"name"`
	Image        string `json:"image"`
	Ready        bool   `json:"ready"`
	RestartCount int64  `json:"restartCount"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
	IsInit       bool   `json:"isInit"`
}

type PodItem struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Phase             string            `json:"phase"`
	Status            string            `json:"status"`
	ReadyCount        int               `json:"readyCount"`
	TotalCount        int               `json:"totalCount"`
	RestartCount      int64             `json:"restartCount"`
	NodeName          string            `json:"nodeName,omitempty"`
	PodIP             string            `json:"podIP,omitempty"`
	Containers        []ContainerInfo   `json:"containers"`
	Labels            map[string]string `json:"labels,omitempty"`
	CreationTimestamp string            `json:"creationTimestamp"`
}

type SecretSummaryItem struct {
	Name              string   `json:"name"`
	Namespace         string   `json:"namespace"`
	Type              string   `json:"type"`
	Keys              []string `json:"keys"`
	KeyCount          int      `json:"keyCount"`
	CreationTimestamp string   `json:"creationTimestamp"`
}

type ConfigMapSummaryItem struct {
	Name              string   `json:"name"`
	Namespace         string   `json:"namespace"`
	Keys              []string `json:"keys"`
	KeyCount          int      `json:"keyCount"`
	CreationTimestamp string   `json:"creationTimestamp"`
}

type RouteItem struct {
	Name              string `json:"name"`
	Namespace         string `json:"namespace"`
	Host              string `json:"host"`
	Path              string `json:"path,omitempty"`
	TargetKind        string `json:"targetKind"`
	TargetService     string `json:"targetService"`
	TargetPort        string `json:"targetPort,omitempty"`
	TLSTermination    string `json:"tlsTermination,omitempty"`
	WildcardPolicy    string `json:"wildcardPolicy,omitempty"`
	CreationTimestamp string `json:"creationTimestamp"`
}

type ServiceItem struct {
	Name              string   `json:"name"`
	Namespace         string   `json:"namespace"`
	Type              string   `json:"type"`
	ClusterIP         string   `json:"clusterIP"`
	Ports             []string `json:"ports"`
	PortsSummary      string   `json:"portsSummary"`
	CreationTimestamp string   `json:"creationTimestamp"`
}

type EventItem struct {
	Name              string `json:"name"`
	Namespace         string `json:"namespace"`
	Type              string `json:"type"`
	Reason            string `json:"reason"`
	Message           string `json:"message"`
	InvolvedKind      string `json:"involvedKind"`
	InvolvedName      string `json:"involvedName"`
	Count             int64  `json:"count"`
	FirstTimestamp    string `json:"firstTimestamp,omitempty"`
	LastTimestamp     string `json:"lastTimestamp,omitempty"`
	CreationTimestamp string `json:"creationTimestamp"`
	SourceComponent   string `json:"sourceComponent,omitempty"`
}

type YAMLResponse struct {
	Kind      string `json:"kind"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
	YAML      string `json:"yaml"`
}

type SecretEntry struct {
	Key         string `json:"key"`
	Value       string `json:"value"`
	Base64Value string `json:"base64Value,omitempty"`
	SizeBytes   int    `json:"sizeBytes"`
	IsBinary    bool   `json:"isBinary"`
}

type SecretDecodedResponse struct {
	Name              string            `json:"name"`
	Namespace         string            `json:"namespace"`
	Type              string            `json:"type"`
	CreationTimestamp string            `json:"creationTimestamp"`
	Labels            map[string]string `json:"labels,omitempty"`
	Entries           []SecretEntry     `json:"entries"`
}

type ConfigMapEntry struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	SizeBytes int    `json:"sizeBytes"`
	IsBinary  bool   `json:"isBinary"`
}

type ConfigMapDetailResponse struct {
	Name              string           `json:"name"`
	Namespace         string           `json:"namespace"`
	CreationTimestamp string           `json:"creationTimestamp"`
	Entries           []ConfigMapEntry `json:"entries"`
}

type ActionResponse struct {
	OK        bool   `json:"ok"`
	Message   string `json:"message"`
	Timestamp string `json:"timestamp"`
}

type LogOptions struct {
	Container  string
	TailLines  int
	Follow     bool
	Previous   bool
	Timestamps bool
}

// Ping verifies token/connectivity against the cluster API server.
func (c *Client) Ping(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodGet, "/version", "", nil)
	if err == nil {
		return nil
	}
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		if apiErr.TokenExpired {
			return apiErr
		}
		// Some restricted OpenShift users may get 403 on /version; fallback to projects list.
		if apiErr.Forbidden || apiErr.NotFound {
			_, err2 := c.doJSON(ctx, http.MethodGet, "/apis/project.openshift.io/v1/projects?limit=1", "", nil)
			if err2 == nil {
				return nil
			}
			var apiErr2 *APIError
			if errors.As(err2, &apiErr2) && apiErr2.TokenExpired {
				return apiErr2
			}
			// If /apis is reachable, connectivity & auth succeeded even with minimal RBAC.
			_, err3 := c.doJSON(ctx, http.MethodGet, "/apis", "", nil)
			if err3 == nil {
				return nil
			}
			return err3
		}
	}
	return err
}

// ListNamespaces fetches OpenShift projects first, falling back to Kubernetes namespaces.
func (c *Client) ListNamespaces(ctx context.Context) (*NamespacesResponse, error) {
	raw, err := c.doJSON(ctx, http.MethodGet, "/apis/project.openshift.io/v1/projects", "", nil)
	if err == nil {
		items := parseNamespaceList(raw, true)
		return &NamespacesResponse{
			Items:       items,
			IsOpenShift: true,
		}, nil
	}

	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.TokenExpired {
		return nil, apiErr
	}

	// Fallback to standard Kubernetes namespaces.
	rawNS, errNS := c.doJSON(ctx, http.MethodGet, "/api/v1/namespaces", "", nil)
	if errNS == nil {
		items := parseNamespaceList(rawNS, false)
		return &NamespacesResponse{
			Items:       items,
			IsOpenShift: false,
		}, nil
	}

	var apiErrNS *APIError
	if errors.As(errNS, &apiErrNS) {
		if apiErrNS.TokenExpired {
			return nil, apiErrNS
		}
		if apiErrNS.Forbidden {
			fallback := []NamespaceItem{}
			if c.defaultNS != "" {
				fallback = append(fallback, NamespaceItem{
					Name:  c.defaultNS,
					Phase: "Active",
				})
			}
			return &NamespacesResponse{
				Items:         fallback,
				LimitedAccess: true,
				Message:       "User lacks permission to list namespaces/projects; enter namespace manually.",
			}, nil
		}
	}

	return nil, errNS
}

func parseNamespaceList(raw []byte, isOpenShift bool) []NamespaceItem {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return []NamespaceItem{}
	}
	rawItems, _ := doc["items"].([]any)
	out := make([]NamespaceItem, 0, len(rawItems))
	for _, it := range rawItems {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		name := getString(m, "metadata", "name")
		if name == "" {
			continue
		}
		displayName := ""
		if isOpenShift {
			displayName = getString(m, "metadata", "annotations", "openshift.io/display-name")
		}
		phase := getString(m, "status", "phase")
		if phase == "" {
			phase = "Active"
		}
		out = append(out, NamespaceItem{
			Name:        name,
			DisplayName: displayName,
			Phase:       phase,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// ListResources returns normalized resource items for an allowlisted kind.
// It uses Kubernetes chunked pagination (limit=500&continue=...) so large Pod/resource
// lists (1,000–10,000+ items) never exceed response size limits or time out.
func (c *Client) ListResources(ctx context.Context, kind, namespace string) (*ResourceListResponse, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: fmt.Sprintf("unsupported resource kind %q", kind)}
	}

	basePath := spec.GroupPath + "/" + spec.Resource
	nsLabel := "_all"
	if namespace != "" && namespace != "_all" {
		nsLabel = namespace
		basePath = spec.GroupPath + "/namespaces/" + url.PathEscape(namespace) + "/" + spec.Resource
	}

	const (
		chunkLimit = 250
		maxPages   = 80 // up to 20,000 items
	)

	listCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()

	items := make([]any, 0, 128)
	var eventsBuf []EventItem
	continueToken := ""

	for page := 0; page < maxPages; page++ {
		q := url.Values{}
		q.Set("limit", strconv.Itoa(chunkLimit))
		if continueToken != "" {
			q.Set("continue", continueToken)
		}
		reqPath := basePath + "?" + q.Encode()

		chunkCtx, chunkCancel := context.WithTimeout(listCtx, 60*time.Second)
		raw, err := c.doJSON(chunkCtx, http.MethodGet, reqPath, "", nil)
		chunkCancel()

		if err != nil {
			var apiErr *APIError
			if errors.As(err, &apiErr) {
				if apiErr.NotFound && spec.OpenShift {
					return &ResourceListResponse{
						Kind:      spec.Kind,
						Namespace: nsLabel,
						Supported: false,
						Items:     []any{},
					}, nil
				}
				// If a continue token expired (410 Gone) on a busy cluster, return what we collected so far cleanly.
				if apiErr.StatusCode == http.StatusGone && page > 0 {
					break
				}
			}
			return nil, err
		}

		var doc struct {
			Metadata struct {
				Continue string `json:"continue"`
			} `json:"metadata"`
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(raw, &doc); err != nil {
			return nil, fmt.Errorf("decode %s list (page %d): %w", spec.Kind, page+1, err)
		}

		for _, rawItem := range doc.Items {
			var m map[string]any
			if err := json.Unmarshal(rawItem, &m); err != nil {
				continue
			}
			switch spec.Kind {
			case "deployments", "deploymentconfigs", "statefulsets", "daemonsets":
				items = append(items, normalizeWorkload(spec.Kind, m))
			case "pods":
				items = append(items, normalizePod(m))
			case "secrets":
				items = append(items, normalizeSecretSummary(m))
			case "configmaps":
				items = append(items, normalizeConfigMapSummary(m))
			case "routes":
				items = append(items, normalizeRoute(m))
			case "services":
				items = append(items, normalizeService(m))
			case "events":
				eventsBuf = append(eventsBuf, normalizeEvent(m))
			}
		}

		nextToken := strings.TrimSpace(doc.Metadata.Continue)
		if nextToken == "" || nextToken == continueToken {
			break
		}
		continueToken = nextToken
	}

	if spec.Kind == "events" {
		sort.Slice(eventsBuf, func(i, j int) bool {
			ti := eventSortTime(eventsBuf[i])
			tj := eventSortTime(eventsBuf[j])
			return ti.After(tj)
		})
		items = make([]any, 0, len(eventsBuf))
		for _, ev := range eventsBuf {
			items = append(items, ev)
		}
	}

	return &ResourceListResponse{
		Kind:      spec.Kind,
		Namespace: nsLabel,
		Supported: true,
		Items:     items,
	}, nil
}

// GetResourceYAML retrieves a single resource and formats it as YAML.
func (c *Client) GetResourceYAML(ctx context.Context, kind, namespace, name string, includeManagedFields bool) (*YAMLResponse, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: fmt.Sprintf("unsupported resource kind %q", kind)}
	}
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}

	path := fmt.Sprintf("%s/namespaces/%s/%s/%s", spec.GroupPath, url.PathEscape(namespace), spec.Resource, url.PathEscape(name))
	raw, err := c.doJSON(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse resource JSON: %w", err)
	}
	if !includeManagedFields {
		if meta, ok := doc["metadata"].(map[string]any); ok {
			delete(meta, "managedFields")
		}
	}

	cleanedJSON, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	yamlBytes, err := yaml.JSONToYAML(cleanedJSON)
	if err != nil {
		return nil, fmt.Errorf("convert to YAML: %w", err)
	}

	return &YAMLResponse{
		Kind:      spec.Kind,
		Namespace: namespace,
		Name:      name,
		YAML:      string(yamlBytes),
	}, nil
}

// GetSecretDecoded fetches a Secret and decodes its base64 data keys.
func (c *Client) GetSecretDecoded(ctx context.Context, namespace, name string) (*SecretDecodedResponse, error) {
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}
	path := fmt.Sprintf("/api/v1/namespaces/%s/secrets/%s", url.PathEscape(namespace), url.PathEscape(name))
	raw, err := c.doJSON(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse secret JSON: %w", err)
	}

	entriesMap := map[string]SecretEntry{}
	if dataMap, ok := doc["data"].(map[string]any); ok {
		for k, v := range dataMap {
			b64, _ := v.(string)
			decoded, decErr := base64.StdEncoding.DecodeString(b64)
			if decErr != nil {
				entriesMap[k] = SecretEntry{
					Key:         k,
					Value:       fmt.Sprintf("<base64 decode error: %v>", decErr),
					Base64Value: b64,
					SizeBytes:   len(b64),
					IsBinary:    true,
				}
				continue
			}
			isBin := !utf8.Valid(decoded)
			val := ""
			if isBin {
				val = fmt.Sprintf("<binary data: %d bytes>", len(decoded))
			} else {
				val = string(decoded)
			}
			entriesMap[k] = SecretEntry{
				Key:         k,
				Value:       val,
				Base64Value: b64,
				SizeBytes:   len(decoded),
				IsBinary:    isBin,
			}
		}
	}
	if strMap, ok := doc["stringData"].(map[string]any); ok {
		for k, v := range strMap {
			s, _ := v.(string)
			entriesMap[k] = SecretEntry{
				Key:       k,
				Value:     s,
				SizeBytes: len(s),
				IsBinary:  false,
			}
		}
	}

	keys := make([]string, 0, len(entriesMap))
	for k := range entriesMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	entries := make([]SecretEntry, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, entriesMap[k])
	}

	secretType := getString(doc, "type")
	if secretType == "" {
		secretType = "Opaque"
	}

	return &SecretDecodedResponse{
		Name:              getString(doc, "metadata", "name"),
		Namespace:         getString(doc, "metadata", "namespace"),
		Type:              secretType,
		CreationTimestamp: getString(doc, "metadata", "creationTimestamp"),
		Labels:            getStringMap(doc, "metadata", "labels"),
		Entries:           entries,
	}, nil
}

// GetConfigMapDetail fetches a ConfigMap and lists its data and binaryData entries.
func (c *Client) GetConfigMapDetail(ctx context.Context, namespace, name string) (*ConfigMapDetailResponse, error) {
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}
	path := fmt.Sprintf("/api/v1/namespaces/%s/configmaps/%s", url.PathEscape(namespace), url.PathEscape(name))
	raw, err := c.doJSON(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse configmap JSON: %w", err)
	}

	entriesMap := map[string]ConfigMapEntry{}
	if dataMap, ok := doc["data"].(map[string]any); ok {
		for k, v := range dataMap {
			s, _ := v.(string)
			entriesMap[k] = ConfigMapEntry{
				Key:       k,
				Value:     s,
				SizeBytes: len(s),
				IsBinary:  false,
			}
		}
	}
	if binMap, ok := doc["binaryData"].(map[string]any); ok {
		for k, v := range binMap {
			b64, _ := v.(string)
			decoded, _ := base64.StdEncoding.DecodeString(b64)
			entriesMap[k] = ConfigMapEntry{
				Key:       k,
				Value:     fmt.Sprintf("<binary data: %d bytes>", len(decoded)),
				SizeBytes: len(decoded),
				IsBinary:  true,
			}
		}
	}

	keys := make([]string, 0, len(entriesMap))
	for k := range entriesMap {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	entries := make([]ConfigMapEntry, 0, len(keys))
	for _, k := range keys {
		entries = append(entries, entriesMap[k])
	}

	return &ConfigMapDetailResponse{
		Name:              getString(doc, "metadata", "name"),
		Namespace:         getString(doc, "metadata", "namespace"),
		CreationTimestamp: getString(doc, "metadata", "creationTimestamp"),
		Entries:           entries,
	}, nil
}

// RolloutRestart triggers a rolling restart on a Deployment, StatefulSet, DaemonSet, or OpenShift DeploymentConfig.
func (c *Client) RolloutRestart(ctx context.Context, kind, namespace, name string) (*ActionResponse, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok || !spec.Restartable {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: fmt.Sprintf("rollout restart not supported for %q", kind)}
	}
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}

	now := time.Now().UTC().Format(time.RFC3339)

	if spec.Kind == "deploymentconfigs" {
		path := fmt.Sprintf("%s/namespaces/%s/deploymentconfigs/%s/instantiate", spec.GroupPath, url.PathEscape(namespace), url.PathEscape(name))
		payload, _ := json.Marshal(map[string]any{
			"kind":       "DeploymentRequest",
			"apiVersion": "apps.openshift.io/v1",
			"name":       name,
			"latest":     true,
			"force":      true,
		})
		if _, err := c.doJSON(ctx, http.MethodPost, path, "application/json", payload); err != nil {
			return nil, err
		}
		return &ActionResponse{
			OK:        true,
			Message:   fmt.Sprintf("DeploymentConfig %s/%s instantiated (new rollout triggered)", namespace, name),
			Timestamp: now,
		}, nil
	}

	path := fmt.Sprintf("%s/namespaces/%s/%s/%s", spec.GroupPath, url.PathEscape(namespace), spec.Resource, url.PathEscape(name))
	payload, _ := json.Marshal(map[string]any{
		"spec": map[string]any{
			"template": map[string]any{
				"metadata": map[string]any{
					"annotations": map[string]string{
						"kubectl.kubernetes.io/restartedAt": now,
					},
				},
			},
		},
	})

	if _, err := c.doJSON(ctx, http.MethodPatch, path, "application/merge-patch+json", payload); err != nil {
		return nil, err
	}
	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Rollout restart triggered for %s %s/%s", spec.Kind, namespace, name),
		Timestamp: now,
	}, nil
}

// ScaleResource scales a Deployment, StatefulSet, or DeploymentConfig to the specified replica count.
func (c *Client) ScaleResource(ctx context.Context, kind, namespace, name string, replicas int32) (*ActionResponse, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok || !spec.Scalable {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: fmt.Sprintf("scaling not supported for %q", kind)}
	}
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}
	if replicas < 0 || replicas > 100 {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "replicas must be between 0 and 100"}
	}

	path := fmt.Sprintf("%s/namespaces/%s/%s/%s/scale", spec.GroupPath, url.PathEscape(namespace), spec.Resource, url.PathEscape(name))
	payload, _ := json.Marshal(map[string]any{
		"spec": map[string]any{
			"replicas": replicas,
		},
	})
	if _, err := c.doJSON(ctx, http.MethodPatch, path, "application/merge-patch+json", payload); err != nil {
		return nil, err
	}
	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Scaled %s %s/%s to %d replicas", spec.Kind, namespace, name, replicas),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// DeletePod deletes a Pod by namespace and name.
func (c *Client) DeletePod(ctx context.Context, namespace, name string) (*ActionResponse, error) {
	if namespace == "" || name == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and name are required"}
	}
	path := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", url.PathEscape(namespace), url.PathEscape(name))
	if _, err := c.doJSON(ctx, http.MethodDelete, path, "", nil); err != nil {
		return nil, err
	}
	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Deleted pod %s/%s", namespace, name),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// StreamPodLogs opens a streaming HTTP response to the Kubernetes pod log endpoint.
// Callers are responsible for closing resp.Body.
func (c *Client) StreamPodLogs(ctx context.Context, namespace, pod string, opts LogOptions) (*http.Response, error) {
	if namespace == "" || pod == "" {
		return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "BadRequest", Message: "namespace and pod name are required"}
	}

	q := url.Values{}
	if opts.Container != "" {
		q.Set("container", opts.Container)
	}
	if opts.TailLines > 0 {
		q.Set("tailLines", strconv.Itoa(opts.TailLines))
	} else {
		q.Set("tailLines", "200")
	}
	if opts.Follow {
		q.Set("follow", "true")
	}
	if opts.Previous {
		q.Set("previous", "true")
	}
	if opts.Timestamps {
		q.Set("timestamps", "true")
	}

	fullURL := fmt.Sprintf("%s/api/v1/namespaces/%s/pods/%s/log?%s",
		c.host, url.PathEscape(namespace), url.PathEscape(pod), q.Encode())

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "text/plain, */*")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		return nil, parseAPIError(resp.StatusCode, body)
	}
	return resp, nil
}

func (c *Client) doJSON(ctx context.Context, method, path, contentType string, body []byte) ([]byte, error) {
	maxAttempts := 1
	if method == http.MethodGet {
		maxAttempts = 2
	}

	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}

		reqCtx := ctx
		var cancel context.CancelFunc
		if _, hasDeadline := ctx.Deadline(); !hasDeadline {
			reqCtx, cancel = context.WithTimeout(ctx, 60*time.Second)
		}

		var bodyReader io.Reader
		if body != nil {
			bodyReader = bytes.NewReader(body)
		}

		req, err := http.NewRequestWithContext(reqCtx, method, c.host+path, bodyReader)
		if err != nil {
			if cancel != nil {
				cancel()
			}
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			if cancel != nil {
				cancel()
			}
			lastErr = err
			if ctx.Err() != nil {
				return nil, err
			}
			continue
		}

		respBody, readErr := io.ReadAll(io.LimitReader(resp.Body, 128*1024*1024))
		resp.Body.Close()
		if cancel != nil {
			cancel()
		}
		if readErr != nil {
			lastErr = readErr
			if ctx.Err() != nil {
				return nil, readErr
			}
			continue
		}

		if resp.StatusCode >= 400 {
			apiErr := parseAPIError(resp.StatusCode, respBody)
			if method == http.MethodGet && attempt+1 < maxAttempts && (resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusServiceUnavailable || resp.StatusCode == http.StatusGatewayTimeout) {
				lastErr = apiErr
				continue
			}
			return nil, apiErr
		}
		return respBody, nil
	}

	return nil, lastErr
}

func parseAPIError(statusCode int, body []byte) *APIError {
	apiErr := &APIError{
		StatusCode:   statusCode,
		Message:      http.StatusText(statusCode),
		TokenExpired: statusCode == http.StatusUnauthorized,
		Forbidden:    statusCode == http.StatusForbidden,
		NotFound:     statusCode == http.StatusNotFound,
	}

	var statusObj struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Reason  string `json:"reason"`
	}
	if err := json.Unmarshal(body, &statusObj); err == nil && (statusObj.Message != "" || statusObj.Reason != "") {
		if statusObj.Reason != "" {
			apiErr.Reason = statusObj.Reason
		}
		if statusObj.Message != "" {
			apiErr.Message = statusObj.Message
		}
	} else if trimmed := strings.TrimSpace(string(body)); trimmed != "" && len(trimmed) < 512 {
		apiErr.Message = trimmed
	}

	return apiErr
}

// --- Normalization Helpers ---

func normalizeWorkload(kind string, m map[string]any) WorkloadItem {
	item := WorkloadItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Kind:              kind,
		Labels:            getStringMap(m, "metadata", "labels"),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
		RestartedAt:       getString(m, "spec", "template", "metadata", "annotations", "kubectl.kubernetes.io/restartedAt"),
		Paused:            getBool(m, "spec", "paused"),
	}

	switch kind {
	case "daemonsets":
		item.DesiredReplicas = getInt64(m, "status", "desiredNumberScheduled")
		item.ReadyReplicas = getInt64(m, "status", "numberReady")
		item.AvailableReplicas = getInt64(m, "status", "numberAvailable")
		item.UpdatedReplicas = getInt64(m, "status", "updatedNumberScheduled")
	default:
		if hasPath(m, "spec", "replicas") {
			item.DesiredReplicas = getInt64(m, "spec", "replicas")
		} else {
			item.DesiredReplicas = 1
		}
		item.ReadyReplicas = getInt64(m, "status", "readyReplicas")
		item.AvailableReplicas = getInt64(m, "status", "availableReplicas")
		item.UpdatedReplicas = getInt64(m, "status", "updatedReplicas")
		if kind == "deploymentconfigs" {
			item.LatestVersion = getInt64(m, "status", "latestVersion")
			if item.AvailableReplicas == 0 {
				item.AvailableReplicas = item.ReadyReplicas
			}
		}
	}

	var images []string
	if containers, ok := getSlice(m, "spec", "template", "spec", "containers"); ok {
		for _, c := range containers {
			if cm, ok := c.(map[string]any); ok {
				if img := getString(cm, "image"); img != "" {
					images = append(images, img)
				}
			}
		}
	}
	if images == nil {
		images = []string{}
	}
	item.Images = images
	return item
}

func normalizePod(m map[string]any) PodItem {
	phase := getString(m, "status", "phase")
	if phase == "" {
		phase = "Unknown"
	}
	status := phase
	if getString(m, "metadata", "deletionTimestamp") != "" {
		status = "Terminating"
	}

	statusByContainer := map[string]map[string]any{}
	if cs, ok := getSlice(m, "status", "containerStatuses"); ok {
		for _, entry := range cs {
			if em, ok := entry.(map[string]any); ok {
				if cname := getString(em, "name"); cname != "" {
					statusByContainer[cname] = em
				}
			}
		}
	}
	if ics, ok := getSlice(m, "status", "initContainerStatuses"); ok {
		for _, entry := range ics {
			if em, ok := entry.(map[string]any); ok {
				if cname := getString(em, "name"); cname != "" {
					statusByContainer["init:"+cname] = em
				}
			}
		}
	}

	var containers []ContainerInfo
	readyCount := 0
	totalCount := 0
	var totalRestarts int64

	// Regular containers
	if specContainers, ok := getSlice(m, "spec", "containers"); ok {
		for _, c := range specContainers {
			cm, ok := c.(map[string]any)
			if !ok {
				continue
			}
			totalCount++
			cname := getString(cm, "name")
			ci := ContainerInfo{
				Name:  cname,
				Image: getString(cm, "image"),
				State: phase,
			}
			if st, found := statusByContainer[cname]; found {
				ci.Ready = getBool(st, "ready")
				if ci.Ready {
					readyCount++
				}
				ci.RestartCount = getInt64(st, "restartCount")
				totalRestarts += ci.RestartCount
				stateName, reason := extractContainerState(st)
				if stateName != "" {
					ci.State = stateName
				}
				ci.Reason = reason
				if status != "Terminating" && reason != "" && stateName == "Waiting" {
					status = reason
				} else if status != "Terminating" && stateName == "Terminated" && reason != "" && reason != "Completed" {
					status = reason
				}
			}
			containers = append(containers, ci)
		}
	}

	// Init containers
	if initContainers, ok := getSlice(m, "spec", "initContainers"); ok {
		for _, c := range initContainers {
			cm, ok := c.(map[string]any)
			if !ok {
				continue
			}
			cname := getString(cm, "name")
			ci := ContainerInfo{
				Name:   cname,
				Image:  getString(cm, "image"),
				IsInit: true,
				State:  "Waiting",
			}
			if st, found := statusByContainer["init:"+cname]; found {
				ci.Ready = getBool(st, "ready")
				ci.RestartCount = getInt64(st, "restartCount")
				totalRestarts += ci.RestartCount
				stateName, reason := extractContainerState(st)
				if stateName != "" {
					ci.State = stateName
				}
				ci.Reason = reason
				if status != "Terminating" && stateName == "Waiting" && reason != "" && reason != "PodInitializing" {
					status = "Init:" + reason
				}
			}
			containers = append(containers, ci)
		}
	}

	if containers == nil {
		containers = []ContainerInfo{}
	}

	return PodItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Phase:             phase,
		Status:            status,
		ReadyCount:        readyCount,
		TotalCount:        totalCount,
		RestartCount:      totalRestarts,
		NodeName:          getString(m, "spec", "nodeName"),
		PodIP:             getString(m, "status", "podIP"),
		Containers:        containers,
		Labels:            getStringMap(m, "metadata", "labels"),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
	}
}

func extractContainerState(st map[string]any) (string, string) {
	stateMap, ok := st["state"].(map[string]any)
	if !ok {
		return "", ""
	}
	if w, ok := stateMap["waiting"].(map[string]any); ok {
		return "Waiting", getString(w, "reason")
	}
	if t, ok := stateMap["terminated"].(map[string]any); ok {
		return "Terminated", getString(t, "reason")
	}
	if _, ok := stateMap["running"].(map[string]any); ok {
		return "Running", ""
	}
	return "", ""
}

func normalizeSecretSummary(m map[string]any) SecretSummaryItem {
	keySet := map[string]struct{}{}
	if d, ok := m["data"].(map[string]any); ok {
		for k := range d {
			keySet[k] = struct{}{}
		}
	}
	if sd, ok := m["stringData"].(map[string]any); ok {
		for k := range sd {
			keySet[k] = struct{}{}
		}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	st := getString(m, "type")
	if st == "" {
		st = "Opaque"
	}

	return SecretSummaryItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Type:              st,
		Keys:              keys,
		KeyCount:          len(keys),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
	}
}

func normalizeConfigMapSummary(m map[string]any) ConfigMapSummaryItem {
	keySet := map[string]struct{}{}
	if d, ok := m["data"].(map[string]any); ok {
		for k := range d {
			keySet[k] = struct{}{}
		}
	}
	if bd, ok := m["binaryData"].(map[string]any); ok {
		for k := range bd {
			keySet[k] = struct{}{}
		}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	return ConfigMapSummaryItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Keys:              keys,
		KeyCount:          len(keys),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
	}
}

func normalizeRoute(m map[string]any) RouteItem {
	targetPort := ""
	if tp, ok := getAny(m, "spec", "port", "targetPort"); ok && tp != nil {
		targetPort = fmt.Sprintf("%v", tp)
	}
	return RouteItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Host:              getString(m, "spec", "host"),
		Path:              getString(m, "spec", "path"),
		TargetKind:        getString(m, "spec", "to", "kind"),
		TargetService:     getString(m, "spec", "to", "name"),
		TargetPort:        targetPort,
		TLSTermination:    getString(m, "spec", "tls", "termination"),
		WildcardPolicy:    getString(m, "spec", "wildcardPolicy"),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
	}
}

func normalizeService(m map[string]any) ServiceItem {
	var ports []string
	if rawPorts, ok := getSlice(m, "spec", "ports"); ok {
		for _, p := range rawPorts {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			portNum := getInt64(pm, "port")
			proto := getString(pm, "protocol")
			if proto == "" {
				proto = "TCP"
			}
			tp := ""
			if v, ok := pm["targetPort"]; ok && v != nil {
				tp = fmt.Sprintf("->%v", v)
			}
			np := getInt64(pm, "nodePort")
			entry := fmt.Sprintf("%d%s/%s", portNum, tp, proto)
			if np > 0 {
				entry = fmt.Sprintf("%d:%d%s/%s", portNum, np, tp, proto)
			}
			ports = append(ports, entry)
		}
	}
	if ports == nil {
		ports = []string{}
	}
	svcType := getString(m, "spec", "type")
	if svcType == "" {
		svcType = "ClusterIP"
	}
	return ServiceItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Type:              svcType,
		ClusterIP:         getString(m, "spec", "clusterIP"),
		Ports:             ports,
		PortsSummary:      strings.Join(ports, ", "),
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
	}
}

func normalizeEvent(m map[string]any) EventItem {
	lastTS := getString(m, "lastTimestamp")
	if lastTS == "" {
		lastTS = getString(m, "eventTime")
	}
	if lastTS == "" {
		lastTS = getString(m, "metadata", "creationTimestamp")
	}
	count := getInt64(m, "count")
	if count == 0 {
		count = 1
	}
	evType := getString(m, "type")
	if evType == "" {
		evType = "Normal"
	}
	return EventItem{
		Name:              getString(m, "metadata", "name"),
		Namespace:         getString(m, "metadata", "namespace"),
		Type:              evType,
		Reason:            getString(m, "reason"),
		Message:           getString(m, "message"),
		InvolvedKind:      getString(m, "involvedObject", "kind"),
		InvolvedName:      getString(m, "involvedObject", "name"),
		Count:             count,
		FirstTimestamp:    getString(m, "firstTimestamp"),
		LastTimestamp:     lastTS,
		CreationTimestamp: getString(m, "metadata", "creationTimestamp"),
		SourceComponent:   getString(m, "source", "component"),
	}
}

func eventSortTime(ev EventItem) time.Time {
	for _, s := range []string{ev.LastTimestamp, ev.CreationTimestamp, ev.FirstTimestamp} {
		if s == "" {
			continue
		}
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
			return t
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// --- Safe nested map accessors ---

func getAny(m map[string]any, keys ...string) (any, bool) {
	var cur any = m
	for _, k := range keys {
		cm, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = cm[k]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

func hasPath(m map[string]any, keys ...string) bool {
	_, ok := getAny(m, keys...)
	return ok
}

func getString(m map[string]any, keys ...string) string {
	v, ok := getAny(m, keys...)
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func getBool(m map[string]any, keys ...string) bool {
	v, ok := getAny(m, keys...)
	if !ok || v == nil {
		return false
	}
	b, _ := v.(bool)
	return b
}

func getInt64(m map[string]any, keys ...string) int64 {
	v, ok := getAny(m, keys...)
	if !ok || v == nil {
		return 0
	}
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	default:
		return 0
	}
}

func getSlice(m map[string]any, keys ...string) ([]any, bool) {
	v, ok := getAny(m, keys...)
	if !ok || v == nil {
		return nil, false
	}
	sl, ok := v.([]any)
	return sl, ok
}

func getStringMap(m map[string]any, keys ...string) map[string]string {
	v, ok := getAny(m, keys...)
	if !ok || v == nil {
		return nil
	}
	rawMap, ok := v.(map[string]any)
	if !ok || len(rawMap) == 0 {
		return nil
	}
	out := make(map[string]string, len(rawMap))
	for k, val := range rawMap {
		if s, ok := val.(string); ok {
			out[k] = s
		}
	}
	return out
}
