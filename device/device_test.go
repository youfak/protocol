package device

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

// appendUnknownField appends a length-delimited field that this build does not
// know about, standing in for a field added by a newer client.
func appendUnknownField(b []byte, fieldNum uint64, payload []byte) []byte {
	out := protowire.AppendVarint(b, fieldNum<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	return append(out, payload...)
}

func TestDeviceIdentityRoundTrip(t *testing.T) {
	want := &DeviceIdentity{
		DeviceID:          "device-1",
		UserID:            "user-1",
		Platform:          DevicePlatform_DEVICE_PLATFORM_ANDROID,
		IdentityPublicKey: []byte{1, 2, 3, 4},
		DeviceName:        "phone",
		RegisteredAt:      1710774468519,
		TrustState:        DeviceTrustState_DEVICE_TRUST_STATE_TRUSTED,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceIdentity
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the message:\nwant %v\n got %v", want, &got)
	}
}

func TestDeviceIdentityPreservesUnknownFields(t *testing.T) {
	// A newer client adds field 999. An older build must keep it so that
	// forwarding the message does not silently drop data.
	raw, err := proto.Marshal(&DeviceIdentity{DeviceID: "device-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	raw = appendUnknownField(raw, 999, payload)

	var got DeviceIdentity
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceID != "device-1" {
		t.Fatalf("known field lost: %q", got.DeviceID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}

func TestDeviceIdentityToleratesUnknownEnumValue(t *testing.T) {
	// A newer client may send an enum value this build does not know. It must
	// not panic and must survive a round trip.
	const futureState = DeviceTrustState(4242)
	want := &DeviceIdentity{DeviceID: "device-1", TrustState: futureState}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceIdentity
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.TrustState != futureState {
		t.Fatalf("unknown enum value not preserved: got %d, want %d", got.TrustState, futureState)
	}
}

func TestDeviceIdentityParsesEmptyMessage(t *testing.T) {
	// A build that omits every field must still parse, with proto3 defaults.
	var got DeviceIdentity
	if err := proto.Unmarshal(nil, &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceID != "" || got.TrustState != DeviceTrustState_DEVICE_TRUST_STATE_UNSPECIFIED {
		t.Fatalf("defaults are wrong: %v", &got)
	}
}

func TestTerminalTrustStatesAreDistinct(t *testing.T) {
	// REVOKED and EXPIRED are terminal; collapsing them would allow a revoked
	// credential to be treated as merely expired.
	if DeviceTrustState_DEVICE_TRUST_STATE_REVOKED == DeviceTrustState_DEVICE_TRUST_STATE_EXPIRED {
		t.Fatal("revoked and expired must be different values")
	}
}

func TestPublicKeyDirectoryEntryKeepsVersionAndExpiry(t *testing.T) {
	want := &PublicKeyDirectoryEntry{
		DeviceID:         "device-1",
		UserID:           "user-1",
		IdentityPublicKey: []byte{9, 9},
		SignedPreKey:     []byte{8},
		SignedPreKeyID:   7,
		Signature:        []byte{6},
		ExpiresAt:        1710774468519,
		DirectoryVersion: 12,
		Sequence:         34,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got PublicKeyDirectoryEntry
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the entry:\nwant %v\n got %v", want, &got)
	}
}
