package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	"oc-lite/internal/kube"
)

type compareTarget struct {
	Context   string `json:"context"`
	Namespace string `json:"namespace"`
	Name      string `json:"name"`
}

type compareRequest struct {
	Kind            string        `json:"kind"`
	Left            compareTarget `json:"left"`
	Right           compareTarget `json:"right"`
	IgnoreNoise     bool          `json:"ignoreNoise"`
	IgnoreNamespace bool          `json:"ignoreNamespace"`
	RevealSecrets   bool          `json:"revealSecrets"`
}

type compareKeyDiff struct {
	Key          string `json:"key"`
	Status       string `json:"status"` // same | changed | only-left | only-right
	LeftPresent  bool   `json:"leftPresent"`
	RightPresent bool   `json:"rightPresent"`
	LeftSize     int    `json:"leftSize"`
	RightSize    int    `json:"rightSize"`
	LeftHash     string `json:"leftHash,omitempty"`
	RightHash    string `json:"rightHash,omitempty"`
	LeftValue    string `json:"leftValue,omitempty"`
	RightValue   string `json:"rightValue,omitempty"`
	IsBinary     bool   `json:"isBinary,omitempty"`
}

type compareKeySummary struct {
	Total     int `json:"total"`
	Same      int `json:"same"`
	Changed   int `json:"changed"`
	OnlyLeft  int `json:"onlyLeft"`
	OnlyRight int `json:"onlyRight"`
}

type compareDiffLine struct {
	Type      string `json:"type"` // ctx | add | del | sep
	LeftLine  int    `json:"leftLine,omitempty"`
	RightLine int    `json:"rightLine,omitempty"`
	Text      string `json:"text"`
}

type compareResponse struct {
	Kind          string             `json:"kind"`
	Left          compareTarget      `json:"left"`
	Right         compareTarget      `json:"right"`
	Identical     bool               `json:"identical"`
	Added         int                `json:"added"`
	Removed       int                `json:"removed"`
	LeftYAML      string             `json:"leftYaml"`
	RightYAML     string             `json:"rightYaml"`
	DiffLines     []compareDiffLine  `json:"diffLines"`
	KeyDiffs      []compareKeyDiff   `json:"keyDiffs,omitempty"`
	KeySummary    *compareKeySummary `json:"keySummary,omitempty"`
	SecretsMasked bool               `json:"secretsMasked,omitempty"`
}

var runtimeNoisyAnnotations = []string{
	"deployment.kubernetes.io/revision",
	"kubectl.kubernetes.io/last-applied-configuration",
	"control-plane.alpha.kubernetes.io/leader",
}

