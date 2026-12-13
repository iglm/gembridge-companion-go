package packagecheck

import (
	"strings"
	"testing"
)

const hash = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func validXbox() Input {
	return Input{
		Platform: "xbox", PackageName: "LucasMateo.CerezaRoja",
		Publisher: "Lucas Mateo Tabares Franco",
		Version:   "1.0.1", VersionCode: 2,
		PreviousVersion: "1.0.0", PreviousVersionCode: 1,
		ArtifactName: "CerezaRoja.msix", ArtifactBytes: 123456,
		ArtifactSHA256: hash,
		Assets: []Asset{
			{Kind: "icon", Name: "icon.png", Width: 512, Height: 512, Bytes: 100, SHA256: hash},
			{Kind: "splash", Name: "splash.png", Width: 1920, Height: 1080, Bytes: 100, SHA256: hash},
			{Kind: "screenshot", Name: "shot.png", Width: 1920, Height: 1080, Bytes: 100, SHA256: hash},
		},
	}
}

func TestServerOKButDeviceProofOwed(t *testing.T) {
	res := Validate(validXbox())
	if !res.ServerOK || res.DeviceOK || res.Ready || res.Stage != "device-proof" {
		t.Fatalf("res=%+v", res)
	}
	if len(res.DeviceRequired) != 6 {
		t.Fatalf("device_required=%v", res.DeviceRequired)
	}
}

func TestReadyWithEvidenceBoundDeviceChecks(t *testing.T) {
	in := validXbox()
	for _, id := range RequiredDeviceChecks("xbox") {
		in.DeviceChecklist = append(in.DeviceChecklist,
			DeviceCheck{ID: id, Status: "passed", EvidenceSHA256: hash})
	}
	res := Validate(in)
	if !res.Ready || res.Stage != "ready" || len(res.Errors) != 0 {
		t.Fatalf("res=%+v", res)
	}
}

func TestDeclaredDevicePassWithoutEvidenceDoesNotCount(t *testing.T) {
	in := validXbox()
	for _, id := range RequiredDeviceChecks("xbox") {
		in.DeviceChecklist = append(in.DeviceChecklist,
			DeviceCheck{ID: id, Status: "passed"}) // no evidence hash
	}
	res := Validate(in)
	if res.DeviceOK || res.Ready || len(res.Warnings) == 0 {
		t.Fatalf("declared pass accepted: %+v", res)
	}
}

func TestMetadataFailures(t *testing.T) {
	in := validXbox()
	in.Version = "1.0.0" // not increasing
	in.VersionCode = 1
	in.ArtifactSHA256 = "xyz"
	in.Assets = in.Assets[:1] // splash/screenshot missing
	res := Validate(in)
	joined := strings.Join(res.Errors, "; ")
	for _, want := range []string{"not greater", "artifact_sha256", "splash", "screenshot"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("missing %q in %q", want, joined)
		}
	}
	if res.ServerOK {
		t.Fatal("server_ok on broken metadata")
	}
}

func TestAndroidIdentityAndVersionCode(t *testing.T) {
	in := validXbox()
	in.Platform = "android"
	in.PackageName = "Cloud.LucasMateo.Companion" // uppercase: invalid
	in.VersionCode = 0
	res := Validate(in)
	joined := strings.Join(res.Errors, "; ")
	if !strings.Contains(joined, "applicationId") || !strings.Contains(joined, "version_code") {
		t.Fatalf("errors=%q", joined)
	}
}
