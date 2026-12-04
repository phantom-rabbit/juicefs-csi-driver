# Inline credentials and volume-name based sub paths

This fork adds two capabilities that let an orchestrator which calls the CSI
driver directly (for example [substrate](https://github.com/agent-substrate/substrate))
use JuiceFS without resolving Kubernetes Secrets:

1. **Inline credentials**: read JuiceFS connection settings from StorageClass
   `parameters` instead of `CreateVolumeRequest.Secrets` /
   `NodePublishVolumeRequest.Secrets`.
2. **`subPathTemplate`**: derive the JuiceFS sub directory from the CSI volume
   name, so one StorageClass can serve many volumes with isolated paths.

Upstream behaviour is unchanged when `Secrets` is provided or
`subPathTemplate` is empty.

## StorageClass

```yaml
apiVersion: storage.k8s.io/v1
kind: StorageClass
metadata:
  name: juicefs-all
provisioner: csi.juicefs.com
reclaimPolicy: Retain
parameters:
  # Inline JuiceFS connection settings (normally provided through a Secret).
  name: agent-fs
  metaurl: redis://:password@redis.juicefs.svc:6379/1
  storage: s3
  bucket: http://minio.poc-storage.svc.cluster.local:9000/aaa
  accessKey: pocadmin
  secretKey: PocMinio2026
  # Optional: derive the sub directory from the volume name (see below).
  subPathTemplate: "users/${volume.path}"
  # Optional: JuiceFS mount flags, comma separated.
  # mountOptions: "cache-size=102400,writeback_cache"
```

`accessKey` / `secretKey` (camelCase) and `access-key` / `secret-key`
(kebab-case) are both accepted. The following keys are recognised as
credentials and are **not** copied into the public volume context:
`name`, `metaurl`, `storage`, `bucket`, `subdir`, `access-key`,
`access-key2`, `secret-key`, `secret-key2`, `token`, `passphrase`,
`initconfig`, `configs`, `envs`.

The credentials are put into the volume context as a base64-encoded JSON blob
under the key `csi.juicefs.com/inline-secret`, so `NodePublishVolume` (which
does not receive StorageClass parameters from such orchestrators) can mount the
volume. Treat the volume context as sensitive: it is stored by the
orchestrator and may be visible through its API.

## `subPathTemplate`

`CreateVolume` normally uses the CSI volume name as the JuiceFS sub directory.
With `subPathTemplate` the name is expanded first:

| Placeholder | Value |
|---|---|
| `${volume.name}` | full CSI volume name |
| `${volume.shortName}` | volume name with a `substrate-<uid>-` prefix stripped |
| `${volume.path}` | `shortName` with `--` replaced by `/` |
| `${volume.actorUid}` | the `<uid>` from `substrate-<uid>-...` |

Example: a volume named
`substrate-11111111-1111-1111-1111-111111111111-22222222-2222-2222-2222-222222222222--agent-a`
with `subPathTemplate: users/${volume.path}` results in
`users/22222222-2222-2222-2222-222222222222/agent-a`.

The resolved path is validated: empty segments, `.` and `..` are rejected.
Nested directories are created with `MkdirAll` during `NodePublishVolume`.

Volume names must stay within the DNS label limit (63 characters, lowercase
alphanumerics and `-`). When encoding a path in the volume name, use `--` as
the separator; UUIDs never contain `--`.

## Template example

```yaml
volumes:
  - name: "22222222-2222-2222-2222-222222222222--agent-a"
    external:
      template:
        capacityBytes: "1073741824"
        storageClassName: juicefs-all
containers:
  - name: app
    volumeMounts:
      - name: "22222222-2222-2222-2222-222222222222--agent-a"
        mountPath: /data
```

## DeleteVolume

`DeleteVolume` keeps upstream behaviour: volume IDs that do not match the
dynamic `pvc-...` pattern are ignored. Orchestrators that use custom volume
names (such as substrate) therefore leave directories behind; prune them with
a separate job or extend the fork if deletion is required.
