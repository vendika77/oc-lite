package demo

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"time"

	"k8s.io/client-go/rest"
	"oc-lite/internal/kube"
)

// Environment holds the running demo OpenShift mock servers.
type Environment struct {
	servers []*httptest.Server
	ProdURL string
	ProdTok string
}

// Close shuts down all demo mock servers.
func (e *Environment) Close() {
	for _, s := range e.servers {
		s.Close()
	}
}

// Setup registers two realistic OpenShift mock clusters into the provided kube.Manager.
func Setup(mgr *kube.Manager) *Environment {
	prodCluster := newMockCluster("ocp-prod-jakarta", "prod", "demo-token-prod")
	prodSrv := httptest.NewServer(prodCluster.handler())

	stagingCluster := newMockCluster("ocp-staging-dev", "staging", "demo-token-staging")
	stagingSrv := httptest.NewServer(stagingCluster.handler())

	mgr.RegisterDemoContext(kube.ContextSummary{
		ID:               "ocp-prod-jakarta",
		Name:             "ocp-prod-jakarta",
		Cluster:          "api.prod-jkt.ocp.internal:6443",
		User:             "ops-lead",
		Server:           prodSrv.URL,
		DefaultNamespace: "payments-prod",
		IsCurrent:        true,
	}, &rest.Config{
		Host:        prodSrv.URL,
		BearerToken: "demo-token-prod",
	})

	mgr.RegisterDemoContext(kube.ContextSummary{
		ID:               "ocp-staging-dev",
		Name:             "ocp-staging-dev",
		Cluster:          "api.staging.ocp.internal:6443",
		User:             "developer",
		Server:           stagingSrv.URL,
		DefaultNamespace: "payments-staging",
		IsCurrent:        false,
	}, &rest.Config{
		Host:        stagingSrv.URL,
		BearerToken: "demo-token-staging",
	})

	return &Environment{
		servers: []*httptest.Server{prodSrv, stagingSrv},
		ProdURL: prodSrv.URL,
		ProdTok: "demo-token-prod",
	}
}

type mockCluster struct {
	mu           sync.Mutex
	name         string
	env          string
	token        string
	projects     []map[string]any
	resources    map[string][]map[string]any // key = kind
	eventCounter int
}