func (s *Server) handleCompareResources(w http.ResponseWriter, r *http.Request) {
	var req compareRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", err.Error())
		return
	}

	req.Kind = strings.ToLower(strings.TrimSpace(req.Kind))
	if _, ok := kube.GetResourceSpec(req.Kind); !ok {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", fmt.Sprintf("unsupported resource kind %q", req.Kind))
		return
	}
	if strings.TrimSpace(req.Left.Namespace) == "" || strings.TrimSpace(req.Left.Name) == "" {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", "left namespace and resource name are required")
		return
	}
	if strings.TrimSpace(req.Right.Namespace) == "" || strings.TrimSpace(req.Right.Name) == "" {
		writeJSONError(w, http.StatusBadRequest, "BadRequest", "right namespace and resource name are required")
		return
	}

	leftClient, leftCtx, err := s.manager.GetClient(req.Left.Context)
	if err != nil {
		writeClientError(w, err)
		return
	}
	rightClient, rightCtx, err := s.manager.GetClient(req.Right.Context)
	if err != nil {
		writeClientError(w, err)
		return
	}
	req.Left.Context = leftCtx.ID
	req.Right.Context = rightCtx.ID

	if req.Kind == "secrets" {
		s.handleCompareSecrets(w, r, req, leftClient, rightClient)
		return
	}

	var (
		leftRes, rightRes *kube.YAMLResponse
		leftErr, rightErr error
		wg                sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		leftRes, leftErr = leftClient.GetResourceYAML(r.Context(), req.Kind, req.Left.Namespace, req.Left.Name, false)
	}()
	go func() {
		defer wg.Done()
		rightRes, rightErr = rightClient.GetResourceYAML(r.Context(), req.Kind, req.Right.Namespace, req.Right.Name, false)
	}()
	wg.Wait()

	if leftErr != nil {
		writeJSONError(w, http.StatusBadGateway, "LeftFetchFailed", fmt.Sprintf("Left (%s/%s): %v", req.Left.Namespace, req.Left.Name, leftErr))
		return
	}
	if rightErr != nil {
		writeJSONError(w, http.StatusBadGateway, "RightFetchFailed", fmt.Sprintf("Right (%s/%s): %v", req.Right.Namespace, req.Right.Name, rightErr))
		return
	}

	leftNorm, leftDoc, err := normalizeYAMLForCompare(leftRes.YAML, req.IgnoreNoise, req.IgnoreNamespace)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "NormalizeError", err.Error())
		return
	}
	rightNorm, rightDoc, err := normalizeYAMLForCompare(rightRes.YAML, req.IgnoreNoise, req.IgnoreNamespace)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "NormalizeError", err.Error())
		return
	}

	diffLines, added, removed := computeCompareDiff(leftNorm, rightNorm)
	resp := compareResponse{
		Kind:      req.Kind,
		Left:      req.Left,
		Right:     req.Right,
		Identical: added == 0 && removed == 0,
		Added:     added,
		Removed:   removed,
		LeftYAML:  leftNorm,
		RightYAML: rightNorm,
		DiffLines: diffLines,
	}

	if req.Kind == "configmaps" {
		keyDiffs, summary := buildConfigMapKeyDiffs(leftDoc, rightDoc)
		resp.KeyDiffs = keyDiffs
		resp.KeySummary = &summary
	}

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleCompareSecrets(w http.ResponseWriter, r *http.Request, req compareRequest, leftClient, rightClient *kube.Client) {
	var (
		leftSec, rightSec *kube.SecretDecodedResponse
		leftErr, rightErr error
		wg                sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		leftSec, leftErr = leftClient.GetSecretDecoded(r.Context(), req.Left.Namespace, req.Left.Name)
	}()
	go func() {
		defer wg.Done()
		rightSec, rightErr = rightClient.GetSecretDecoded(r.Context(), req.Right.Namespace, req.Right.Name)
	}()
	wg.Wait()

	if leftErr != nil {
		writeJSONError(w, http.StatusBadGateway, "LeftFetchFailed", fmt.Sprintf("Left secret (%s/%s): %v", req.Left.Namespace, req.Left.Name, leftErr))
		return
	}
	if rightErr != nil {
		writeJSONError(w, http.StatusBadGateway, "RightFetchFailed", fmt.Sprintf("Right secret (%s/%s): %v", req.Right.Namespace, req.Right.Name, rightErr))
		return
	}

	leftMap := make(map[string]kube.SecretEntry, len(leftSec.Entries))
	rightMap := make(map[string]kube.SecretEntry, len(rightSec.Entries))
	keySet := make(map[string]struct{}, len(leftSec.Entries)+len(rightSec.Entries))

	for _, e := range leftSec.Entries {
		leftMap[e.Key] = e
		keySet[e.Key] = struct{}{}
	}
	for _, e := range rightSec.Entries {
		rightMap[e.Key] = e
		keySet[e.Key] = struct{}{}
	}

	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	keyDiffs := make([]compareKeyDiff, 0, len(keys))
	summary := compareKeySummary{Total: len(keys)}

	for _, k := range keys {
		le, lOk := leftMap[k]
		re, rOk := rightMap[k]

		kd := compareKeyDiff{
			Key:          k,
			LeftPresent:  lOk,
			RightPresent: rOk,
			LeftSize:     le.SizeBytes,
			RightSize:    re.SizeBytes,
			IsBinary:     le.IsBinary || re.IsBinary,
		}
		if lOk {
			kd.LeftHash = shortSHA256(le.Base64Value)
			if req.RevealSecrets {
				kd.LeftValue = le.Value
			}
		}
		if rOk {
			kd.RightHash = shortSHA256(re.Base64Value)
			if req.RevealSecrets {
				kd.RightValue = re.Value
			}
		}

		switch {
		case lOk && !rOk:
			kd.Status = "only-left"
			summary.OnlyLeft++
		case !lOk && rOk:
			kd.Status = "only-right"
			summary.OnlyRight++
		case le.Base64Value == re.Base64Value:
			kd.Status = "same"
			summary.Same++
		default:
			kd.Status = "changed"
			summary.Changed++
		}
		keyDiffs = append(keyDiffs, kd)
	}

	leftYAML := renderSecretCompareYAML(leftSec, req.IgnoreNamespace, req.RevealSecrets)
	rightYAML := renderSecretCompareYAML(rightSec, req.IgnoreNamespace, req.RevealSecrets)
	diffLines, added, removed := computeCompareDiff(leftYAML, rightYAML)

	writeJSON(w, http.StatusOK, compareResponse{
		Kind:          req.Kind,
		Left:          req.Left,
		Right:         req.Right,
		Identical:     added == 0 && removed == 0 && summary.Changed == 0 && summary.OnlyLeft == 0 && summary.OnlyRight == 0,
		Added:         added,
		Removed:       removed,
		LeftYAML:      leftYAML,
		RightYAML:     rightYAML,
		DiffLines:     diffLines,
		KeyDiffs:      keyDiffs,
		KeySummary:    &summary,
		SecretsMasked: !req.RevealSecrets,
	})
}

