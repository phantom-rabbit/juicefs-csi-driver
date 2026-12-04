package driver

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"

	"github.com/juicedata/juicefs-csi-driver/pkg/config"
)

const (
	// InlineSecretVolumeContextKey carries credentials (base64-encoded JSON)
	// from CreateVolume to NodePublish for orchestrators that do not resolve
	// Kubernetes Secrets (for example substrate).
	InlineSecretVolumeContextKey = "csi.juicefs.com/inline-secret"

	// SubPathTemplateParameter is a StorageClass parameter that derives the
	// JuiceFS sub directory from the CSI volume name.
	//
	// Supported placeholders:
	//   ${volume.name}      full CSI volume name, e.g. substrate-<uid>-agent-a
	//   ${volume.shortName} name with the substrate-<uid>- prefix stripped
	//   ${volume.path}      shortName with "--" replaced by "/"
	//   ${volume.actorUid}  actor uid when the volume name is substrate-<uid>-...
	SubPathTemplateParameter = "subPathTemplate"
)

// inlineCredentialKeys lists StorageClass parameters that hold JuiceFS
// connection credentials. They are not copied into the public volume context.
var inlineCredentialKeys = map[string]struct{}{
	"name":      {},
	"metaurl":   {},
	"storage":   {},
	"bucket":    {},
	"subdir":    {},
	"accesskey": {}, "accesskey2": {},
	"secretkey": {}, "secretkey2": {},
	"access-key": {}, "access-key2": {},
	"secret-key": {}, "secret-key2": {},
	"token": {}, "passphrase": {}, "initconfig": {},
	"configs": {}, "envs": {},
}

// InlineSecretsFromParameters builds a CSI secrets map from StorageClass
// parameters so that StorageClass-only deployments can authenticate without
// Kubernetes Secrets.
func InlineSecretsFromParameters(params map[string]string) map[string]string {
	if len(params) == 0 {
		return nil
	}
	secrets := make(map[string]string)
	for k, v := range params {
		key := strings.ToLower(strings.TrimSpace(k))
		value := strings.TrimSpace(v)
		if value == "" {
			continue
		}
		switch key {
		case "accesskey", "accesskey2", "secretkey", "secretkey2",
			"access-key", "access-key2", "secret-key", "secret-key2":
			secrets[key] = value
		case "name", "metaurl", "storage", "bucket", "subdir",
			"token", "passphrase", "initconfig", "configs", "envs":
			secrets[key] = value
		}
	}
	if len(secrets) == 0 {
		return nil
	}
	// Normalize accesskey/secretkey aliases to the kebab-case keys used by the
	// juicefs CLI and settings parser.
	config.KeysCompatible(secrets)
	return secrets
}

// EncodeInlineSecrets serializes credentials for the volume context.
func EncodeInlineSecrets(secrets map[string]string) (string, error) {
	raw, err := json.Marshal(secrets)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(raw), nil
}

// DecodeInlineSecrets restores credentials from the volume context.
func DecodeInlineSecrets(encoded string) (map[string]string, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	secrets := make(map[string]string)
	if err := json.Unmarshal(raw, &secrets); err != nil {
		return nil, err
	}
	if len(secrets) == 0 {
		return nil, fmt.Errorf("empty inline secret")
	}
	return secrets, nil
}

var substrateVolumeNameRe = regexp.MustCompile(`^substrate-([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})-(.+)$`)

// ResolveSubPathTemplate expands the subPathTemplate StorageClass parameter.
// An empty template keeps the upstream behaviour (sub path equals volume name).
func ResolveSubPathTemplate(volumeName, template string) (string, error) {
	tpl := strings.TrimSpace(template)
	if tpl == "" {
		return volumeName, nil
	}

	actorUID := ""
	shortName := volumeName
	if m := substrateVolumeNameRe.FindStringSubmatch(volumeName); m != nil {
		actorUID = m[1]
		shortName = m[2]
	}

	replacer := strings.NewReplacer(
		"${volume.name}", volumeName,
		"${volume.shortName}", shortName,
		"${volume.path}", strings.ReplaceAll(shortName, "--", "/"),
		"${volume.actorUid}", actorUID,
		"${volume.actorUID}", actorUID,
	)
	resolved := strings.TrimSpace(replacer.Replace(tpl))
	resolved = strings.TrimPrefix(resolved, "/")
	if resolved == "" {
		return "", fmt.Errorf("resolved sub path is empty")
	}
	for _, seg := range strings.Split(resolved, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("invalid path segment %q in %q", seg, resolved)
		}
	}
	cleaned := path.Clean(resolved)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("invalid resolved sub path %q", cleaned)
	}
	return cleaned, nil
}
