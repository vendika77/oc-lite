package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"k8s.io/client-go/rest"
	"oc-lite/internal/demo"
	"oc-lite/internal/kube"
)

func setupTestAPI(t *testing.T) (*httptest.Server, *demo.Environment, *kube.Manager) {
	t.Helper()
	// Use a nonexistent kubeconfig path so local machine files do not affect tests.
	mgr := kube.NewManager("/tmp/oc-lite-nonexistent-kubeconfig-test")
	env := demo.Setup(mgr)
	srv := NewServer(mgr, nil, true)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		ts.Close()
		env.Close()
	})
	return ts, env, mgr
}

func TestAPIContextsAndNoTokenLeak(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	resp, err := http.Get(ts.URL + "/api/contexts")
	if err != nil {
		t.Fatalf("GET /api/contexts: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	raw, _ := io.ReadAll(resp.Body)
	if strings.Contains(string(raw), "demo-token-prod") || strings.Contains(string(raw), "demo-token-staging") {
		t.Fatalf("contexts endpoint leaked bearer token: %s", string(raw))
	}

	var body struct {
		Contexts       []kube.ContextSummary `json:"contexts"`
		CurrentContext string                `json:"currentContext"`
		DemoMode       bool                  `json:"demoMode"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		t.Fatalf("unmarshal contexts: %v", err)
	}
	if !body.DemoMode {
		t.Fatal("expected demoMode = true")
	}
	if len(body.Contexts) != 2 {
		t.Fatalf("got %d contexts, want 2", len(body.Contexts))
	}
	if body.CurrentContext != "ocp-prod-jakarta" {
		t.Fatalf("currentContext = %q, want ocp-prod-jakarta", body.CurrentContext)
	}
}

func TestAPINamespacesAndResources(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	// OpenShift projects API
	resp, err := http.Get(ts.URL + "/api/namespaces?context=ocp-prod-jakarta")
	if err != nil {
		t.Fatalf("GET /api/namespaces: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var nsResp kube.NamespacesResponse
	_ = json.NewDecoder(resp.Body).Decode(&nsResp)
	if !nsResp.IsOpenShift {
		t.Fatal("expected IsOpenShift = true")
	}
	if len(nsResp.Items) != 3 {
		t.Fatalf("got %d namespaces, want 3", len(nsResp.Items))
	}

	kinds := []string{"deployments", "deploymentconfigs", "pods", "secrets", "routes", "events"}
	for _, kind := range kinds {
		r, err := http.Get(ts.URL + "/api/resources/" + kind + "?context=ocp-prod-jakarta&namespace=payments-prod")
		if err != nil {
			t.Fatalf("GET %s: %v", kind, err)
		}
		raw, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d: %s", kind, r.StatusCode, string(raw))
		}
		if kind == "secrets" && strings.Contains(string(raw), "Jkt!Prod9928#LedgerSecret") {
			t.Fatalf("secrets list leaked decoded secret value!")
		}
		var listResp kube.ResourceListResponse
		_ = json.Unmarshal(raw, &listResp)
		if !listResp.Supported || len(listResp.Items) == 0 {
			t.Fatalf("kind %s expected non-empty supported list, got %+v", kind, listResp)
		}
	}
}

func TestAPIYAMLAndDecodedSecret(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	// Default YAML excludes managedFields
	resp, err := http.Get(ts.URL + "/api/yaml/deployments/payments-prod/payment-gateway?context=ocp-prod-jakarta")
	if err != nil {
		t.Fatalf("GET yaml: %v", err)
	}
	var yResp kube.YAMLResponse
	_ = json.NewDecoder(resp.Body).Decode(&yResp)
	resp.Body.Close()
	if !strings.Contains(yResp.YAML, "kind: Deployment") || strings.Contains(yResp.YAML, "managedFields:") {
		t.Fatalf("unexpected YAML output:\n%s", yResp.YAML)
	}

	// With managedFields=true
	resp2, err := http.Get(ts.URL + "/api/yaml/deployments/payments-prod/payment-gateway?context=ocp-prod-jakarta&managedFields=true")
	if err != nil {
		t.Fatalf("GET yaml with managedFields: %v", err)
	}
	var yResp2 kube.YAMLResponse
	_ = json.NewDecoder(resp2.Body).Decode(&yResp2)
	resp2.Body.Close()
	if !strings.Contains(yResp2.YAML, "managedFields:") {
		t.Fatalf("expected managedFields in YAML when managedFields=true")
	}

	// Decoded secret
	sResp, err := http.Get(ts.URL + "/api/secrets/payments-prod/payment-db-credentials/decoded?context=ocp-prod-jakarta")
	if err != nil {
		t.Fatalf("GET decoded secret: %v", err)
	}
	defer sResp.Body.Close()
	if sResp.StatusCode != http.StatusOK {
		t.Fatalf("decoded secret status = %d", sResp.StatusCode)
	}
	var sec kube.SecretDecodedResponse
	_ = json.NewDecoder(sResp.Body).Decode(&sec)
	foundPass := false
	for _, entry := range sec.Entries {
		if entry.Key == "DB_PASSWORD" && entry.Value == "Jkt!Prod9928#LedgerSecret" {
			foundPass = true
		}
	}
	if !foundPass {
		t.Fatalf("decoded secret missing expected DB_PASSWORD value: %+v", sec.Entries)
	}
}

func TestAPIRolloutRestartScaleDeleteAndLogs(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	// 1. Restart Deployment
	postJSON := func(path string, payload any) *http.Response {
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		return r
	}

	r1 := postJSON("/api/actions/restart", map[string]any{
		"context":   "ocp-prod-jakarta",
		"kind":      "deployments",
		"namespace": "payments-prod",
		"name":      "payment-gateway",
	})
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK {
		t.Fatalf("restart deployment status = %d", r1.StatusCode)
	}

	// Verify restartedAt updated in Deployment YAML
	yR, _ := http.Get(ts.URL + "/api/yaml/deployments/payments-prod/payment-gateway?context=ocp-prod-jakarta")
	var yDep kube.YAMLResponse
	_ = json.NewDecoder(yR.Body).Decode(&yDep)
	yR.Body.Close()
	if !strings.Contains(yDep.YAML, "kubectl.kubernetes.io/restartedAt") {
		t.Fatalf("expected restartedAt annotation after restart")
	}

	// 2. Restart DeploymentConfig (instantiate -> latestVersion 14 -> 15)
	r2 := postJSON("/api/actions/restart", map[string]any{
		"context":   "ocp-prod-jakarta",
		"kind":      "deploymentconfigs",
		"namespace": "payments-prod",
		"name":      "legacy-billing-dc",
	})
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK {
		t.Fatalf("restart dc status = %d", r2.StatusCode)
	}
	dcListResp, _ := http.Get(ts.URL + "/api/resources/deploymentconfigs?context=ocp-prod-jakarta&namespace=payments-prod")
	rawDC, _ := io.ReadAll(dcListResp.Body)
	dcListResp.Body.Close()
	if !strings.Contains(string(rawDC), `"latestVersion":15`) {
		t.Fatalf("expected DeploymentConfig latestVersion=15 after instantiate, got %s", string(rawDC))
	}

	// 3. Scale Deployment
	r3 := postJSON("/api/actions/scale", map[string]any{
		"context":   "ocp-prod-jakarta",
		"kind":      "deployments",
		"namespace": "payments-prod",
		"name":      "payment-gateway",
		"replicas":  5,
	})
	r3.Body.Close()
	if r3.StatusCode != http.StatusOK {
		t.Fatalf("scale deployment status = %d", r3.StatusCode)
	}
	depListResp, _ := http.Get(ts.URL + "/api/resources/deployments?context=ocp-prod-jakarta&namespace=payments-prod")
	rawDep, _ := io.ReadAll(depListResp.Body)
	depListResp.Body.Close()
	if !strings.Contains(string(rawDep), `"desiredReplicas":5`) {
		t.Fatalf("expected desiredReplicas=5 after scale, got %s", string(rawDep))
	}

	// 4. Stream Pod Logs (non-follow SSE)
	logResp, err := http.Get(ts.URL + "/api/pods/payments-prod/settlement-worker-64b8d9c5b-r2t7w/logs/stream?context=ocp-prod-jakarta&follow=false")
	if err != nil {
		t.Fatalf("GET pod logs: %v", err)
	}
	logRaw, _ := io.ReadAll(logResp.Body)
	logResp.Body.Close()
	logBody := string(logRaw)
	if !strings.Contains(logBody, "event: log") || !strings.Contains(logBody, "Deadlock detected") || !strings.Contains(logBody, "event: done") {
		t.Fatalf("unexpected SSE log output:\n%s", logBody)
	}

	// 5. Delete Pod
	delReq, _ := http.NewRequest(http.MethodDelete, ts.URL+"/api/pods/payments-prod/notification-svc-8c7b6a5d9-z9p3q?context=ocp-prod-jakarta", nil)
	delResp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatalf("DELETE pod: %v", err)
	}
	delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete pod status = %d", delResp.StatusCode)
	}
}

func TestAPILiveLogStreamingFollow(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/pods/payments-prod/settlement-worker-64b8d9c5b-r2t7w/logs/stream?context=ocp-prod-jakarta&follow=true", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET live logs: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	buf := make([]byte, 4096)
	var collected strings.Builder
	for !strings.Contains(collected.String(), "batch-041") {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			collected.Write(buf[:n])
		}
		if rerr != nil {
			break
		}
	}

	out := collected.String()
	for _, want := range []string{"Booting settlement-worker", "Deadlock detected", "Unhandled exception", "batch-041"} {
		if !strings.Contains(out, want) {
			t.Fatalf("live SSE stream missing %q; got:\n%s", want, out)
		}
	}
}

func TestAPIOCTokenCSRFAndSlashContextNames(t *testing.T) {
	ts, env, mgr := setupTestAPI(t)

	// 1. Add OC token via pasted `oc login` command
	payload, _ := json.Marshal(map[string]any{
		"name":       "Custom Token Session",
		"rawCommand": "oc login --token=" + env.ProdTok + " --server=" + env.ProdURL + " --namespace=payments-prod",
	})
	resp, err := http.Post(ts.URL+"/api/contexts/oc-token", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatalf("POST oc-token: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST oc-token status = %d: %s", resp.StatusCode, string(raw))
	}
	if strings.Contains(string(raw), env.ProdTok) {
		t.Fatalf("oc-token response leaked token!")
	}

	// 2. Reject cross-origin CSRF mutating request
	csrfReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/api/actions/restart", bytes.NewReader([]byte(`{}`)))
	csrfReq.Header.Set("Origin", "https://evil.example")
	csrfResp, err := http.DefaultClient.Do(csrfReq)
	if err != nil {
		t.Fatalf("CSRF req error: %v", err)
	}
	csrfResp.Body.Close()
	if csrfResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for cross-origin POST, got %d", csrfResp.StatusCode)
	}

	// 3. OpenShift context name with `/` and `:` works cleanly across endpoints
	slashCtx := "payments-prod/api-ocp-local:6443/ops-user"
	mgr.RegisterDemoContext(kube.ContextSummary{
		ID:               slashCtx,
		Name:             slashCtx,
		Server:           env.ProdURL,
		DefaultNamespace: "payments-prod",
	}, &rest.Config{
		Host:        env.ProdURL,
		BearerToken: env.ProdTok,
	})

	qCtx := url.QueryEscape(slashCtx)
	rNS, err := http.Get(ts.URL + "/api/namespaces?context=" + qCtx)
	if err != nil {
		t.Fatalf("GET namespaces with slash context: %v", err)
	}
	rNS.Body.Close()
	if rNS.StatusCode != http.StatusOK {
		t.Fatalf("slash context namespaces status = %d, want 200", rNS.StatusCode)
	}

	rDep, err := http.Get(ts.URL + "/api/resources/deployments?context=" + qCtx + "&namespace=payments-prod")
	if err != nil {
		t.Fatalf("GET deployments with slash context: %v", err)
	}
	rDep.Body.Close()
	if rDep.StatusCode != http.StatusOK {
		t.Fatalf("slash context deployments status = %d, want 200", rDep.StatusCode)
	}
}

func TestAPIWorkloadAggregatedLogs(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	// 1. List workload pods
	resp, err := http.Get(ts.URL + "/api/workloads/deployments/payments-prod/payment-gateway/pods?context=ocp-prod-jakarta")
	if err != nil {
		t.Fatalf("GET workload pods: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var podRes struct {
		Pods []kube.PodItem `json:"pods"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&podRes)
	if len(podRes.Pods) != 2 {
		t.Fatalf("expected 2 pods for payment-gateway, got %d", len(podRes.Pods))
	}

	// 2. Aggregated SSE log stream (finite)
	logResp, err := http.Get(ts.URL + "/api/workloads/deployments/payments-prod/payment-gateway/logs/stream?context=ocp-prod-jakarta&follow=false")
	if err != nil {
		t.Fatalf("GET aggregated logs: %v", err)
	}
	raw, _ := io.ReadAll(logResp.Body)
	logResp.Body.Close()
	body := string(raw)
	for _, want := range []string{
		"event: meta",
		"payment-gateway-7d9c6b4f8-k9x2p",
		"payment-gateway-7d9c6b4f8-m4q8v",
		"event: log",
		"event: done",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("aggregated log SSE missing %q:\n%s", want, body)
		}
	}
}

func TestAPIPodOverview(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	resp, err := http.Get(ts.URL + "/api/pods/payments-prod/settlement-worker-64b8d9c5b-r2t7w/overview?context=ocp-prod-jakarta")
	if err != nil {
		t.Fatalf("GET pod overview: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var ov kube.PodOverviewResponse
	if err := json.NewDecoder(resp.Body).Decode(&ov); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if ov.Status != "CrashLoopBackOff" {
		t.Fatalf("status = %q, want CrashLoopBackOff", ov.Status)
	}
	if len(ov.Containers) != 1 || ov.Containers[0].LastStateReason != "OOMKilled" {
		t.Fatalf("expected OOMKilled lastStateReason, got %+v", ov.Containers)
	}
	if ov.Containers[0].LastExitCode == nil || *ov.Containers[0].LastExitCode != 137 {
		t.Fatalf("expected LastExitCode=137, got %+v", ov.Containers[0].LastExitCode)
	}
	if len(ov.Volumes) < 2 {
		t.Fatalf("expected volumes populated, got %+v", ov.Volumes)
	}
	if len(ov.Events) == 0 || ov.Events[0].Reason != "BackOff" {
		t.Fatalf("expected pod-specific BackOff event, got %+v", ov.Events)
	}
}

func TestAPIUpdateYAMLConfigMapAndSecret(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	putJSON := func(path string, payload any) *http.Response {
		b, _ := json.Marshal(payload)
		req, _ := http.NewRequest(http.MethodPut, ts.URL+path, bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("PUT %s: %v", path, err)
		}
		return r
	}

	// 1. Update ConfigMap data
	rCM := putJSON("/api/configmaps/payments-prod/feature-flags/data?context=ocp-prod-jakarta", map[string]any{
		"data": map[string]string{
			"ENABLE_QRIS_V2":   "true",
			"MAINTENANCE_MODE": "true",
			"NEW_FLAG":         "enabled",
		},
	})
	rCM.Body.Close()
	if rCM.StatusCode != http.StatusOK {
		t.Fatalf("PUT configmap status = %d", rCM.StatusCode)
	}
	cmGet, _ := http.Get(ts.URL + "/api/configmaps/payments-prod/feature-flags/detail?context=ocp-prod-jakarta")
	var cmDetail kube.ConfigMapDetailResponse
	_ = json.NewDecoder(cmGet.Body).Decode(&cmDetail)
	cmGet.Body.Close()
	foundNewFlag := false
	for _, e := range cmDetail.Entries {
		if e.Key == "NEW_FLAG" && e.Value == "enabled" {
			foundNewFlag = true
		}
	}
	if !foundNewFlag {
		t.Fatalf("updated ConfigMap missing NEW_FLAG: %+v", cmDetail.Entries)
	}

	// 2. Update Secret data (update DB_PORT, add NEW_TOKEN, remove SMTP_API_KEY)
	rSec := putJSON("/api/secrets/payments-prod/payment-db-credentials/data?context=ocp-prod-jakarta", map[string]any{
		"entries": map[string]string{
			"DB_PORT":   "6432",
			"NEW_TOKEN": "tok-live-999",
		},
		"removeKeys": []string{"SMTP_API_KEY"},
	})
	rSec.Body.Close()
	if rSec.StatusCode != http.StatusOK {
		t.Fatalf("PUT secret status = %d", rSec.StatusCode)
	}
	secGet, _ := http.Get(ts.URL + "/api/secrets/payments-prod/payment-db-credentials/decoded?context=ocp-prod-jakarta")
	var secDec kube.SecretDecodedResponse
	_ = json.NewDecoder(secGet.Body).Decode(&secDec)
	secGet.Body.Close()
	var gotPort, gotNew string
	hasSMTP := false
	for _, e := range secDec.Entries {
		if e.Key == "DB_PORT" {
			gotPort = e.Value
		}
		if e.Key == "NEW_TOKEN" {
			gotNew = e.Value
		}
		if e.Key == "SMTP_API_KEY" {
			hasSMTP = true
		}
	}
	if gotPort != "6432" || gotNew != "tok-live-999" || hasSMTP {
		t.Fatalf("unexpected secret state after update: port=%q new=%q hasSMTP=%v", gotPort, gotNew, hasSMTP)
	}

	// 3. Update Resource YAML (ConfigMap) & verify mismatch rejection
	yGet, _ := http.Get(ts.URL + "/api/yaml/configmaps/payments-prod/feature-flags?context=ocp-prod-jakarta")
	var yObj kube.YAMLResponse
	_ = json.NewDecoder(yGet.Body).Decode(&yObj)
	yGet.Body.Close()

	editedYAML := strings.Replace(yObj.YAML, "NEW_FLAG: enabled", "NEW_FLAG: yaml-edited", 1)
	rYAML := putJSON("/api/yaml/configmaps/payments-prod/feature-flags?context=ocp-prod-jakarta", map[string]any{
		"yaml": editedYAML,
	})
	rYAML.Body.Close()
	if rYAML.StatusCode != http.StatusOK {
		t.Fatalf("PUT yaml status = %d", rYAML.StatusCode)
	}

	// Reject mismatched metadata.name
	badYAML := strings.Replace(editedYAML, "name: feature-flags", "name: wrong-name", 1)
	rBad := putJSON("/api/yaml/configmaps/payments-prod/feature-flags?context=ocp-prod-jakarta", map[string]any{
		"yaml": badYAML,
	})
	rBad.Body.Close()
	if rBad.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for mismatched metadata.name, got %d", rBad.StatusCode)
	}
}

func TestAPILargePodListChunkedPagination(t *testing.T) {
	const totalPods = 1250
	pagesRequested := 0

	largeK8s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/pods" {
			http.NotFound(w, r)
			return
		}
		pagesRequested++
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		if limit <= 0 {
			limit = totalPods
		}
		offset, _ := strconv.Atoi(r.URL.Query().Get("continue"))
		end := offset + limit
		if end > totalPods {
			end = totalPods
		}
		nextContinue := ""
		if end < totalPods {
			nextContinue = strconv.Itoa(end)
		}

		items := make([]map[string]any, 0, end-offset)
		for i := offset; i < end; i++ {
			items = append(items, map[string]any{
				"metadata": map[string]any{
					"name":              fmt.Sprintf("worker-pod-%04d", i),
					"namespace":         fmt.Sprintf("ns-%d", i%5),
					"creationTimestamp": "2026-12-08T00:00:00Z",
				},
				"spec": map[string]any{
					"nodeName":   "worker-01",
					"containers": []any{map[string]any{"name": "app", "image": "app:v1"}},
				},
				"status": map[string]any{
					"phase": "Running",
					"containerStatuses": []any{
						map[string]any{
							"name":  "app",
							"ready": true,
							"state": map[string]any{"running": map[string]any{}},
						},
					},
				},
			})
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"apiVersion": "v1",
			"kind":       "PodList",
			"metadata":   map[string]any{"continue": nextContinue},
			"items":      items,
		})
	}))
	defer largeK8s.Close()

	mgr := kube.NewManager("/tmp/oc-lite-nonexistent-kubeconfig-test")
	mgr.RegisterDemoContext(kube.ContextSummary{
		ID:     "large-ocp",
		Name:   "large-ocp",
		Server: largeK8s.URL,
	}, &rest.Config{Host: largeK8s.URL})

	srv := NewServer(mgr, nil, false)
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/resources/pods?context=large-ocp&namespace=_all")
	if err != nil {
		t.Fatalf("GET large pods: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var listRes kube.ResourceListResponse
	if err := json.NewDecoder(resp.Body).Decode(&listRes); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(listRes.Items) != totalPods {
		t.Fatalf("got %d pods, want %d", len(listRes.Items), totalPods)
	}
	if pagesRequested != 5 {
		t.Fatalf("expected 5 chunked pages (250x5), got %d", pagesRequested)
	}
}

func TestAPICompareResourcesAndSecretDrift(t *testing.T) {
	ts, _, _ := setupTestAPI(t)

	// 1. Cross-cluster Deployment comparison (staging vs prod)
	depPayload := `{"kind":"deployments","left":{"context":"ocp-prod-jakarta","namespace":"payments-prod","name":"payment-gateway"},"right":{"context":"ocp-staging-dev","namespace":"payments-staging","name":"payment-gateway"},"ignoreNoise":true,"ignoreNamespace":true}`
	resp, err := http.Post(ts.URL+"/api/compare", "application/json", strings.NewReader(depPayload))
	if err != nil {
		t.Fatalf("POST /api/compare deployments: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("compare deployments status = %d, body = %s", resp.StatusCode, string(body))
	}
	var depRes compareResponse
	if err := json.NewDecoder(resp.Body).Decode(&depRes); err != nil {
		t.Fatalf("decode compare deployments: %v", err)
	}
	if depRes.Identical {
		t.Fatalf("expected deployment drift between prod and staging, got identical")
	}
	if depRes.Added == 0 || depRes.Removed == 0 {
		t.Fatalf("expected non-zero added/removed lines, got +%d/-%d", depRes.Added, depRes.Removed)
	}
	if strings.Contains(depRes.LeftYAML, "creationTimestamp:") || strings.Contains(depRes.LeftYAML, "\nstatus:") {
		t.Fatalf("expected runtime noise stripped when ignoreNoise=true")
	}

	// 2. Cross-cluster ConfigMap key drift comparison
	cmPayload := `{"kind":"configmaps","left":{"context":"ocp-prod-jakarta","namespace":"payments-prod","name":"payment-gateway-config"},"right":{"context":"ocp-staging-dev","namespace":"payments-staging","name":"staging-config"},"ignoreNoise":true,"ignoreNamespace":true}`
	resp2, err := http.Post(ts.URL+"/api/compare", "application/json", strings.NewReader(cmPayload))
	if err != nil {
		t.Fatalf("POST /api/compare configmaps: %v", err)
	}
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp2.Body)
		t.Fatalf("compare configmaps status = %d, body = %s", resp2.StatusCode, string(body))
	}
	var cmRes compareResponse
	if err := json.NewDecoder(resp2.Body).Decode(&cmRes); err != nil {
		t.Fatalf("decode compare configmaps: %v", err)
	}
	if cmRes.KeySummary == nil || cmRes.KeySummary.Total == 0 {
		t.Fatalf("expected ConfigMap key summary, got %+v", cmRes.KeySummary)
	}

	// 3. Cross-cluster Secret key drift comparison (masked by default — zero plaintext leak)
	secPayload := `{"kind":"secrets","left":{"context":"ocp-prod-jakarta","namespace":"payments-prod","name":"payment-db-credentials"},"right":{"context":"ocp-staging-dev","namespace":"payments-staging","name":"staging-db-credentials"},"ignoreNoise":true,"ignoreNamespace":true,"revealSecrets":false}`
	resp3, err := http.Post(ts.URL+"/api/compare", "application/json", strings.NewReader(secPayload))
	if err != nil {
		t.Fatalf("POST /api/compare secrets: %v", err)
	}
	defer resp3.Body.Close()
	if resp3.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp3.Body)
		t.Fatalf("compare secrets status = %d, body = %s", resp3.StatusCode, string(body))
	}
	var secRes compareResponse
	if err := json.NewDecoder(resp3.Body).Decode(&secRes); err != nil {
		t.Fatalf("decode compare secrets: %v", err)
	}
	if !secRes.SecretsMasked {
		t.Fatalf("expected secretsMasked=true by default")
	}
	if len(secRes.KeyDiffs) == 0 {
		t.Fatalf("expected Secret key diffs, got 0")
	}
	for _, kd := range secRes.KeyDiffs {
		if kd.LeftValue != "" || kd.RightValue != "" {
			t.Fatalf("secret plaintext leaked in masked compare for key %q", kd.Key)
		}
		if kd.LeftPresent && len(kd.LeftHash) != 8 {
			t.Fatalf("expected 8-char sha256 fingerprint for left key %q, got %q", kd.Key, kd.LeftHash)
		}
	}
}