func renderSecretCompareYAML(sec *kube.SecretDecodedResponse, ignoreNamespace, reveal bool) string {
	meta := map[string]any{
		"name": sec.Name,
	}
	if !ignoreNamespace {
		meta["namespace"] = sec.Namespace
	}
	data := make(map[string]string, len(sec.Entries))
	for _, e := range sec.Entries {
		if reveal {
			data[e.Key] = e.Value
		} else {
			data[e.Key] = fmt.Sprintf("<masked: %d bytes, sha256:%s>", e.SizeBytes, shortSHA256(e.Base64Value))
		}
	}
	doc := map[string]any{
		"apiVersion": "v1",
		"kind":       "Secret",
		"type":       sec.Type,
		"metadata":   meta,
		"data":       data,
	}
	out, err := yaml.Marshal(doc)
	if err != nil {
		return ""
	}
	return string(out)
}

func normalizeYAMLForCompare(rawYAML string, ignoreNoise, ignoreNamespace bool) (string, map[string]any, error) {
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(rawYAML), &doc); err != nil {
		return "", nil, fmt.Errorf("parse YAML: %w", err)
	}
	if doc == nil {
		doc = map[string]any{}
	}

	if ignoreNoise {
		delete(doc, "status")
	}

	if meta, ok := doc["metadata"].(map[string]any); ok {
		if ignoreNoise {
			delete(meta, "uid")
			delete(meta, "resourceVersion")
			delete(meta, "generation")
			delete(meta, "creationTimestamp")
			delete(meta, "selfLink")
			delete(meta, "managedFields")

			if ann, ok := meta["annotations"].(map[string]any); ok {
				for _, key := range runtimeNoisyAnnotations {
					delete(ann, key)
				}
				if len(ann) == 0 {
					delete(meta, "annotations")
				}
			}
		}
		if ignoreNamespace {
			delete(meta, "namespace")
		}
	}

	out, err := yaml.Marshal(doc)
	if err != nil {
		return "", nil, fmt.Errorf("marshal normalized YAML: %w", err)
	}
	return string(out), doc, nil
}

func buildConfigMapKeyDiffs(leftDoc, rightDoc map[string]any) ([]compareKeyDiff, compareKeySummary) {
	leftData := extractStringMap(leftDoc["data"])
	rightData := extractStringMap(rightDoc["data"])

	keySet := make(map[string]struct{}, len(leftData)+len(rightData))
	for k := range leftData {
		keySet[k] = struct{}{}
	}
	for k := range rightData {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	diffs := make([]compareKeyDiff, 0, len(keys))
	summary := compareKeySummary{Total: len(keys)}
	for _, k := range keys {
		lv, lOk := leftData[k]
		rv, rOk := rightData[k]
		kd := compareKeyDiff{
			Key:          k,
			LeftPresent:  lOk,
			RightPresent: rOk,
			LeftSize:     len(lv),
			RightSize:    len(rv),
			LeftValue:    lv,
			RightValue:   rv,
		}
		switch {
		case lOk && !rOk:
			kd.Status = "only-left"
			summary.OnlyLeft++
		case !lOk && rOk:
			kd.Status = "only-right"
			summary.OnlyRight++
		case lv == rv:
			kd.Status = "same"
			summary.Same++
		default:
			kd.Status = "changed"
			summary.Changed++
		}
		diffs = append(diffs, kd)
	}
	return diffs, summary
}

func extractStringMap(v any) map[string]string {
	out := map[string]string{}
	m, ok := v.(map[string]any)
	if !ok {
		return out
	}
	for k, val := range m {
		if s, ok := val.(string); ok {
			out[k] = s
		} else if val != nil {
			out[k] = fmt.Sprintf("%v", val)
		}
	}
	return out
}

func shortSHA256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])[:8]
}

