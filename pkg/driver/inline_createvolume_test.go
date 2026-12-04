package driver

import (
	"context"
	"testing"

	"github.com/container-storage-interface/spec/lib/go/csi"
	"github.com/golang/mock/gomock"

	"github.com/juicedata/juicefs-csi-driver/pkg/config"
	"github.com/juicedata/juicefs-csi-driver/pkg/juicefs/mocks"
)

func TestCreateVolumeWithInlineParameters(t *testing.T) {
	orig := config.GlobalConfig.EnableSetQuota
	disabled := false
	config.GlobalConfig.EnableSetQuota = &disabled
	defer func() { config.GlobalConfig.EnableSetQuota = orig }()

	mockCtl := gomock.NewController(t)
	defer mockCtl.Finish()
	mockJuicefs := mocks.NewMockInterface(mockCtl)
	driver := controllerService{
		juicefs: mockJuicefs,
		vols:    make(map[string]int64),
	}

	req := &csi.CreateVolumeRequest{
		Name:          "substrate-11111111-1111-1111-1111-111111111111-22222222-2222-2222-2222-222222222222--agent-a",
		CapacityRange: &csi.CapacityRange{RequiredBytes: 1 << 30},
		VolumeCapabilities: []*csi.VolumeCapability{
			{
				AccessType: &csi.VolumeCapability_Mount{Mount: &csi.VolumeCapability_MountVolume{}},
				AccessMode: &csi.VolumeCapability_AccessMode{
					Mode: csi.VolumeCapability_AccessMode_SINGLE_NODE_WRITER,
				},
			},
		},
		Parameters: map[string]string{
			"name":            "agent-fs",
			"metaurl":         "redis://:pass@redis:6379/1",
			"storage":         "s3",
			"bucket":          "http://minio:9000/aaa",
			"accessKey":       "pocadmin",
			"secretKey":       "PocMinio2026",
			"subPathTemplate": "users/${volume.path}",
		},
	}

	resp, err := driver.CreateVolume(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateVolume() error = %v", err)
	}
	volCtx := resp.GetVolume().GetVolumeContext()
	if got := volCtx["subPath"]; got != "users/22222222-2222-2222-2222-222222222222/agent-a" {
		t.Fatalf("subPath = %q", got)
	}
	if got := volCtx["subPathTemplate"]; got == "" {
		t.Fatal("subPathTemplate was dropped from volume context")
	}
	for _, key := range []string{"accessKey", "secretKey", "bucket", "metaurl"} {
		if _, ok := volCtx[key]; ok {
			t.Fatalf("credential key %q leaked into volume context", key)
		}
	}
	decoded, err := DecodeInlineSecrets(volCtx[InlineSecretVolumeContextKey])
	if err != nil {
		t.Fatalf("DecodeInlineSecrets() error = %v", err)
	}
	if decoded["access-key"] != "pocadmin" || decoded["secret-key"] != "PocMinio2026" {
		t.Fatalf("decoded inline secrets = %#v", decoded)
	}
}
