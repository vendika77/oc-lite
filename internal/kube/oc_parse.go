package kube

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"strings"
	"time"
	"unicode"
)

// OCLoginParsed holds the parsed parameters from an `oc login` command or token snippet.
type OCLoginParsed struct {
	Server          string `json:"server"`
	Token           string `json:"-"`
	Namespace       string `json:"namespace,omitempty"`
	InsecureSkipTLS bool   `json:"insecureSkipTls"`
}

// LocalOCInfo summarizes whether the local `oc` CLI is installed and has an active session.
// It never exposes the raw bearer token.
type LocalOCInfo struct {
	Available bool   `json:"available"`
	LoggedIn  bool   `json:"loggedIn"`
	Server    string `json:"server,omitempty"`
	User      string `json:"user,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ParseOCLoginCommand parses an `oc login` command copied from the OpenShift Web Console
// or typed in a terminal.
func ParseOCLoginCommand(input string) (OCLoginParsed, error) {
	var parsed OCLoginParsed

	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return parsed, errors.New("oc login command is empty")
	}

	args, err := splitShellArgs(trimmed)
	if err != nil {
		return parsed, fmt.Errorf("invalid command syntax: %w", err)
	}
	if len(args) == 0 {
		return parsed, errors.New("oc login command is empty")
	}

	// Strip optional leading shell prompt "$", "oc", and "login".
	idx := 0
	if idx < len(args) && args[idx] == "$" {
		idx++
	}
	if idx < len(args) && (args[idx] == "oc" || strings.HasSuffix(args[idx], "/oc") || strings.EqualFold(args[idx], "oc.exe")) {
		idx++
	}
	if idx < len(args) && args[idx] == "login" {
		idx++
	}

	for idx < len(args) {
		arg := args[idx]
		switch {
		case arg == "--token" || arg == "-t":
			if idx+1 >= len(args) {
				return parsed, errors.New("missing value for --token")
			}
			parsed.Token = strings.TrimSpace(args[idx+1])
			idx += 2
		case strings.HasPrefix(arg, "--token="):
			parsed.Token = strings.TrimSpace(strings.TrimPrefix(arg, "--token="))
			idx++
		case strings.HasPrefix(arg, "-t="):
			parsed.Token = strings.TrimSpace(strings.TrimPrefix(arg, "-t="))
			idx++

		case arg == "--server" || arg == "-s":
			if idx+1 >= len(args) {
				return parsed, errors.New("missing value for --server")
			}
			parsed.Server = strings.TrimSpace(args[idx+1])
			idx += 2
		case strings.HasPrefix(arg, "--server="):
			parsed.Server = strings.TrimSpace(strings.TrimPrefix(arg, "--server="))
			idx++
		case strings.HasPrefix(arg, "-s="):
			parsed.Server = strings.TrimSpace(strings.TrimPrefix(arg, "-s="))
			idx++

		case arg == "--namespace" || arg == "-n":
			if idx+1 >= len(args) {
				return parsed, errors.New("missing value for --namespace")
			}
			parsed.Namespace = strings.TrimSpace(args[idx+1])
			idx += 2
		case strings.HasPrefix(arg, "--namespace="):
			parsed.Namespace = strings.TrimSpace(strings.TrimPrefix(arg, "--namespace="))
			idx++
		case strings.HasPrefix(arg, "-n="):
			parsed.Namespace = strings.TrimSpace(strings.TrimPrefix(arg, "-n="))
			idx++

		case arg == "--insecure-skip-tls-verify":
			parsed.InsecureSkipTLS = true
			idx++
		case strings.HasPrefix(arg, "--insecure-skip-tls-verify="):
			val := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(arg, "--insecure-skip-tls-verify=")))
			switch val {
			case "true", "1", "yes":
				parsed.InsecureSkipTLS = true
			case "false", "0", "no":
				parsed.InsecureSkipTLS = false
			default:
				return parsed, fmt.Errorf("invalid value for --insecure-skip-tls-verify: %q", val)
			}
			idx++

		case strings.HasPrefix(arg, "-"):
			// Skip unknown flags cleanly; if it is a separate value flag without '=', skip only if next arg doesn't look like a flag or URL.
			if !strings.Contains(arg, "=") && idx+1 < len(args) && !strings.HasPrefix(args[idx+1], "-") && !strings.HasPrefix(args[idx+1], "http://") && !strings.HasPrefix(args[idx+1], "https://") {
				idx += 2
			} else {
				idx++
			}

		default:
			// Positional argument: treat as server URL if it looks like HTTP(S) and server is not yet set.
			if parsed.Server == "" && (strings.HasPrefix(arg, "https://") || strings.HasPrefix(arg, "http://")) {
				parsed.Server = strings.TrimSpace(arg)
			}
			idx++
		}
	}

	parsed.Server = strings.TrimRight(parsed.Server, "/")
	if err := ValidateServerURL(parsed.Server); err != nil {
		return parsed, err
	}
	if strings.TrimSpace(parsed.Token) == "" {
		return parsed, errors.New("bearer token is required (--token=...)")
	}

	return parsed, nil
}

// ValidateServerURL ensures the cluster API URL uses http(s) and has a valid host.
func ValidateServerURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return errors.New("server URL is required (--server=https://...)")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid server URL: %w", err)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return fmt.Errorf("server URL must start with https:// or http:// (got %q)", u.Scheme)
	}
	if u.Host == "" {
		return errors.New("server URL is missing host")
	}
	return nil
}

// splitShellArgs splits a shell-like command string, supporting single/double quotes and backslash escapes.
func splitShellArgs(input string) ([]string, error) {
	// Normalize backslash line continuations before parsing.
	normalized := strings.ReplaceAll(input, "\\\r\n", " ")
	normalized = strings.ReplaceAll(normalized, "\\\n", " ")

	var args []string
	var cur strings.Builder
	inToken := false
	quote := rune(0)
	escaped := false

	for _, r := range normalized {
		if escaped {
			cur.WriteRune(r)
			escaped = false
			inToken = true
			continue
		}

		if quote == '\'' {
			if r == '\'' {
				quote = 0
			} else {
				cur.WriteRune(r)
			}
			inToken = true
			continue
		}

		if quote == '"' {
			if r == '"' {
				quote = 0
			} else if r == '\\' {
				escaped = true
			} else {
				cur.WriteRune(r)
			}
			inToken = true
			continue
		}

		switch {
		case r == '\\':
			escaped = true
			inToken = true
		case r == '\'' || r == '"':
			quote = r
			inToken = true
		case unicode.IsSpace(r):
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(r)
			inToken = true
		}
	}

	if escaped {
		return nil, errors.New("unterminated escape sequence")
	}
	if quote != 0 {
		return nil, errors.New("unterminated quote in command")
	}
	if inToken {
		args = append(args, cur.String())
	}

	return args, nil
}

// DetectLocalOCSession checks whether the `oc` CLI is available and signed in locally.
func DetectLocalOCSession(ctx context.Context) (*LocalOCInfo, error) {
	info := &LocalOCInfo{}
	ocPath, err := exec.LookPath("oc")
	if err != nil || ocPath == "" {
		return info, nil
	}
	info.Available = true

	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	user, err := runOCCommand(cctx, ocPath, "whoami")
	if err != nil {
		info.Error = "oc CLI found, but no active session (run `oc login`)"
		return info, nil
	}
	info.LoggedIn = true
	info.User = user

	if server, err := runOCCommand(cctx, ocPath, "whoami", "--show-server"); err == nil {
		info.Server = strings.TrimRight(server, "/")
	}
	if ns, err := runOCCommand(cctx, ocPath, "project", "-q"); err == nil {
		info.Namespace = ns
	}

	return info, nil
}

// ReadLocalOCToken reads the active server, bearer token, and project from the local `oc` CLI.
func ReadLocalOCToken(ctx context.Context) (OCLoginParsed, error) {
	var parsed OCLoginParsed
	ocPath, err := exec.LookPath("oc")
	if err != nil || ocPath == "" {
		return parsed, errors.New("oc CLI not found in PATH")
	}

	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	token, err := runOCCommand(cctx, ocPath, "whoami", "-t")
	if err != nil || token == "" {
		return parsed, errors.New("could not read token from local oc session (make sure you ran `oc login`)")
	}

	server, err := runOCCommand(cctx, ocPath, "whoami", "--show-server")
	if err != nil || server == "" {
		return parsed, errors.New("could not read server URL from local oc session")
	}

	parsed.Token = token
	parsed.Server = strings.TrimRight(server, "/")
	if err := ValidateServerURL(parsed.Server); err != nil {
		return parsed, err
	}

	if ns, err := runOCCommand(cctx, ocPath, "project", "-q"); err == nil {
		parsed.Namespace = ns
	}

	if skipTLS, err := runOCCommand(cctx, ocPath, "config", "view", "--minify", "-o", "jsonpath={.clusters[0].cluster.insecure-skip-tls-verify}"); err == nil {
		if strings.EqualFold(strings.TrimSpace(skipTLS), "true") {
			parsed.InsecureSkipTLS = true
		}
	}

	return parsed, nil
}

func runOCCommand(ctx context.Context, ocPath string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, ocPath, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", errors.New(msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}