// computeCompareDiff produces a clean unified diff with LCS for up to 2500 lines
// and a fast fallback for huge manifests.
func computeCompareDiff(leftStr, rightStr string) ([]compareDiffLine, int, int) {
	a := strings.Split(strings.TrimRight(leftStr, "\n"), "\n")
	b := strings.Split(strings.TrimRight(rightStr, "\n"), "\n")
	if len(a) == 1 && a[0] == "" {
		a = nil
	}
	if len(b) == 1 && b[0] == "" {
		b = nil
	}

	raw := make([]compareDiffLine, 0, len(a)+len(b))
	added, removed := 0, 0

	if len(a)*len(b) > 2_500_000 {
		// Fast line-by-line fallback for massive manifests
		maxLen := len(a)
		if len(b) > maxLen {
			maxLen = len(b)
		}
		for i := 0; i < maxLen; i++ {
			hasA := i < len(a)
			hasB := i < len(b)
			if hasA && hasB && a[i] == b[i] {
				raw = append(raw, compareDiffLine{Type: "ctx", LeftLine: i + 1, RightLine: i + 1, Text: a[i]})
			} else {
				if hasA {
					raw = append(raw, compareDiffLine{Type: "del", LeftLine: i + 1, Text: a[i]})
					removed++
				}
				if hasB {
					raw = append(raw, compareDiffLine{Type: "add", RightLine: i + 1, Text: b[i]})
					added++
				}
			}
		}
		return collapseCompareContext(raw, 3), added, removed
	}

	n, m := len(a), len(b)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if a[i] == b[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}

	i, j := 0, 0
	for i < n && j < m {
		if a[i] == b[j] {
			raw = append(raw, compareDiffLine{Type: "ctx", LeftLine: i + 1, RightLine: j + 1, Text: a[i]})
			i++
			j++
		} else if dp[i+1][j] >= dp[i][j+1] {
			raw = append(raw, compareDiffLine{Type: "del", LeftLine: i + 1, Text: a[i]})
			removed++
			i++
		} else {
			raw = append(raw, compareDiffLine{Type: "add", RightLine: j + 1, Text: b[j]})
			added++
			j++
		}
	}
	for i < n {
		raw = append(raw, compareDiffLine{Type: "del", LeftLine: i + 1, Text: a[i]})
		removed++
		i++
	}
	for j < m {
		raw = append(raw, compareDiffLine{Type: "add", RightLine: j + 1, Text: b[j]})
		added++
		j++
	}

	return collapseCompareContext(raw, 3), added, removed
}

func collapseCompareContext(lines []compareDiffLine, radius int) []compareDiffLine {
	if len(lines) == 0 {
		return lines
	}
	keep := make([]bool, len(lines))
	hasChanges := false
	for idx, l := range lines {
		if l.Type == "add" || l.Type == "del" {
			hasChanges = true
			start := idx - radius
			if start < 0 {
				start = 0
			}
			end := idx + radius
			if end >= len(lines) {
				end = len(lines) - 1
			}
			for k := start; k <= end; k++ {
				keep[k] = true
			}
		}
	}
	if !hasChanges {
		return nil
	}

	out := make([]compareDiffLine, 0, len(lines))
	skipping := false
	for idx, l := range lines {
		if keep[idx] {
			skipping = false
			out = append(out, l)
		} else if !skipping {
			skipping = true
			out = append(out, compareDiffLine{Type: "sep", Text: "··· unchanged lines omitted ···"})
		}
	}
	return out
}
