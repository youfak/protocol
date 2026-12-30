package device

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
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
		DeviceID:          "device-1",
		UserID:            "user-1",
		IdentityPublicKey: []byte{9, 9},
		SignedPreKey:      []byte{8},
		SignedPreKeyID:    7,
		Signature:         []byte{6},
		ExpiresAt:         1710774468519,
		DirectoryVersion:  12,
		Sequence:          34,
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

// assertFieldNumbers pins the committed field numbers of a message.
//
// AGENTS.md section 7.2 allows adding fields but never moving or renumbering an
// existing one, because a renumbered field silently changes the wire format for
// every deployed client. Update this list when a field is added, and use a new
// number for it.
func assertFieldNumbers(t *testing.T, msg proto.Message, want map[string]int32) {
	t.Helper()
	fields := msg.ProtoReflect().Descriptor().Fields()
	for name, num := range want {
		fd := fields.ByName(protoreflect.Name(name))
		if fd == nil {
			t.Fatalf("field %q disappeared", name)
		}
		if int32(fd.Number()) != num {
			t.Fatalf("field %q moved from %d to %d", name, num, fd.Number())
		}
	}
	if fields.Len() != len(want) {
		t.Fatalf("field count is %d, want %d: a new field must use a new number and be recorded here", fields.Len(), len(want))
	}
}

func TestDeviceIdentityFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceIdentity{}, map[string]int32{
		"deviceID":          1,
		"userID":            2,
		"platform":          3,
		"identityPublicKey": 4,
		"deviceName":        5,
		"registeredAt":      6,
		"trustState":        7,
		"trustLevel":        8,
		"lastActiveAt":      9,
		"idleExpiresAt":     10,
	})
}

func TestDeviceAuthChallengeFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceAuthChallenge{}, map[string]int32{
		"challengeID":         1,
		"userID":              2,
		"requestingDeviceID":  3,
		"requestingPublicKey": 4,
		"requestingPlatform":  5,
		"deviceName":          6,
		"issuedAt":            7,
		"expiresAt":           8,
		"nonce":               9,
		"sessionID":           10,
		"approximateRegion":   11,
	})
}

func TestDeviceAuthorizationRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceAuthorizationResp{}, map[string]int32{
		"approved":                 1,
		"device":                   2,
		"reason":                   3,
		"trustVersion":             4,
		"outcome":                  5,
		"grantsHistoryAccess":      6,
		"canAuthorizeOtherDevices": 7,
	})
}

// TestAuthorizationRespDefaultsDenyEverything pins the invariant that an empty
// or truncated response can never be read as an approval or as an access grant.
func TestAuthorizationRespDefaultsDenyEverything(t *testing.T) {
	var resp DeviceAuthorizationResp
	if resp.Approved {
		t.Fatal("an empty authorization response must not be an approval")
	}
	if resp.Outcome != DeviceAuthorizationOutcome_DEVICE_AUTHORIZATION_OUTCOME_UNSPECIFIED {
		t.Fatalf("outcome = %v, want unspecified", resp.Outcome)
	}
	if resp.GrantsHistoryAccess {
		t.Fatal("an empty authorization response must not grant history access")
	}
	if resp.CanAuthorizeOtherDevices {
		t.Fatal("an empty authorization response must not grant the right to approve other devices")
	}
}

// TestRevocationNoticeDefaultsToSignOut pins that an empty notice does not
// claim a loss of trust: an ordinary sign-out must not trigger key rotation.
func TestRevocationNoticeDefaultsToSignOut(t *testing.T) {
	var notice DeviceRevocationNotice
	if notice.RevokesTrust {
		t.Fatal("an empty revocation notice must not claim that trust was revoked")
	}
	if notice.RevokeAllOtherDevices {
		t.Fatal("an empty revocation notice must not sign out other devices")
	}
}

// TestRegisterDeviceRespCarriesTheLimitSignal pins that the server can surface
// a reached device limit instead of silently evicting a trusted device.
func TestRegisterDeviceRespCarriesTheLimitSignal(t *testing.T) {
	fields := (&RegisterDeviceResp{}).ProtoReflect().Descriptor().Fields()
	if fields.ByName("deviceLimitReached") == nil {
		t.Fatal("deviceLimitReached must exist so the server can surface the limit")
	}
	if fields.ByName("policy") == nil {
		t.Fatal("policy must exist so the client can show the account device policy")
	}
}

func TestTrustLevelsAreDistinct(t *testing.T) {
	if DeviceTrustLevel_DEVICE_TRUST_LEVEL_TEMPORARY_GUEST == DeviceTrustLevel_DEVICE_TRUST_LEVEL_FULL {
		t.Fatal("a temporary guest session must not share a value with a full device")
	}
	if DeviceAuthorizationOutcome_DEVICE_AUTHORIZATION_OUTCOME_APPROVED == DeviceAuthorizationOutcome_DEVICE_AUTHORIZATION_OUTCOME_REJECTED {
		t.Fatal("approval and rejection must be different values")
	}
}

func TestDeviceAccountPolicyRoundTrip(t *testing.T) {
	want := &DeviceAccountPolicy{
		MaxDevices:            5,
		IdleExpiryMs:          7776000000,
		TemporaryGuestAllowed: true,
		PolicyVersion:         3,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceAccountPolicy
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the policy:\nwant %v\n got %v", want, &got)
	}
}

func TestDeviceLoginRecordRoundTrip(t *testing.T) {
	want := &DeviceLoginRecord{
		DeviceID:          "device-1",
		LoggedInAt:        1710774468519,
		ApproximateRegion: "CN-SC",
		Platform:          DevicePlatform_DEVICE_PLATFORM_WEB,
		Anomaly:           true,
		AnomalyReason:     "new region",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceLoginRecord
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the record:\nwant %v\n got %v", want, &got)
	}
}

func TestUnknownTrustLevelAndOutcomeSurviveRoundTrip(t *testing.T) {
	const futureLevel = DeviceTrustLevel(4242)
	const futureOutcome = DeviceAuthorizationOutcome(4243)

	want := &DeviceIdentity{DeviceID: "device-1", TrustLevel: futureLevel}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceIdentity
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.TrustLevel != futureLevel {
		t.Fatalf("unknown trust level not preserved: got %d, want %d", got.TrustLevel, futureLevel)
	}

	resp := &DeviceAuthorizationResp{Outcome: futureOutcome}
	raw, err = proto.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	var gotResp DeviceAuthorizationResp
	if err := proto.Unmarshal(raw, &gotResp); err != nil {
		t.Fatal(err)
	}
	if gotResp.Outcome != futureOutcome {
		t.Fatalf("unknown outcome not preserved: got %d, want %d", gotResp.Outcome, futureOutcome)
	}
}

// TestNewMessagesPreserveUnknownFields keeps the forwarding guarantee for the
// messages added for the device centre.
func TestNewMessagesPreserveUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&DeviceAccountPolicy{MaxDevices: 2})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	raw = appendUnknownField(raw, 999, payload)

	var got DeviceAccountPolicy
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.MaxDevices != 2 {
		t.Fatalf("known field lost: %d", got.MaxDevices)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}
