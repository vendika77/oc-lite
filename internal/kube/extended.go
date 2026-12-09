package kube

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"sigs.k8s.io/yaml"
)

// OwnerRefItem summarizes a Kubernetes metadata.ownerReferences entry.
type OwnerRefItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
}

// PodConditionItem summarizes a Pod status condition.
type PodConditionItem struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"lastTransitionTime,omitempty"`
}

// VolumeMountInfo summarizes a container volume mount.
type VolumeMountInfo struct {
	Name      string `json:"name"`
	MountPath string `json:"mountPath"`
	ReadOnly  bool   `json:"readOnly,omitempty"`
}

// PodVolumeInfo summarizes a Pod volume and its backing source.
type PodVolumeInfo struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Source    string `json:"source,omitempty"`
	RefKind   string `json:"refKind,omitempty"` // "secrets" | "configmaps" when clickable
	RefName   string `json:"refName,omitempty"`
}

// ContainerDetailInfo holds detailed runtime, resource, probe, and mount info for Pod Overview.
type ContainerDetailInfo struct {
	Name            string            `json:"name"`
	Image           string            `json:"image"`
	IsInit          bool              `json:"isInit"`
	Ready           bool              `json:"ready"`
	RestartCount    int64             `json:"restartCount"`
	State           string            `json:"state"`
	StateReason     string            `json:"stateReason,omitempty"`
	StateMessage    string            `json:"stateMessage,omitempty"`
	ExitCode        *int64            `json:"exitCode,omitempty"`
	LastStateReason string            `json:"lastStateReason,omitempty"`
	LastExitCode    *int64            `json:"lastExitCode,omitempty"`
	LastFinishedAt  string            `json:"lastFinishedAt,omitempty"`
	CPURequest      string            `json:"cpuRequest,omitempty"`
	CPULimit        string            `json:"cpuLimit,omitempty"`
	MemoryRequest   string            `json:"memoryRequest,omitempty"`
	MemoryLimit     string            `json:"memoryLimit,omitempty"`
	Ports           []string          `json:"ports,omitempty"`
	LivenessProbe   string            `json:"livenessProbe,omitempty"`
	ReadinessProbe  string            `json:"readinessProbe,omitempty"`
	StartupProbe    string            `json:"startupProbe,omitempty"`
	EnvFromRefs     []OwnerRefItem    `json:"envFromRefs,omitempty"`
	VolumeMounts    []VolumeMountInfo `json:"volumeMounts,omitempty"`
}

// PodOverviewResponse is the structured describe/overview payload for a single Pod.
type PodOverviewResponse struct {
	Name              string                `json:"name"`
	Namespace         string                `json:"namespace"`
	Phase             string                `json:"phase"`
	Status            string                `json:"status"`
	QoSClass          string                `json:"qosClass,omitempty"`
	NodeName          string                `json:"nodeName,omitempty"`
	PodIP             string                `json:"podIP,omitempty"`
	HostIP            string                `json:"hostIP,omitempty"`
	ServiceAccount    string                `json:"serviceAccount,omitempty"`
	RestartPolicy     string                `json:"restartPolicy,omitempty"`
	CreationTimestamp string                `json:"creationTimestamp"`
	Labels            map[string]string     `json:"labels,omitempty"`
	Annotations       map[string]string     `json:"annotations,omitempty"`
	OwnerReferences   []OwnerRefItem        `json:"ownerReferences"`
	Conditions        []PodConditionItem    `json:"conditions"`
	Containers        []ContainerDetailInfo `json:"containers"`
	Volumes           []PodVolumeInfo       `json:"volumes"`
	Events            []EventItem           `json:"events"`
}

// ListWorkloadPods resolves the label selector of a Deployment, DeploymentConfig, StatefulSet,
// or DaemonSet and returns all matching Pods in the same namespace.
func (c *Client) ListWorkloadPods(ctx context.Context, kind, namespace, name string) ([]PodItem, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok || !spec.Restartable {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    fmt.Sprintf("workload pod lookup not supported for %q", kind),
		}
	}
	if namespace == "" || name == "" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    "namespace and name are required",
		}
	}

	wPath := fmt.Sprintf("%s/namespaces/%s/%s/%s", spec.GroupPath, url.PathEscape(namespace), spec.Resource, url.PathEscape(name))
	raw, err := c.doJSON(ctx, http.MethodGet, wPath, "", nil)
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse workload JSON: %w", err)
	}

	selectorMap := extractWorkloadSelector(spec.Kind, doc)
	basePodPath := fmt.Sprintf("/api/v1/namespaces/%s/pods", url.PathEscape(namespace))
	labelSelector := ""
	if len(selectorMap) > 0 {
		pairs := make([]string, 0, len(selectorMap))
		for k, v := range selectorMap {
			pairs = append(pairs, fmt.Sprintf("%s=%s", k, v))
		}
		sort.Strings(pairs)
		labelSelector = strings.Join(pairs, ",")
	}

	pods := make([]PodItem, 0, 32)
	continueToken := ""
	for page := 0; page < 20; page++ {
		q := url.Values{}
		q.Set("limit", "500")
		if labelSelector != "" {
			q.Set("labelSelector", labelSelector)
		}
		if continueToken != "" {
			q.Set("continue", continueToken)
		}

		rawPods, err := c.doJSON(ctx, http.MethodGet, basePodPath+"?"+q.Encode(), "", nil)
		if err != nil {
			return nil, err
		}

		var podList struct {
			Metadata struct {
				Continue string `json:"continue"`
			} `json:"metadata"`
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(rawPods, &podList); err != nil {
			return nil, fmt.Errorf("parse pod list JSON: %w", err)
		}

		for _, rawItem := range podList.Items {
			var m map[string]any
			if err := json.Unmarshal(rawItem, &m); err != nil {
				continue
			}
			p := normalizePod(m)
			// If no selector was found on the workload, fallback to prefix matching by workload name.
			if len(selectorMap) == 0 && !strings.HasPrefix(p.Name, name+"-") && p.Name != name {
				continue
			}
			pods = append(pods, p)
		}

		nextToken := strings.TrimSpace(podList.Metadata.Continue)
		if nextToken == "" || nextToken == continueToken {
			break
		}
		continueToken = nextToken
	}

	sort.Slice(pods, func(i, j int) bool { return pods[i].Name < pods[j].Name })
	return pods, nil
}

func extractWorkloadSelector(kind string, doc map[string]any) map[string]string {
	if kind == "deploymentconfigs" {
		if m := getStringMap(doc, "spec", "selector"); len(m) > 0 {
			return m
		}
	}
	if m := getStringMap(doc, "spec", "selector", "matchLabels"); len(m) > 0 {
		return m
	}
	if m := getStringMap(doc, "spec", "template", "metadata", "labels"); len(m) > 0 {
		return m
	}
	return nil
}

// GetPodOverview fetches a Pod's full details and its related Events for the Overview/Describe drawer tab.
func (c *Client) GetPodOverview(ctx context.Context, namespace, name string) (*PodOverviewResponse, error) {
	if namespace == "" || name == "" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    "namespace and pod name are required",
		}
	}

	podPath := fmt.Sprintf("/api/v1/namespaces/%s/pods/%s", url.PathEscape(namespace), url.PathEscape(name))
	raw, err := c.doJSON(ctx, http.MethodGet, podPath, "", nil)
	if err != nil {
		return nil, err
	}

	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse pod JSON: %w", err)
	}

	summary := normalizePod(doc)

	// Owner references
	owners := []OwnerRefItem{}
	if rawOwners, ok := getSlice(doc, "metadata", "ownerReferences"); ok {
		for _, o := range rawOwners {
			if om, ok := o.(map[string]any); ok {
				owners = append(owners, OwnerRefItem{
					Kind: getString(om, "kind"),
					Name: getString(om, "name"),
				})
			}
		}
	}

	// Conditions
	conditions := []PodConditionItem{}
	if rawConds, ok := getSlice(doc, "status", "conditions"); ok {
		for _, cd := range rawConds {
			if cm, ok := cd.(map[string]any); ok {
				conditions = append(conditions, PodConditionItem{
					Type:               getString(cm, "type"),
					Status:             getString(cm, "status"),
					Reason:             getString(cm, "reason"),
					Message:            getString(cm, "message"),
					LastTransitionTime: getString(cm, "lastTransitionTime"),
				})
			}
		}
	}

	// Container status maps
	statusByName := map[string]map[string]any{}
	if cs, ok := getSlice(doc, "status", "containerStatuses"); ok {
		for _, e := range cs {
			if em, ok := e.(map[string]any); ok {
				statusByName[getString(em, "name")] = em
			}
		}
	}
	initStatusByName := map[string]map[string]any{}
	if ics, ok := getSlice(doc, "status", "initContainerStatuses"); ok {
		for _, e := range ics {
			if em, ok := e.(map[string]any); ok {
				initStatusByName[getString(em, "name")] = em
			}
		}
	}

	containers := []ContainerDetailInfo{}
	if specContainers, ok := getSlice(doc, "spec", "containers"); ok {
		for _, sc := range specContainers {
			if cm, ok := sc.(map[string]any); ok {
				containers = append(containers, buildContainerDetail(cm, statusByName[getString(cm, "name")], false, summary.Phase))
			}
		}
	}
	if initContainers, ok := getSlice(doc, "spec", "initContainers"); ok {
		for _, sc := range initContainers {
			if cm, ok := sc.(map[string]any); ok {
				containers = append(containers, buildContainerDetail(cm, initStatusByName[getString(cm, "name")], true, summary.Phase))
			}
		}
	}

	// Volumes
	volumes := []PodVolumeInfo{}
	if rawVols, ok := getSlice(doc, "spec", "volumes"); ok {
		for _, v := range rawVols {
			if vm, ok := v.(map[string]any); ok {
				volumes = append(volumes, parsePodVolume(vm))
			}
		}
	}

	// Pod-specific Events (best-effort; do not fail overview if RBAC forbids events)
	events := c.listPodEvents(ctx, namespace, name)

	return &PodOverviewResponse{
		Name:              summary.Name,
		Namespace:         summary.Namespace,
		Phase:             summary.Phase,
		Status:            summary.Status,
		QoSClass:          getString(doc, "status", "qosClass"),
		NodeName:          summary.NodeName,
		PodIP:             summary.PodIP,
		HostIP:            getString(doc, "status", "hostIP"),
		ServiceAccount:    getString(doc, "spec", "serviceAccountName"),
		RestartPolicy:     getString(doc, "spec", "restartPolicy"),
		CreationTimestamp: summary.CreationTimestamp,
		Labels:            summary.Labels,
		Annotations:       getStringMap(doc, "metadata", "annotations"),
		OwnerReferences:   owners,
		Conditions:        conditions,
		Containers:        containers,
		Volumes:           volumes,
		Events:            events,
	}, nil
}

func (c *Client) listPodEvents(ctx context.Context, namespace, podName string) []EventItem {
	fs := url.QueryEscape(fmt.Sprintf("involvedObject.name=%s,involvedObject.kind=Pod", podName))
	path := fmt.Sprintf("/api/v1/namespaces/%s/events?fieldSelector=%s", url.PathEscape(namespace), fs)
	raw, err := c.doJSON(ctx, http.MethodGet, path, "", nil)
	if err != nil {
		return []EventItem{}
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return []EventItem{}
	}
	rawItems, _ := doc["items"].([]any)
	out := make([]EventItem, 0, len(rawItems))
	for _, it := range rawItems {
		if m, ok := it.(map[string]any); ok {
			ev := normalizeEvent(m)
			if ev.InvolvedName == podName {
				out = append(out, ev)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return eventSortTime(out[i]).After(eventSortTime(out[j]))
	})
	return out
}

func buildContainerDetail(specMap, stMap map[string]any, isInit bool, fallbackPhase string) ContainerDetailInfo {
	detail := ContainerDetailInfo{
		Name:          getString(specMap, "name"),
		Image:         getString(specMap, "image"),
		IsInit:        isInit,
		State:         fallbackPhase,
		CPURequest:    getString(specMap, "resources", "requests", "cpu"),
		CPULimit:      getString(specMap, "resources", "limits", "cpu"),
		MemoryRequest: getString(specMap, "resources", "requests", "memory"),
		MemoryLimit:   getString(specMap, "resources", "limits", "memory"),
		LivenessProbe: formatProbeSummary(specMap["livenessProbe"]),
		ReadinessProbe: formatProbeSummary(specMap["readinessProbe"]),
		StartupProbe:  formatProbeSummary(specMap["startupProbe"]),
	}

	if ports, ok := getSlice(specMap, "ports"); ok {
		for _, p := range ports {
			if pm, ok := p.(map[string]any); ok {
				cp := getInt64(pm, "containerPort")
				proto := getString(pm, "protocol")
				if proto == "" {
					proto = "TCP"
				}
				pname := getString(pm, "name")
				if pname != "" {
					detail.Ports = append(detail.Ports, fmt.Sprintf("%s:%d/%s", pname, cp, proto))
				} else {
					detail.Ports = append(detail.Ports, fmt.Sprintf("%d/%s", cp, proto))
				}
			}
		}
	}

	if envFrom, ok := getSlice(specMap, "envFrom"); ok {
		for _, ef := range envFrom {
			if efm, ok := ef.(map[string]any); ok {
				if n := getString(efm, "secretRef", "name"); n != "" {
					detail.EnvFromRefs = append(detail.EnvFromRefs, OwnerRefItem{Kind: "Secret", Name: n})
				}
				if n := getString(efm, "configMapRef", "name"); n != "" {
					detail.EnvFromRefs = append(detail.EnvFromRefs, OwnerRefItem{Kind: "ConfigMap", Name: n})
				}
			}
		}
	}

	if mounts, ok := getSlice(specMap, "volumeMounts"); ok {
		for _, vm := range mounts {
			if vmm, ok := vm.(map[string]any); ok {
				detail.VolumeMounts = append(detail.VolumeMounts, VolumeMountInfo{
					Name:      getString(vmm, "name"),
					MountPath: getString(vmm, "mountPath"),
					ReadOnly:  getBool(vmm, "readOnly"),
				})
			}
		}
	}

	if stMap != nil {
		detail.Ready = getBool(stMap, "ready")
		detail.RestartCount = getInt64(stMap, "restartCount")
		if stateMap, ok := stMap["state"].(map[string]any); ok {
			if w, ok := stateMap["waiting"].(map[string]any); ok {
				detail.State = "Waiting"
				detail.StateReason = getString(w, "reason")
				detail.StateMessage = getString(w, "message")
			} else if t, ok := stateMap["terminated"].(map[string]any); ok {
				detail.State = "Terminated"
				detail.StateReason = getString(t, "reason")
				detail.StateMessage = getString(t, "message")
				code := getInt64(t, "exitCode")
				detail.ExitCode = &code
			} else if _, ok := stateMap["running"].(map[string]any); ok {
				detail.State = "Running"
			}
		}
		if lastMap, ok := stMap["lastState"].(map[string]any); ok {
			if lt, ok := lastMap["terminated"].(map[string]any); ok {
				detail.LastStateReason = getString(lt, "reason")
				detail.LastFinishedAt = getString(lt, "finishedAt")
				code := getInt64(lt, "exitCode")
				detail.LastExitCode = &code
			}
		}
	}

	return detail
}

func formatProbeSummary(raw any) string {
	pm, ok := raw.(map[string]any)
	if !ok || len(pm) == 0 {
		return ""
	}
	if httpGet, ok := pm["httpGet"].(map[string]any); ok {
		path := getString(httpGet, "path")
		port, _ := getAny(httpGet, "port")
		return fmt.Sprintf("HTTP GET %s:%v", path, port)
	}
	if tcp, ok := pm["tcpSocket"].(map[string]any); ok {
		port, _ := getAny(tcp, "port")
		return fmt.Sprintf("TCP :%v", port)
	}
	if execObj, ok := pm["exec"].(map[string]any); ok {
		if cmds, ok := getSlice(execObj, "command"); ok {
			parts := make([]string, 0, len(cmds))
			for _, c := range cmds {
				parts = append(parts, fmt.Sprintf("%v", c))
			}
			return "exec " + strings.Join(parts, " ")
		}
	}
	return "configured"
}

func parsePodVolume(vm map[string]any) PodVolumeInfo {
	info := PodVolumeInfo{
		Name: getString(vm, "name"),
		Type: "Other",
	}
	switch {
	case hasPath(vm, "secret"):
		name := getString(vm, "secret", "secretName")
		info.Type = "Secret"
		info.Source = name
		info.RefKind = "secrets"
		info.RefName = name
	case hasPath(vm, "configMap"):
		name := getString(vm, "configMap", "name")
		info.Type = "ConfigMap"
		info.Source = name
		info.RefKind = "configmaps"
		info.RefName = name
	case hasPath(vm, "persistentVolumeClaim"):
		info.Type = "PVC"
		info.Source = getString(vm, "persistentVolumeClaim", "claimName")
	case hasPath(vm, "emptyDir"):
		info.Type = "EmptyDir"
		info.Source = getString(vm, "emptyDir", "medium")
		if info.Source == "" {
			info.Source = "disk"
		}
	case hasPath(vm, "projected"):
		info.Type = "Projected"
		info.Source = "serviceAccountToken / config"
	case hasPath(vm, "hostPath"):
		info.Type = "HostPath"
		info.Source = getString(vm, "hostPath", "path")
	}
	return info
}

// UpdateResourceYAML parses user-edited YAML, validates metadata identity, and applies it via PUT.
func (c *Client) UpdateResourceYAML(ctx context.Context, kind, namespace, name, yamlContent string) (*ActionResponse, error) {
	spec, ok := GetResourceSpec(kind)
	if !ok || spec.Kind == "events" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    fmt.Sprintf("editing YAML is not supported for %q", kind),
		}
	}
	if namespace == "" || name == "" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    "namespace and name are required",
		}
	}
	if strings.TrimSpace(yamlContent) == "" {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "BadRequest",
			Message:    "YAML content cannot be empty",
		}
	}

	jsonBytes, err := yaml.YAMLToJSON([]byte(yamlContent))
	if err != nil {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "InvalidYAML",
			Message:    fmt.Sprintf("YAML syntax error: %v", err),
		}
	}

	var doc map[string]any
	if err := json.Unmarshal(jsonBytes, &doc); err != nil {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "InvalidYAML",
			Message:    fmt.Sprintf("YAML must represent a Kubernetes object: %v", err),
		}
	}

	meta, ok := doc["metadata"].(map[string]any)
	if !ok {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "InvalidMetadata",
			Message:    "YAML object is missing metadata block",
		}
	}
	if metaName, _ := meta["name"].(string); metaName != "" && metaName != name {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "ImmutableField",
			Message:    fmt.Sprintf("metadata.name (%q) must match target resource %q", metaName, name),
		}
	}
	if metaNS, _ := meta["namespace"].(string); metaNS != "" && metaNS != namespace {
		return nil, &APIError{
			StatusCode: http.StatusBadRequest,
			Reason:     "ImmutableField",
			Message:    fmt.Sprintf("metadata.namespace (%q) must match target namespace %q", metaNS, namespace),
		}
	}
	meta["name"] = name
	meta["namespace"] = namespace

	payload, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("%s/namespaces/%s/%s/%s", spec.GroupPath, url.PathEscape(namespace), spec.Resource, url.PathEscape(name))
	if _, err := c.doJSON(ctx, http.MethodPut, path, "application/json", payload); err != nil {
		return nil, err
	}

	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Updated %s %s/%s", spec.Kind, namespace, name),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// UpdateConfigMapData replaces the string `data` map of a ConfigMap while preserving metadata and binaryData.
func (c *Client) UpdateConfigMapData(ctx context.Context, namespace, name string, data map[string]string) (*ActionResponse, error) {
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

	newData := make(map[string]any, len(data))
	for k, v := range data {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "InvalidKey", Message: "ConfigMap key cannot be empty"}
		}
		newData[trimmedKey] = v
	}
	doc["data"] = newData

	payload, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if _, err := c.doJSON(ctx, http.MethodPut, path, "application/json", payload); err != nil {
		return nil, err
	}

	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Updated ConfigMap %s/%s (%d keys)", namespace, name, len(newData)),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}, nil
}

// UpdateSecretData updates plaintext Secret entries (auto Base64-encoded) and deletes removed keys while preserving untouched binary keys.
func (c *Client) UpdateSecretData(ctx context.Context, namespace, name string, entries map[string]string, removeKeys []string) (*ActionResponse, error) {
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

	dataMap, _ := doc["data"].(map[string]any)
	if dataMap == nil {
		dataMap = map[string]any{}
	}

	for _, rk := range removeKeys {
		delete(dataMap, rk)
	}
	for k, v := range entries {
		trimmedKey := strings.TrimSpace(k)
		if trimmedKey == "" {
			return nil, &APIError{StatusCode: http.StatusBadRequest, Reason: "InvalidKey", Message: "Secret key cannot be empty"}
		}
		dataMap[trimmedKey] = base64.StdEncoding.EncodeToString([]byte(v))
	}
	doc["data"] = dataMap
	delete(doc, "stringData")

	payload, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if _, err := c.doJSON(ctx, http.MethodPut, path, "application/json", payload); err != nil {
		return nil, err
	}

	return &ActionResponse{
		OK:        true,
		Message:   fmt.Sprintf("Updated Secret %s/%s (%d keys)", namespace, name, len(dataMap)),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
	}, nil
}