func newMockCluster(name, env, token string) *mockCluster {
	now := time.Now().UTC()
	ts := func(d time.Duration) string {
		return now.Add(d).Format(time.RFC3339)
	}
	b64 := func(s string) string {
		return base64.StdEncoding.EncodeToString([]byte(s))
	}
	managedFields := []any{
		map[string]any{
			"manager":    "openshift-controller-manager",
			"operation":  "Update",
			"apiVersion": "apps/v1",
			"time":       ts(-48 * time.Hour),
		},
	}

	c := &mockCluster{
		name:      name,
		env:       env,
		token:     token,
		resources: make(map[string][]map[string]any),
	}

	if env == "prod" {
		c.projects = []map[string]any{
			projectObj("payments-prod", "Payments Production", ts(-90*24*time.Hour)),
			projectObj("core-api", "Core Banking API", ts(-120*24*time.Hour)),
			projectObj("platform-ops", "Platform Observability", ts(-180*24*time.Hour)),
		}
		c.resources["deployments"] = []map[string]any{
			deploymentObj("payment-gateway", "payments-prod", 3, 3, []string{"registry.ocp.internal/payments/gateway:v2.14.3", "registry.ocp.internal/mesh/envoy:v1.31.0"}, ts(-14*24*time.Hour), ts(-6*time.Hour), managedFields),
			deploymentObj("settlement-worker", "payments-prod", 2, 1, []string{"registry.ocp.internal/payments/settlement:v1.9.8"}, ts(-10*24*time.Hour), "", managedFields),
			deploymentObj("auth-proxy", "payments-prod", 2, 2, []string{"registry.ocp.internal/security/oauth-proxy:v4.16.2"}, ts(-30*24*time.Hour), "", managedFields),
			deploymentObj("notification-svc", "payments-prod", 1, 0, []string{"registry.ocp.internal/comms/notifier:v3.2.0"}, ts(-2*24*time.Hour), "", managedFields),
			deploymentObj("user-directory", "core-api", 2, 2, []string{"registry.ocp.internal/core/user-dir:v5.4.1"}, ts(-20*24*time.Hour), "", managedFields),
			deploymentObj("audit-trail", "core-api", 1, 1, []string{"registry.ocp.internal/core/audit:v2.1.0"}, ts(-40*24*time.Hour), "", managedFields),
		}
		c.resources["deploymentconfigs"] = []map[string]any{
			dcObj("legacy-billing-dc", "payments-prod", 2, 2, 14, "registry.ocp.internal/legacy/billing-engine:4.8.1", ts(-180*24*time.Hour), managedFields),
		}
		c.resources["statefulsets"] = []map[string]any{
			stsObj("redis-session", "payments-prod", 3, 3, "registry.ocp.internal/infra/redis:7.2.5", ts(-60*24*time.Hour), managedFields),
		}
		c.resources["daemonsets"] = []map[string]any{
			dsObj("log-forwarder", "platform-ops", 3, 3, "registry.ocp.internal/ops/fluent-bit:3.0.4", ts(-90*24*time.Hour), managedFields),
		}
		c.resources["pods"] = []map[string]any{
			podObj("payment-gateway-7d9c6b4f8-k9x2p", "payments-prod", "Running", "Running", 0, "worker-jkt-01", "10.128.2.41", ts(-6*time.Hour), []podContainerSpec{
				{Name: "payment-gateway", Image: "registry.ocp.internal/payments/gateway:v2.14.3", Ready: true, State: "Running"},
				{Name: "envoy-proxy", Image: "registry.ocp.internal/mesh/envoy:v1.31.0", Ready: true, State: "Running"},
			}, managedFields),
			podObj("payment-gateway-7d9c6b4f8-m4q8v", "payments-prod", "Running", "Running", 0, "worker-jkt-02", "10.128.4.19", ts(-6*time.Hour), []podContainerSpec{
				{Name: "payment-gateway", Image: "registry.ocp.internal/payments/gateway:v2.14.3", Ready: true, State: "Running"},
				{Name: "envoy-proxy", Image: "registry.ocp.internal/mesh/envoy:v1.31.0", Ready: true, State: "Running"},
			}, managedFields),
			podObj("settlement-worker-64b8d9c5b-r2t7w", "payments-prod", "Running", "CrashLoopBackOff", 7, "worker-jkt-03", "10.128.6.88", ts(-25*time.Minute), []podContainerSpec{
				{Name: "settlement-worker", Image: "registry.ocp.internal/payments/settlement:v1.9.8", Ready: false, RestartCount: 7, State: "Waiting", Reason: "CrashLoopBackOff"},
			}, managedFields),
			podObj("auth-proxy-5f9c7b8d4-h6j1n", "payments-prod", "Running", "Running", 1, "worker-jkt-01", "10.128.2.95", ts(-3*24*time.Hour), []podContainerSpec{
				{Name: "oauth-proxy", Image: "registry.ocp.internal/security/oauth-proxy:v4.16.2", Ready: true, RestartCount: 1, State: "Running"},
			}, managedFields),
			podObj("notification-svc-8c7b6a5d9-z9p3q", "payments-prod", "Pending", "Pending", 0, "", "", ts(-12*time.Minute), []podContainerSpec{
				{Name: "notifier", Image: "registry.ocp.internal/comms/notifier:v3.2.0", Ready: false, State: "Waiting", Reason: "ContainerCreating"},
			}, managedFields),
			podObj("legacy-billing-dc-14-v8k2m", "payments-prod", "Running", "Running", 0, "worker-jkt-02", "10.128.4.77", ts(-4*24*time.Hour), []podContainerSpec{
				{Name: "billing-engine", Image: "registry.ocp.internal/legacy/billing-engine:4.8.1", Ready: true, State: "Running"},
			}, managedFields),
			podObj("redis-session-0", "payments-prod", "Running", "Running", 0, "worker-jkt-01", "10.128.2.15", ts(-15*24*time.Hour), []podContainerSpec{
				{Name: "redis", Image: "registry.ocp.internal/infra/redis:7.2.5", Ready: true, State: "Running"},
			}, managedFields),
			podObj("user-directory-5b6c7d8f9-a1b2c", "core-api", "Running", "Running", 0, "worker-jkt-02", "10.129.1.33", ts(-9*24*time.Hour), []podContainerSpec{
				{Name: "user-dir", Image: "registry.ocp.internal/core/user-dir:v5.4.1", Ready: true, State: "Running"},
			}, managedFields),
			podObj("log-forwarder-x9z8y", "platform-ops", "Running", "Running", 0, "worker-jkt-01", "10.130.0.14", ts(-21*24*time.Hour), []podContainerSpec{
				{Name: "fluent-bit", Image: "registry.ocp.internal/ops/fluent-bit:3.0.4", Ready: true, State: "Running"},
			}, managedFields),
		}
		c.resources["secrets"] = []map[string]any{
			secretObj("payment-db-credentials", "payments-prod", "Opaque", map[string]string{
				"DB_HOST":                   b64("pg-payments-primary.internal.local"),
				"DB_PORT":                   b64("5432"),
				"DB_NAME":                   b64("payments_ledger"),
				"DB_USER":                   b64("svc_payments_prod"),
				"DB_PASSWORD":               b64("Jkt!Prod9928#LedgerSecret"),
				"JDBC_URL":                  b64("jdbc:postgresql://pg-payments-primary.internal.local:5432/payments_ledger?sslmode=require"),
				"DB_POOL_MAX":               b64("32"),
				"DB_SSL_MODE":               b64("verify-full"),
				"KAFKA_BOOTSTRAP_SERVERS":   b64("kafka-01.internal.local:9093,kafka-02.internal.local:9093"),
				"KAFKA_USERNAME":            b64("svc_kafka_payments"),
				"KAFKA_PASSWORD":            b64("Kfk#Prod8812$Stream"),
				"REDIS_HOST":                b64("redis-session.payments-prod.svc.cluster.local"),
				"REDIS_PASSWORD":            b64("Rds!Session4410#Prod"),
				"SMTP_API_KEY":              b64("SG.demo-prod-smtp-key-99102"),
				"WEBHOOK_SIGNING_SECRET":    b64("whsec_prod_77a8b9c0d1e2f3"),
				"SETTLEMENT_ENCRYPTION_KEY": b64("aes256-gcm-prod-settlement-key-01"),
			}, ts(-45*24*time.Hour), managedFields),
			secretObj("gateway-tls-cert", "payments-prod", "kubernetes.io/tls", map[string]string{
				"tls.crt": b64("-----BEGIN CERTIFICATE-----\nMIIDXTCCAkWgAwIBAgIJALDemoProdCert2026...\n-----END CERTIFICATE-----"),
				"tls.key": b64("-----BEGIN PRIVATE KEY-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSj...\n-----END PRIVATE KEY-----"),
			}, ts(-30*24*time.Hour), managedFields),
			secretObj("ocp-registry-pull", "payments-prod", "kubernetes.io/dockerconfigjson", map[string]string{
				".dockerconfigjson": b64(`{"auths":{"registry.ocp.internal":{"username":"ocp-puller","password":"demo-pull-secret-token","auth":"b2NwLXB1bGxlcjpkZW1vLXB1bGw="}}}`),
			}, ts(-90*24*time.Hour), managedFields),
			secretObj("core-jwt-signing", "core-api", "Opaque", map[string]string{
				"JWT_ISSUER": b64("https://auth.core-api.internal"),
				"JWT_SECRET": b64("hs256-core-signing-key-948201"),
			}, ts(-60*24*time.Hour), managedFields),
		}
		c.resources["configmaps"] = []map[string]any{
			configMapObj("payment-gateway-config", "payments-prod", map[string]string{
				"LOG_LEVEL":        "info",
				"RETRY_MAX":        "3",
				"TIMEOUT_MS":       "4500",
				"application.yaml": "server:\n  port: 8080\n  gracefulShutdown: 20s\npayments:\n  currency: IDR\n  idempotencyTTL: 24h\n",
			}, ts(-20*24*time.Hour), managedFields),
			configMapObj("feature-flags", "payments-prod", map[string]string{
				"ENABLE_QRIS_V2":    "true",
				"STRICT_IDEMPOTENCY": "true",
				"MAINTENANCE_MODE":  "false",
			}, ts(-5*24*time.Hour), managedFields),
		}
		c.resources["routes"] = []map[string]any{
			routeObj("payment-gateway-route", "payments-prod", "payment-api.apps.prod-jkt.example.com", "/v1", "payment-gateway", "8080", "edge", ts(-45*24*time.Hour), managedFields),
			routeObj("billing-portal", "payments-prod", "billing.apps.prod-jkt.example.com", "/", "legacy-billing-svc", "8443", "reencrypt", ts(-120*24*time.Hour), managedFields),
			routeObj("user-directory-api", "core-api", "users.apps.prod-jkt.example.com", "/", "user-directory", "8080", "edge", ts(-60*24*time.Hour), managedFields),
		}
		c.resources["services"] = []map[string]any{
			serviceObj("payment-gateway", "payments-prod", "ClusterIP", "172.30.44.12", []map[string]any{
				{"name": "http", "port": 8080, "targetPort": 8080, "protocol": "TCP"},
				{"name": "metrics", "port": 9090, "targetPort": 9090, "protocol": "TCP"},
			}, ts(-45*24*time.Hour), managedFields),
			serviceObj("legacy-billing-svc", "payments-prod", "ClusterIP", "172.30.89.104", []map[string]any{
				{"name": "https", "port": 8443, "targetPort": 8443, "protocol": "TCP"},
			}, ts(-180*24*time.Hour), managedFields),
			serviceObj("redis-session", "payments-prod", "ClusterIP", "None", []map[string]any{
				{"name": "redis", "port": 6379, "targetPort": 6379, "protocol": "TCP"},
			}, ts(-60*24*time.Hour), managedFields),
			serviceObj("user-directory", "core-api", "ClusterIP", "172.30.12.77", []map[string]any{
				{"name": "http", "port": 8080, "targetPort": 8080, "protocol": "TCP"},
			}, ts(-60*24*time.Hour), managedFields),
		}
		c.resources["events"] = []map[string]any{
			eventObj("settlement-worker-backoff", "payments-prod", "Warning", "BackOff", "Back-off restarting failed container settlement-worker in pod settlement-worker-64b8d9c5b-r2t7w_payments-prod", "Pod", "settlement-worker-64b8d9c5b-r2t7w", 14, ts(-2*time.Minute), "kubelet"),
			eventObj("notification-svc-sched", "payments-prod", "Warning", "FailedScheduling", "0/6 nodes are available: 3 Insufficient cpu, 3 node(s) didn't match Pod's node affinity/selector.", "Pod", "notification-svc-8c7b6a5d9-z9p3q", 4, ts(-5*time.Minute), "default-scheduler"),
			eventObj("payment-gateway-pulled", "payments-prod", "Normal", "Pulled", "Successfully pulled image \"registry.ocp.internal/payments/gateway:v2.14.3\" in 1.42s", "Pod", "payment-gateway-7d9c6b4f8-k9x2p", 1, ts(-6*time.Hour), "kubelet"),
			eventObj("payment-gateway-started", "payments-prod", "Normal", "Started", "Started container payment-gateway", "Pod", "payment-gateway-7d9c6b4f8-k9x2p", 1, ts(-6*time.Hour), "kubelet"),
		}
	} else {
		// Staging cluster
		c.projects = []map[string]any{
			projectObj("payments-staging", "Payments Staging", ts(-45*24*time.Hour)),
			projectObj("sandbox-apps", "Developer Sandbox", ts(-30*24*time.Hour)),
		}
		c.resources["deployments"] = []map[string]any{
			deploymentObj("payment-gateway", "payments-staging", 1, 1, []string{"registry.ocp.internal/payments/gateway:v2.15.0-rc2"}, ts(-3*24*time.Hour), "", managedFields),
			deploymentObj("checkout-canary", "sandbox-apps", 1, 1, []string{"registry.ocp.internal/sandbox/checkout:dev-441"}, ts(-1*24*time.Hour), "", managedFields),
		}
		c.resources["deploymentconfigs"] = []map[string]any{}
		c.resources["statefulsets"] = []map[string]any{}
		c.resources["daemonsets"] = []map[string]any{}
		c.resources["pods"] = []map[string]any{
			podObj("payment-gateway-stg-6f7b-9x1a", "payments-staging", "Running", "Running", 0, "worker-stg-01", "10.132.1.18", ts(-8*time.Hour), []podContainerSpec{
				{Name: "payment-gateway", Image: "registry.ocp.internal/payments/gateway:v2.15.0-rc2", Ready: true, State: "Running"},
			}, managedFields),
			podObj("checkout-canary-5d4c-2k8p", "sandbox-apps", "Running", "Running", 0, "worker-stg-02", "10.132.2.54", ts(-4*time.Hour), []podContainerSpec{
				{Name: "checkout", Image: "registry.ocp.internal/sandbox/checkout:dev-441", Ready: true, State: "Running"},
			}, managedFields),
		}
		c.resources["secrets"] = []map[string]any{
			secretObj("staging-db-credentials", "payments-staging", "Opaque", map[string]string{
				"DB_HOST":     b64("pg-staging.internal.local"),
				"DB_USER":     b64("svc_payments_stg"),
				"DB_PASSWORD": b64("stg-pass-2026-demo"),
			}, ts(-15*24*time.Hour), managedFields),
		}
		c.resources["configmaps"] = []map[string]any{
			configMapObj("staging-config", "payments-staging", map[string]string{
				"LOG_LEVEL": "debug",
				"MOCK_BANK": "true",
			}, ts(-10*24*time.Hour), managedFields),
		}
		c.resources["routes"] = []map[string]any{
			routeObj("payment-gateway-stg", "payments-staging", "payment-api.apps.staging.example.com", "/", "payment-gateway", "8080", "edge", ts(-20*24*time.Hour), managedFields),
		}
		c.resources["services"] = []map[string]any{
			serviceObj("payment-gateway", "payments-staging", "ClusterIP", "172.31.10.21", []map[string]any{
				{"name": "http", "port": 8080, "targetPort": 8080, "protocol": "TCP"},
			}, ts(-20*24*time.Hour), managedFields),
		}
		c.resources["events"] = []map[string]any{
			eventObj("stg-started", "payments-staging", "Normal", "Started", "Started container payment-gateway", "Pod", "payment-gateway-stg-6f7b-9x1a", 1, ts(-8*time.Hour), "kubelet"),
		}
	}

	return c
}

