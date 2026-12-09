package kube

import "testing"

func TestParseOCLoginCommand(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		want      OCLoginParsed
		wantError bool
	}{
		{
			name:  "standard console copy command",
			input: `oc login --token=sha256~abc123XYZ_token --server=https://api.prod-ocp.example.com:6443`,
			want: OCLoginParsed{
				Server: "https://api.prod-ocp.example.com:6443",
				Token:  "sha256~abc123XYZ_token",
			},
		},
		{
			name:  "space separated flags with namespace and insecure skip tls",
			input: `oc login -s https://api.dev.local:6443/ -t sha256~secret999 -n payments-prod --insecure-skip-tls-verify`,
			want: OCLoginParsed{
				Server:          "https://api.dev.local:6443",
				Token:           "sha256~secret999",
				Namespace:       "payments-prod",
				InsecureSkipTLS: true,
			},
		},
		{
			name:  "quoted values and multiline backslash",
			input: "$ oc login \\\n  --server=\"https://api.ocp.internal:6443\" \\\n  --token='sha256~quoted-token' \\\n  --insecure-skip-tls-verify=true",
			want: OCLoginParsed{
				Server:          "https://api.ocp.internal:6443",
				Token:           "sha256~quoted-token",
				InsecureSkipTLS: true,
			},
		},
		{
			name:  "positional server url without oc prefix",
			input: `https://api.crc.testing:6443 --token=sha256~crc-tok --namespace=default`,
			want: OCLoginParsed{
				Server:    "https://api.crc.testing:6443",
				Token:     "sha256~crc-tok",
				Namespace: "default",
			},
		},
		{
			name:      "missing token",
			input:     `oc login --server=https://api.example.com:6443`,
			wantError: true,
		},
		{
			name:      "missing server",
			input:     `oc login --token=sha256~onlytoken`,
			wantError: true,
		},
		{
			name:      "invalid server scheme",
			input:     `oc login --server=ftp://api.example.com --token=sha256~tok`,
			wantError: true,
		},
		{
			name:      "unterminated quote",
			input:     `oc login --server="https://api.example.com --token=sha256~tok`,
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseOCLoginCommand(tc.input)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error, got nil (parsed=%+v)", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.Server != tc.want.Server || got.Token != tc.want.Token || got.Namespace != tc.want.Namespace || got.InsecureSkipTLS != tc.want.InsecureSkipTLS {
				t.Fatalf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
