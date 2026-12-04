package driver

import (
	"reflect"
	"testing"
)

func TestInlineSecretsFromParameters(t *testing.T) {
	params := map[string]string{
		"name":      "agent-fs",
		"metaurl":   "redis://:pass@redis:6379/1",
		"storage":   "s3",
		"bucket":    "http://minio:9000/aaa",
		"accessKey": "pocadmin",
		"secretKey": "PocMinio2026",
		"subdir":    "agents",
		"unrelated": "value",
	}
	got := InlineSecretsFromParameters(params)
	want := map[string]string{
		"name":       "agent-fs",
		"metaurl":    "redis://:pass@redis:6379/1",
		"storage":    "s3",
		"bucket":     "http://minio:9000/aaa",
		"access-key": "pocadmin",
		"secret-key": "PocMinio2026",
		"subdir":     "agents",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("InlineSecretsFromParameters() = %#v, want %#v", got, want)
	}

	if got := InlineSecretsFromParameters(map[string]string{"unrelated": "value"}); got != nil {
		t.Fatalf("expected nil for parameters without credentials, got %#v", got)
	}
}

func TestInlineSecretsRoundTrip(t *testing.T) {
	secrets := map[string]string{
		"name":       "agent-fs",
		"metaurl":    "redis://:pass@redis:6379/1",
		"access-key": "pocadmin",
		"secret-key": "PocMinio2026",
	}
	encoded, err := EncodeInlineSecrets(secrets)
	if err != nil {
		t.Fatalf("EncodeInlineSecrets() error = %v", err)
	}
	decoded, err := DecodeInlineSecrets(encoded)
	if err != nil {
		t.Fatalf("DecodeInlineSecrets() error = %v", err)
	}
	if !reflect.DeepEqual(decoded, secrets) {
		t.Fatalf("round trip = %#v, want %#v", decoded, secrets)
	}
	if _, err := DecodeInlineSecrets("not-base64"); err == nil {
		t.Fatal("expected error for invalid base64")
	}
}

func TestResolveSubPathTemplate(t *testing.T) {
	const volumeName = "substrate-8f3a2c1d-4b5e-4c7d-9a1b-2c3d4e5f6a7b-agent-a"
	const encodedVolumeName = "substrate-11111111-1111-1111-1111-111111111111-22222222-2222-2222-2222-222222222222--agent-a"

	cases := []struct {
		name      string
		volume    string
		template  string
		want      string
		wantError bool
	}{
		{
			name:     "empty template keeps volume name",
			volume:   volumeName,
			template: "",
			want:     volumeName,
		},
		{
			name:     "path placeholder decodes separator",
			volume:   encodedVolumeName,
			template: "users/${volume.path}",
			want:     "users/22222222-2222-2222-2222-222222222222/agent-a",
		},
		{
			name:     "actor uid and short name",
			volume:   encodedVolumeName,
			template: "actors/${volume.actorUid}/${volume.shortName}",
			want:     "actors/11111111-1111-1111-1111-111111111111/22222222-2222-2222-2222-222222222222--agent-a",
		},
		{
			name:     "non substrate volume uses full name",
			volume:   "vol-test",
			template: "agents/${volume.name}",
			want:     "agents/vol-test",
		},
		{
			name:      "reject traversal",
			volume:    volumeName,
			template:  "users/../../escape",
			wantError: true,
		},
		{
			name:      "reject empty resolved path",
			volume:    volumeName,
			template:  "/",
			wantError: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ResolveSubPathTemplate(tc.volume, tc.template)
			if tc.wantError {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ResolveSubPathTemplate() error = %v", err)
			}
			if got != tc.want {
				t.Fatalf("ResolveSubPathTemplate() = %q, want %q", got, tc.want)
			}
		})
	}
}