func (c *mockCluster) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Validate Bearer token when provided or required.
		auth := r.Header.Get("Authorization")
		if c.token != "" && auth != "Bearer "+c.token {
			writeK8sError(w, http.StatusUnauthorized, "Unauthorized", "Unauthorized: OpenShift session token invalid or expired")
			return
		}

		path := r.URL.Path

		switch path {
		case "/version":
			writeJSONResp(w, http.StatusOK, map[string]any{
				"major":      "1",
				"minor":      "29",
				"gitVersion": "v1.29.8+openshift",
			})
			return
		case "/apis":
			writeJSONResp(w, http.StatusOK, map[string]any{"kind": "APIGroupList"})
			return
		case "/apis/project.openshift.io/v1/projects":
			c.mu.Lock()
			items := cloneSlice(c.projects)
			c.mu.Unlock()
			writeJSONResp(w, http.StatusOK, map[string]any{"apiVersion": "project.openshift.io/v1", "kind": "ProjectList", "items": items})
			return
		case "/api/v1/namespaces":
			c.mu.Lock()
			items := cloneSlice(c.projects)
			c.mu.Unlock()
			writeJSONResp(w, http.StatusOK, map[string]any{"apiVersion": "v1", "kind": "NamespaceList", "items": items})
			return
		}

		kind, ns, name, sub := parseK8sMockPath(path)
		if kind == "" {
			writeK8sError(w, http.StatusNotFound, "NotFound", "the server could not find the requested resource")
			return
		}

		// Pod logs streaming
		if kind == "pods" && sub == "log" && r.Method == http.MethodGet {
			c.handlePodLogs(w, r, ns, name)
			return
		}

		// DeploymentConfig instantiate (rollout)
		if kind == "deploymentconfigs" && sub == "instantiate" && r.Method == http.MethodPost {
			c.handleDCInstantiate(w, ns, name)
			return
		}

		// Scale subresource
		if sub == "scale" && r.Method == http.MethodPatch {
			c.handleScale(w, r, kind, ns, name)
			return
		}

		if sub != "" {
			writeK8sError(w, http.StatusNotFound, "NotFound", "subresource not found")
			return
		}

		switch r.Method {
		case http.MethodGet:
			if name == "" {
				c.handleList(w, r, kind, ns)
			} else {
				c.handleGet(w, kind, ns, name)
			}
		case http.MethodPut:
			c.handlePut(w, r, kind, ns, name)
		case http.MethodPatch:
			c.handlePatch(w, r, kind, ns, name)
		case http.MethodDelete:
			c.handleDelete(w, kind, ns, name)
		default:
			writeK8sError(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "method not allowed")
		}
	})
}

func (c *mockCluster) handleList(w http.ResponseWriter, r *http.Request, kind, ns string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	labelSel := parseSimpleSelector(r.URL.Query().Get("labelSelector"))
	fieldSel := parseSimpleSelector(r.URL.Query().Get("fieldSelector"))

	all := c.resources[kind]
	filtered := make([]map[string]any, 0, len(all))
	for _, obj := range all {
		if ns != "" && getNestedStr(obj, "metadata", "namespace") != ns {
			continue
		}
		if len(labelSel) > 0 && !matchesLabels(obj, labelSel) {
			continue
		}
		if len(fieldSel) > 0 && !matchesFields(obj, fieldSel) {
			continue
		}
		filtered = append(filtered, cloneMap(obj))
	}
	writeJSONResp(w, http.StatusOK, map[string]any{
		"apiVersion": "v1",
		"kind":       "List",
		"items":      filtered,
	})
}

func parseSimpleSelector(raw string) map[string]string {
	out := map[string]string{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if k, v, ok := strings.Cut(part, "="); ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func matchesLabels(obj map[string]any, sel map[string]string) bool {
	meta, _ := obj["metadata"].(map[string]any)
	labels, _ := meta["labels"].(map[string]any)
	if len(labels) == 0 {
		return false
	}
	for k, want := range sel {
		got, _ := labels[k].(string)
		if got != want {
			return false
		}
	}
	return true
}

func matchesFields(obj map[string]any, sel map[string]string) bool {
	for k, want := range sel {
		path := strings.Split(k, ".")
		if getNestedStr(obj, path...) != want {
			return false
		}
	}
	return true
}

func (c *mockCluster) handleGet(w http.ResponseWriter, kind, ns, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	for _, obj := range c.resources[kind] {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			writeJSONResp(w, http.StatusOK, cloneMap(obj))
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found in namespace %q", kind, name, ns))
}

func (c *mockCluster) handlePut(w http.ResponseWriter, r *http.Request, kind, ns, name string) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	var updated map[string]any
	if err := json.Unmarshal(body, &updated); err != nil {
		writeK8sError(w, http.StatusBadRequest, "BadRequest", "invalid JSON body")
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	items := c.resources[kind]
	for idx, obj := range items {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			if meta, ok := updated["metadata"].(map[string]any); ok {
				meta["name"] = name
				meta["namespace"] = ns
				if meta["creationTimestamp"] == nil || meta["creationTimestamp"] == "" {
					meta["creationTimestamp"] = getNestedStr(obj, "metadata", "creationTimestamp")
				}
			}
			items[idx] = updated
			c.appendEventLocked(ns, "Normal", "Updated", fmt.Sprintf("Updated %s/%s via OC-Lite", titleKind(kind), name), titleKind(kind), name, "oc-lite-ui")
			writeJSONResp(w, http.StatusOK, cloneMap(updated))
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", kind, name))
}

func (c *mockCluster) handlePatch(w http.ResponseWriter, r *http.Request, kind, ns, name string) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1024*1024))
	var patch map[string]any
	if err := json.Unmarshal(body, &patch); err != nil {
		writeK8sError(w, http.StatusBadRequest, "BadRequest", "invalid JSON patch")
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	items := c.resources[kind]
	for idx, obj := range items {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			deepMerge(obj, patch)
			items[idx] = obj
			c.appendEventLocked(ns, "Normal", "RolloutRestart", fmt.Sprintf("Triggered rolling restart for %s/%s", kind, name), titleKind(kind), name, "oc-lite-controller")
			writeJSONResp(w, http.StatusOK, cloneMap(obj))
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", kind, name))
}

func (c *mockCluster) handleDCInstantiate(w http.ResponseWriter, ns, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	items := c.resources["deploymentconfigs"]
	for idx, obj := range items {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			st, _ := obj["status"].(map[string]any)
			if st == nil {
				st = map[string]any{}
				obj["status"] = st
			}
			ver := toInt64(st["latestVersion"]) + 1
			st["latestVersion"] = ver
			items[idx] = obj
			c.appendEventLocked(ns, "Normal", "DeploymentCreated", fmt.Sprintf("Created new replication controller \"%s-%d\" for DeploymentConfig %s", name, ver, name), "DeploymentConfig", name, "deploymentconfig-controller")
			writeJSONResp(w, http.StatusCreated, cloneMap(obj))
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("deploymentconfig %q not found", name))
}

func (c *mockCluster) handleScale(w http.ResponseWriter, r *http.Request, kind, ns, name string) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1024*1024))
	var payload struct {
		Spec struct {
			Replicas int64 `json:"replicas"`
		} `json:"spec"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		writeK8sError(w, http.StatusBadRequest, "BadRequest", "invalid scale payload")
		return
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	items := c.resources[kind]
	for idx, obj := range items {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			spec, _ := obj["spec"].(map[string]any)
			if spec == nil {
				spec = map[string]any{}
				obj["spec"] = spec
			}
			spec["replicas"] = payload.Spec.Replicas

			st, _ := obj["status"].(map[string]any)
			if st == nil {
				st = map[string]any{}
				obj["status"] = st
			}
			st["replicas"] = payload.Spec.Replicas
			st["readyReplicas"] = payload.Spec.Replicas
			st["availableReplicas"] = payload.Spec.Replicas
			st["updatedReplicas"] = payload.Spec.Replicas
			items[idx] = obj

			c.appendEventLocked(ns, "Normal", "ScalingReplicaSet", fmt.Sprintf("Scaled %s %s to %d replicas", titleKind(kind), name, payload.Spec.Replicas), titleKind(kind), name, "deployment-controller")
			writeJSONResp(w, http.StatusOK, map[string]any{
				"kind":       "Scale",
				"apiVersion": "autoscaling/v1",
				"spec":       map[string]any{"replicas": payload.Spec.Replicas},
				"status":     map[string]any{"replicas": payload.Spec.Replicas},
			})
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", kind, name))
}

func (c *mockCluster) handleDelete(w http.ResponseWriter, kind, ns, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()

	items := c.resources[kind]
	for idx, obj := range items {
		if getNestedStr(obj, "metadata", "namespace") == ns && getNestedStr(obj, "metadata", "name") == name {
			c.resources[kind] = append(items[:idx], items[idx+1:]...)
			c.appendEventLocked(ns, "Normal", "Killing", fmt.Sprintf("Stopping container in pod %s", name), titleKind(kind), name, "kubelet")
			writeJSONResp(w, http.StatusOK, map[string]any{"kind": "Status", "status": "Success"})
			return
		}
	}
	writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("%s %q not found", kind, name))
}

func (c *mockCluster) handlePodLogs(w http.ResponseWriter, r *http.Request, ns, name string) {
	c.mu.Lock()
	var podFound map[string]any
	for _, p := range c.resources["pods"] {
		if getNestedStr(p, "metadata", "namespace") == ns && getNestedStr(p, "metadata", "name") == name {
			podFound = cloneMap(p)
			break
		}
	}
	c.mu.Unlock()

	if podFound == nil {
		writeK8sError(w, http.StatusNotFound, "NotFound", fmt.Sprintf("pods %q not found", name))
		return
	}

	q := r.URL.Query()
	container := q.Get("container")
	if container == "" {
		container = "app"
	}
	follow := q.Get("follow") == "true"
	previous := q.Get("previous") == "true"
	timestamps := q.Get("timestamps") == "true"

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)

	lines := buildMockLogLines(name, container, previous)
	baseTime := time.Now().UTC().Add(-time.Duration(len(lines)) * time.Second)
	for i, line := range lines {
		if timestamps {
			fmt.Fprintf(w, "%s %s\n", baseTime.Add(time.Duration(i)*time.Second).Format(time.RFC3339Nano), line)
		} else {
			fmt.Fprintf(w, "%s\n", line)
		}
	}
	if flusher != nil {
		flusher.Flush()
	}

	if !follow {
		return
	}

	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()

	seq := 1
	for {
		select {
		case <-r.Context().Done():
			return
		case t := <-ticker.C:
			var msg string
			if strings.Contains(name, "settlement") {
				msg = fmt.Sprintf(`WARN  [batch-%03d] Retrying ledger lock acquisition on shard-02 (attempt %d/3)`, seq+40, (seq%3)+1)
			} else {
				msg = fmt.Sprintf(`INFO  [%s] POST /v1/payments/authorize 200 OK latency=%dms trace_id=tr-%06x`, container, 12+(seq*7)%35, 0xa1b200+seq)
			}
			if timestamps {
				fmt.Fprintf(w, "%s %s\n", t.UTC().Format(time.RFC3339Nano), msg)
			} else {
				fmt.Fprintf(w, "%s\n", msg)
			}
			if flusher != nil {
				flusher.Flush()
			}
			seq++
		}
	}
}

func buildMockLogLines(pod, container string, previous bool) []string {
	if previous {
		return []string{
			fmt.Sprintf("INFO  [%s] Starting worker process on pod=%s", container, pod),
			"INFO  [db] Connecting to pg-payments-primary.internal.local:5432",
			"ERROR [db] FATAL: remaining connection slots are reserved for non-replication superuser connections",
			"ERROR [runtime] panic: failed to acquire initial connection pool (exit code 1)",
		}
	}
	if strings.Contains(pod, "settlement") {
		return []string{
			fmt.Sprintf("INFO  [%s] Booting settlement-worker v1.9.8 (OpenShift pod=%s)", container, pod),
			"INFO  [kafka] Subscribed to topic=settlement.batches.v2 partitions=[0,1,2]",
			"WARN  [db] Connection pool wait exceeded 1500ms, retrying...",
			"ERROR [settlement] Deadlock detected while updating batch_id=B-20261208-0091; rolling back transaction",
			"ERROR [runtime] Unhandled exception in reconciliation loop; container exiting with code 1",
		}
	}
	if container == "envoy-proxy" {
		return []string{
			"[info][main] initializing epoch 0 (hot restart version=disabled)",
			"[info][config] loading configuration from /etc/envoy/envoy.yaml",
			"[info][upstream] CDS: added 4 clusters, removed 0",
			"[info][http] listening on 0.0.0.0:8080 (TLS edge termination upstream)",
			"[info][access] \"GET /healthz HTTP/1.1\" 200 - 0 2 1 1 \"-\" \"kube-probe/1.29\"",
		}
	}
	return []string{
		fmt.Sprintf("INFO  [%s] Starting service listener on :8080 (pod=%s)", container, pod),
		"INFO  [config] Loaded ConfigMap payment-gateway-config (LOG_LEVEL=info, CURRENCY=IDR)",
		"INFO  [db] PostgreSQL TLS pool ready (min=4, max=24)",
		"INFO  [health] Readiness probe passing on /healthz",
		"INFO  [http] GET /v1/payments/status/TX-884120 200 OK latency=9ms",
		"INFO  [http] POST /v1/payments/authorize 200 OK latency=18ms trace_id=tr-f819a2",
	}
}

func (c *mockCluster) appendEventLocked(ns, evType, reason, message, involvedKind, involvedName, source string) {
	c.eventCounter++
	now := time.Now().UTC().Format(time.RFC3339)
	ev := eventObj(
		fmt.Sprintf("oc-lite-ev-%d", c.eventCounter),
		ns,
		evType,
		reason,
		message,
		involvedKind,
		involvedName,
		1,
		now,
		source,
	)
	c.resources["events"] = append([]map[string]any{ev}, c.resources["events"]...)
}

func parseK8sMockPath(path string) (kind, ns, name, sub string) {
	prefixes := []string{
		"/apis/apps.openshift.io/v1",
		"/apis/route.openshift.io/v1",
		"/apis/apps/v1",
		"/api/v1",
	}
	restPath := ""
	for _, p := range prefixes {
		if strings.HasPrefix(path, p+"/") {
			restPath = strings.TrimPrefix(path, p+"/")
			break
		}
	}
	if restPath == "" {
		return "", "", "", ""
	}
	parts := strings.Split(restPath, "/")
	if len(parts) == 1 {
		return parts[0], "", "", ""
	}
	if len(parts) >= 3 && parts[0] == "namespaces" {
		ns = parts[1]
		kind = parts[2]
		if len(parts) >= 4 {
			name = parts[3]
		}
		if len(parts) >= 5 {
			sub = parts[4]
		}
		return kind, ns, name, sub
	}
	return "", "", "", ""
}

func writeJSONResp(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeK8sError(w http.ResponseWriter, code int, reason, msg string) {
	writeJSONResp(w, code, map[string]any{
		"kind":       "Status",
		"apiVersion": "v1",
		"status":     "Failure",
		"reason":     reason,
		"message":    msg,
		"code":       code,
	})
}

// --- Mock Resource Builders ---

func projectObj(name, displayName, created string) map[string]any {
	return map[string]any{
		"apiVersion": "project.openshift.io/v1",
		"kind":       "Project",
		"metadata": map[string]any{
			"name":              name,
			"creationTimestamp": created,
			"annotations": map[string]any{
				"openshift.io/display-name": displayName,
			},
		},
		"status": map[string]any{"phase": "Active"},
	}
}

func deploymentObj(name, ns string, desired, ready int64, images []string, created, restartedAt string, managedFields []any) map[string]any {
	containers := make([]any, 0, len(images))
	for i, img := range images {
		cname := name
		if i > 0 {
			cname = fmt.Sprintf("sidecar-%d", i)
		}
		containers = append(containers, map[string]any{
			"name":  cname,
			"image": img,
			"ports": []any{map[string]any{"containerPort": 8080}},
		})
	}
	annotations := map[string]any{}
	if restartedAt != "" {
		annotations["kubectl.kubernetes.io/restartedAt"] = restartedAt
	}
	return map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "Deployment",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"labels":            map[string]any{"app": name},
			"managedFields":     managedFields,
		},
		"spec": map[string]any{
			"replicas": desired,
			"selector": map[string]any{"matchLabels": map[string]any{"app": name}},
			"template": map[string]any{
				"metadata": map[string]any{
					"labels":      map[string]any{"app": name},
					"annotations": annotations,
				},
				"spec": map[string]any{
					"containers": containers,
				},
			},
		},
		"status": map[string]any{
			"replicas":          desired,
			"readyReplicas":     ready,
			"availableReplicas": ready,
			"updatedReplicas":   desired,
		},
	}
}

func dcObj(name, ns string, desired, ready, latestVer int64, image, created string, managedFields []any) map[string]any {
	return map[string]any{
		"apiVersion": "apps.openshift.io/v1",
		"kind":       "DeploymentConfig",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"labels":            map[string]any{"app": name},
			"managedFields":     managedFields,
		},
		"spec": map[string]any{
			"replicas": desired,
			"selector": map[string]any{"app": name},
			"template": map[string]any{
				"metadata": map[string]any{"labels": map[string]any{"app": name}},
				"spec": map[string]any{
					"containers": []any{
						map[string]any{"name": name, "image": image},
					},
				},
			},
		},
		"status": map[string]any{
			"replicas":          desired,
			"readyReplicas":     ready,
			"availableReplicas": ready,
			"updatedReplicas":   ready,
			"latestVersion":     latestVer,
		},
	}
}

func stsObj(name, ns string, desired, ready int64, image, created string, managedFields []any) map[string]any {
	return map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "StatefulSet",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"labels":            map[string]any{"app": name},
			"managedFields":     managedFields,
		},
		"spec": map[string]any{
			"replicas": desired,
			"template": map[string]any{
				"metadata": map[string]any{"labels": map[string]any{"app": name}, "annotations": map[string]any{}},
				"spec": map[string]any{
					"containers": []any{map[string]any{"name": name, "image": image}},
				},
			},
		},
		"status": map[string]any{
			"replicas":        desired,
			"readyReplicas":   ready,
			"updatedReplicas": ready,
		},
	}
}

func dsObj(name, ns string, desired, ready int64, image, created string, managedFields []any) map[string]any {
	return map[string]any{
		"apiVersion": "apps/v1",
		"kind":       "DaemonSet",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"labels":            map[string]any{"app": name},
			"managedFields":     managedFields,
		},
		"spec": map[string]any{
			"template": map[string]any{
				"metadata": map[string]any{"labels": map[string]any{"app": name}, "annotations": map[string]any{}},
				"spec": map[string]any{
					"containers": []any{map[string]any{"name": name, "image": image}},
				},
			},
		},
		"status": map[string]any{
			"desiredNumberScheduled": desired,
			"numberReady":            ready,
			"numberAvailable":        ready,
			"updatedNumberScheduled": ready,
		},
	}
}

type podContainerSpec struct {
	Name         string
	Image        string
	Ready        bool
	RestartCount int64
	State        string
	Reason       string
}

func deriveAppLabel(podName string) string {
	for _, prefix := range []string{
		"payment-gateway",
		"settlement-worker",
		"auth-proxy",
		"notification-svc",
		"legacy-billing-dc",
		"redis-session",
		"user-directory",
		"log-forwarder",
		"checkout-canary",
	} {
		if strings.HasPrefix(podName, prefix) {
			return prefix
		}
	}
	return podName
}

func podObj(name, ns, phase, _ string, _ int64, node, podIP, created string, containers []podContainerSpec, managedFields []any) map[string]any {
	appLabel := deriveAppLabel(name)
	specContainers := make([]any, 0, len(containers))
	statuses := make([]any, 0, len(containers))
	allReady := true

	for i, c := range containers {
		if !c.Ready {
			allReady = false
		}
		cSpec := map[string]any{
			"name":  c.Name,
			"image": c.Image,
			"ports": []any{map[string]any{"name": "http", "containerPort": 8080 + i*10, "protocol": "TCP"}},
			"resources": map[string]any{
				"requests": map[string]any{"cpu": "150m", "memory": "256Mi"},
				"limits":   map[string]any{"cpu": "500m", "memory": "512Mi"},
			},
			"livenessProbe": map[string]any{
				"httpGet": map[string]any{"path": "/healthz", "port": 8080},
			},
			"readinessProbe": map[string]any{
				"httpGet": map[string]any{"path": "/readyz", "port": 8080},
			},
		}
		if ns == "payments-prod" && i == 0 {
			cSpec["envFrom"] = []any{
				map[string]any{"secretRef": map[string]any{"name": "payment-db-credentials"}},
				map[string]any{"configMapRef": map[string]any{"name": "payment-gateway-config"}},
			}
			cSpec["volumeMounts"] = []any{
				map[string]any{"name": "app-config", "mountPath": "/etc/app/config", "readOnly": true},
				map[string]any{"name": "tls-certs", "mountPath": "/etc/tls", "readOnly": true},
			}
		}
		specContainers = append(specContainers, cSpec)

		stateObj := map[string]any{}
		switch c.State {
		case "Waiting":
			msg := ""
			if c.Reason == "CrashLoopBackOff" {
				msg = "back-off 5m0s restarting failed container=" + c.Name
			}
			stateObj["waiting"] = map[string]any{"reason": c.Reason, "message": msg}
		case "Terminated":
			stateObj["terminated"] = map[string]any{"reason": c.Reason, "exitCode": int64(1)}
		default:
			stateObj["running"] = map[string]any{"startedAt": created}
		}

		stEntry := map[string]any{
			"name":         c.Name,
			"ready":        c.Ready,
			"restartCount": c.RestartCount,
			"state":        stateObj,
		}
		if c.Reason == "CrashLoopBackOff" {
			stEntry["lastState"] = map[string]any{
				"terminated": map[string]any{
					"reason":     "OOMKilled",
					"exitCode":   int64(137),
					"finishedAt": created,
				},
			}
		}
		statuses = append(statuses, stEntry)
	}

	volumes := []any{
		map[string]any{"name": "tmp-dir", "emptyDir": map[string]any{}},
	}
	if ns == "payments-prod" {
		volumes = append([]any{
			map[string]any{"name": "app-config", "configMap": map[string]any{"name": "payment-gateway-config"}},
			map[string]any{"name": "tls-certs", "secret": map[string]any{"secretName": "gateway-tls-cert"}},
		}, volumes...)
	}

	readyCond := "True"
	readyReason := ""
	if !allReady {
		readyCond = "False"
		readyReason = "ContainersNotReady"
	}
	scheduledCond := "True"
	if node == "" {
		scheduledCond = "False"
	}

	hostIP := ""
	if node != "" {
		hostIP = "10.0.12.24"
	}

	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Pod",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"labels":            map[string]any{"app": appLabel},
			"ownerReferences": []any{
				map[string]any{"kind": "ReplicaSet", "name": appLabel + "-rs"},
			},
			"managedFields": managedFields,
		},
		"spec": map[string]any{
			"nodeName":           node,
			"serviceAccountName": "default",
			"restartPolicy":      "Always",
			"containers":         specContainers,
			"volumes":            volumes,
		},
		"status": map[string]any{
			"phase":             phase,
			"qosClass":          "Burstable",
			"podIP":             podIP,
			"hostIP":            hostIP,
			"containerStatuses": statuses,
			"conditions": []any{
				map[string]any{"type": "Initialized", "status": "True", "lastTransitionTime": created},
				map[string]any{"type": "Ready", "status": readyCond, "reason": readyReason, "lastTransitionTime": created},
				map[string]any{"type": "ContainersReady", "status": readyCond, "reason": readyReason, "lastTransitionTime": created},
				map[string]any{"type": "PodScheduled", "status": scheduledCond, "lastTransitionTime": created},
			},
		},
	}
}

func secretObj(name, ns, secType string, data map[string]string, created string, managedFields []any) map[string]any {
	rawData := make(map[string]any, len(data))
	for k, v := range data {
		rawData[k] = v
	}
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"type":       secType,
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"managedFields":     managedFields,
		},
		"data": rawData,
	}
}

func configMapObj(name, ns string, data map[string]string, created string, managedFields []any) map[string]any {
	rawData := make(map[string]any, len(data))
	for k, v := range data {
		rawData[k] = v
	}
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "ConfigMap",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"managedFields":     managedFields,
		},
		"data": rawData,
	}
}

func routeObj(name, ns, host, path, targetSvc, targetPort, tlsTerm, created string, managedFields []any) map[string]any {
	spec := map[string]any{
		"host": host,
		"path": path,
		"to": map[string]any{
			"kind": "Service",
			"name": targetSvc,
		},
		"port": map[string]any{
			"targetPort": targetPort,
		},
	}
	if tlsTerm != "" {
		spec["tls"] = map[string]any{"termination": tlsTerm}
	}
	return map[string]any{
		"apiVersion": "route.openshift.io/v1",
		"kind":       "Route",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"managedFields":     managedFields,
		},
		"spec": spec,
	}
}

func serviceObj(name, ns, svcType, clusterIP string, ports []map[string]any, created string, managedFields []any) map[string]any {
	rawPorts := make([]any, 0, len(ports))
	for _, p := range ports {
		rawPorts = append(rawPorts, p)
	}
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Service",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": created,
			"managedFields":     managedFields,
		},
		"spec": map[string]any{
			"type":      svcType,
			"clusterIP": clusterIP,
			"ports":     rawPorts,
		},
	}
}

func eventObj(name, ns, evType, reason, message, involvedKind, involvedName string, count int64, ts, source string) map[string]any {
	return map[string]any{
		"apiVersion": "v1",
		"kind":       "Event",
		"metadata": map[string]any{
			"name":              name,
			"namespace":         ns,
			"creationTimestamp": ts,
		},
		"type":    evType,
		"reason":  reason,
		"message": message,
		"involvedObject": map[string]any{
			"kind":      involvedKind,
			"name":      involvedName,
			"namespace": ns,
		},
		"count":          count,
		"firstTimestamp": ts,
		"lastTimestamp":  ts,
		"source": map[string]any{
			"component": source,
		},
	}
}

// --- Utility helpers ---

func deepMerge(dst, src map[string]any) {
	for k, v := range src {
		if srcMap, ok := v.(map[string]any); ok {
			if dstMap, ok := dst[k].(map[string]any); ok {
				deepMerge(dstMap, srcMap)
				continue
			}
		}
		dst[k] = v
	}
}

func getNestedStr(m map[string]any, keys ...string) string {
	var cur any = m
	for _, k := range keys {
		cm, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = cm[k]
	}
	s, _ := cur.(string)
	return s
}

func toInt64(v any) int64 {
	switch n := v.(type) {
	case float64:
		return int64(n)
	case int64:
		return n
	case int:
		return int64(n)
	default:
		return 0
	}
}

func cloneMap(src map[string]any) map[string]any {
	b, _ := json.Marshal(src)
	var dst map[string]any
	_ = json.Unmarshal(b, &dst)
	return dst
}

func cloneSlice(src []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(src))
	for _, m := range src {
		out = append(out, cloneMap(m))
	}
	return out
}

func titleKind(kind string) string {
	switch kind {
	case "deployments":
		return "Deployment"
	case "deploymentconfigs":
		return "DeploymentConfig"
	case "statefulsets":
		return "StatefulSet"
	case "daemonsets":
		return "DaemonSet"
	case "pods":
		return "Pod"
	default:
		return kind
	}
}
