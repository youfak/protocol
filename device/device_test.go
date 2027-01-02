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
		"deviceID":              1,
		"userID":                2,
		"platform":              3,
		"identityPublicKey":     4,
		"deviceName":            5,
		"registeredAt":          6,
		"trustState":            7,
		"trustLevel":            8,
		"lastActiveAt":          9,
		"idleExpiresAt":         10,
		"signingPublicKey":      11,
		"signatureAlgorithm":    12,
		"signingKeyVersion":     13,
		"mlsSignaturePublicKey": 14,
	})
}

func TestDeviceAuthChallengeFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceAuthChallenge{}, map[string]int32{
		"challengeID":                     1,
		"userID":                          2,
		"requestingDeviceID":              3,
		"requestingPublicKey":             4,
		"requestingPlatform":              5,
		"deviceName":                      6,
		"issuedAt":                        7,
		"expiresAt":                       8,
		"nonce":                           9,
		"sessionID":                       10,
		"approximateRegion":               11,
		"requestingSigningPublicKey":      12,
		"requestingMLSSignaturePublicKey": 13,
		"signatureAlgorithm":              14,
		"keyVersion":                      15,
		"directoryVersion":                16,
		"tenantID":                        17,
		"signatureInputVersion":           18,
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

// ---- ADR 0004: device trust signatures, key separation, directory checkpoint ----

// TestSignatureAlgorithmNeverDefaultsToEd25519 pins that a missing algorithm
// identifier can never be read as the accepted algorithm. A deployment must
// reject an unspecified algorithm instead of assuming one.
func TestSignatureAlgorithmNeverDefaultsToEd25519(t *testing.T) {
	if SignatureAlgorithm_SIGNATURE_ALGORITHM_UNSPECIFIED == SignatureAlgorithm_SIGNATURE_ALGORITHM_ED25519 {
		t.Fatal("an unspecified signature algorithm must not equal Ed25519")
	}
	var alg SignatureAlgorithm
	if alg == SignatureAlgorithm_SIGNATURE_ALGORITHM_ED25519 {
		t.Fatal("the zero value must not be Ed25519")
	}
}

func TestPublicKeyDirectoryEntryFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &PublicKeyDirectoryEntry{}, map[string]int32{
		"deviceID":              1,
		"userID":                2,
		"identityPublicKey":     3,
		"signedPreKey":          4,
		"signedPreKeyID":        5,
		"signature":             6,
		"expiresAt":             7,
		"directoryVersion":      8,
		"sequence":              9,
		"signingPublicKey":      10,
		"signatureAlgorithm":    11,
		"mlsSignaturePublicKey": 12,
		"keyVersion":            13,
		"signatureInputVersion": 14,
		"tenantID":              15,
		"issuedAt":              16,
		"operationID":           17,
	})
}

func TestRegisterDeviceReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &RegisterDeviceReq{}, map[string]int32{
		"deviceID":              1,
		"platform":              2,
		"identityPublicKey":     3,
		"deviceName":            4,
		"proof":                 5,
		"operationID":           6,
		"signingPublicKey":      7,
		"signatureAlgorithm":    8,
		"mlsSignaturePublicKey": 9,
		"keyVersion":            10,
		"signatureInputVersion": 11,
		"issuedAt":              12,
		"expiresAt":             13,
	})
}

func TestDeviceAuthorizationReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceAuthorizationReq{}, map[string]int32{
		"challengeID":            1,
		"authorizingDeviceID":    2,
		"authorizationSignature": 3,
		"authorizedAt":           4,
		"method":                 5,
		"signatureAlgorithm":     6,
		"signatureInputVersion":  7,
		"expiresAt":              8,
	})
}

func TestDeviceTrustRecordFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceTrustRecord{}, map[string]int32{
		"userID":                1,
		"deviceID":              2,
		"trustState":            3,
		"stateChangedAt":        4,
		"changedByDeviceID":     5,
		"reason":                6,
		"version":               7,
		"evidenceSignature":     8,
		"signatureAlgorithm":    9,
		"signatureInputVersion": 10,
	})
}

func TestDeviceRevocationNoticeFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceRevocationNotice{}, map[string]int32{
		"userID":                   1,
		"deviceID":                 2,
		"revokedAt":                3,
		"reason":                   4,
		"trustVersion":             5,
		"revokeAllOtherDevices":    6,
		"revokesTrust":             7,
		"directoryVersion":         8,
		"revokedByDeviceID":        9,
		"revocationSignature":      10,
		"signatureAlgorithm":       11,
		"signatureInputVersion":    12,
		"tenantID":                 13,
		"operationID":              14,
		"issuedAt":                 15,
		"expiresAt":                16,
		"expectedDirectoryVersion": 17,
		"authorizingKeyVersion":    18,
		"revokedDeviceID":          19,
	})
}

func TestRevokeDeviceRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &RevokeDeviceResp{}, map[string]int32{
		"notice":  1,
		"notices": 2,
	})
}

func TestListDeviceRevocationsReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ListDeviceRevocationsReq{}, map[string]int32{
		"userID":                1,
		"sinceDirectoryVersion": 2,
		"limit":                 3,
	})
}

func TestListDeviceRevocationsRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ListDeviceRevocationsResp{}, map[string]int32{
		"notices":          1,
		"directoryVersion": 2,
		"hasMore":          3,
		"checkpoint":       4,
	})
}

// TestRevocationNoticeCarriesTheWholeSignedInput pins that a notice can be
// verified on its own: every element of the device.revoke signing input
// (docs/protocol/device-signature-inputs.md section 4.3) must be present, so a
// third party rebuilds the signed bytes without asking the server for the
// header it is verifying against.
func TestRevocationNoticeCarriesTheWholeSignedInput(t *testing.T) {
	fields := (&DeviceRevocationNotice{}).ProtoReflect().Descriptor().Fields()
	for _, name := range []string{
		// header
		"tenantID", "userID", "operationID", "issuedAt", "expiresAt",
		// tail
		"revokedByDeviceID", "deviceID", "expectedDirectoryVersion",
		"revokesTrust", "revokeAllOtherDevices", "reason",
		// the signature itself, its algorithm and its input version
		"revocationSignature", "signatureAlgorithm", "signatureInputVersion",
		// which key of the revoking device produced it
		"authorizingKeyVersion",
	} {
		if fields.ByName(protoreflect.Name(name)) == nil {
			t.Fatalf("the notice must carry %q so that it can be verified independently", name)
		}
	}
}

// TestRevocationNoticeNamesTheDeviceItAppliesTo pins the applicability field:
// without it a notice of a revoke-all operation could not say which device it
// covers, and a reader would have to trust the server for that.
func TestRevocationNoticeNamesTheDeviceItAppliesTo(t *testing.T) {
	if (&DeviceRevocationNotice{}).ProtoReflect().Descriptor().Fields().ByName("revokedDeviceID") == nil {
		t.Fatal("a notice must name the device it applies to")
	}
}

func TestRevokeDeviceReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &RevokeDeviceReq{}, map[string]int32{
		"deviceID":                 1,
		"reason":                   2,
		"revokeAllOtherDevices":    3,
		"operationID":              4,
		"revocationSignature":      5,
		"signatureAlgorithm":       6,
		"signatureInputVersion":    7,
		"expectedDirectoryVersion": 8,
		"revokesTrust":             9,
		"issuedAt":                 10,
		"expiresAt":                11,
		"authorizingDeviceID":      12,
	})
}

func TestRotateDeviceKeysReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &RotateDeviceKeysReq{}, map[string]int32{
		"deviceID":                 1,
		"newSigningPublicKey":      2,
		"newIdentityPublicKey":     3,
		"newMLSSignaturePublicKey": 4,
		"oldKeyVersion":            5,
		"newKeyVersion":            6,
		"rotationSignature":        7,
		"signatureAlgorithm":       8,
		"signatureInputVersion":    9,
		"operationID":              10,
		"issuedAt":                 11,
		"expiresAt":                12,
	})
}

func TestDirectoryCheckpointFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DirectoryCheckpoint{}, map[string]int32{
		"directoryVersion":      1,
		"sequence":              2,
		"issuedAt":              3,
		"rootHash":              4,
		"signature":             5,
		"signatureAlgorithm":    6,
		"signatureInputVersion": 7,
		"keyID":                 8,
		"transparency":          9,
	})
}

// TestEmptyRevokeRequestDoesNotRevokeTrust pins the safe defaults of a
// revocation: an empty or truncated request must look like an unsigned,
// ordinary sign-out of nothing, never like a loss of trust.
func TestEmptyRevokeRequestDoesNotRevokeTrust(t *testing.T) {
	var req RevokeDeviceReq
	if req.RevokesTrust {
		t.Fatal("an empty revocation request must not revoke trust")
	}
	if req.RevokeAllOtherDevices {
		t.Fatal("an empty revocation request must not sign out other devices")
	}
	if len(req.RevocationSignature) != 0 {
		t.Fatal("an empty revocation request must be visibly unsigned")
	}
}

// TestEmptyCheckpointClaimsNeitherSignatureNorTransparency pins that an empty
// checkpoint cannot be mistaken for a signed statement or for a transparency
// proof. While transparency is unimplemented the deployment must not claim it.
func TestEmptyCheckpointClaimsNeitherSignatureNorTransparency(t *testing.T) {
	var cp DirectoryCheckpoint
	if cp.SignatureAlgorithm == SignatureAlgorithm_SIGNATURE_ALGORITHM_ED25519 {
		t.Fatal("an empty checkpoint must not look signed with Ed25519")
	}
	if len(cp.Signature) != 0 {
		t.Fatal("an empty checkpoint must carry no signature")
	}
	if cp.Transparency != nil {
		t.Fatal("a checkpoint must not carry a transparency proof unless one was produced")
	}
}

func TestDirectoryCheckpointRoundTrip(t *testing.T) {
	want := &DirectoryCheckpoint{
		DirectoryVersion:      12,
		Sequence:              34,
		IssuedAt:              1710774468519,
		RootHash:              []byte{1, 2, 3},
		Signature:             []byte{4, 5, 6},
		SignatureAlgorithm:    SignatureAlgorithm_SIGNATURE_ALGORITHM_ED25519,
		SignatureInputVersion: "openim.device.sig.v1",
		KeyID:                 "dir-key-1",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DirectoryCheckpoint
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the checkpoint:\nwant %v\n got %v", want, &got)
	}
}

func TestRotateDeviceKeysRoundTrip(t *testing.T) {
	want := &RotateDeviceKeysReq{
		DeviceID:                 "device-1",
		NewSigningPublicKey:      []byte{1, 2},
		NewIdentityPublicKey:     []byte{3, 4},
		NewMLSSignaturePublicKey: []byte{5, 6},
		OldKeyVersion:            1,
		NewKeyVersion:            2,
		RotationSignature:        []byte{7, 8},
		SignatureAlgorithm:       SignatureAlgorithm_SIGNATURE_ALGORITHM_ED25519,
		SignatureInputVersion:    "openim.device.sig.v1",
		OperationID:              "op-1",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got RotateDeviceKeysReq
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the rotation request:\nwant %v\n got %v", want, &got)
	}
}

// TestDirectoryResponsesCarryACheckpoint pins that a directory read can be
// verified for consistency and rollback, not just for content.
func TestDirectoryResponsesCarryACheckpoint(t *testing.T) {
	for name, msg := range map[string]proto.Message{
		"ListDevicesResp":            &ListDevicesResp{},
		"GetDirectoryEntriesResp":    &GetDirectoryEntriesResp{},
		"ListDeviceRevocationsResp":  &ListDeviceRevocationsResp{},
	} {
		if msg.ProtoReflect().Descriptor().Fields().ByName("checkpoint") == nil {
			t.Fatalf("%s must carry a checkpoint", name)
		}
	}
}

// TestDeviceIdentityCarriesSeparateSigningMaterial pins the key separation
// rule of ADR 0004: the application-layer signing key is a distinct field from
// the Signal identity key, so a build cannot confuse the two.
func TestDeviceIdentityCarriesSeparateSigningMaterial(t *testing.T) {
	fields := (&DeviceIdentity{}).ProtoReflect().Descriptor().Fields()
	if fields.ByName("signingPublicKey") == nil {
		t.Fatal("a device identity must carry a device signing public key")
	}
	if fields.ByName("identityPublicKey") == nil {
		t.Fatal("a device identity must still carry the Signal identity public key")
	}
	if fields.ByName("mlsSignaturePublicKey") == nil {
		t.Fatal("a device identity must carry the bound MLS signature public key")
	}
}

// ---- T2.5: key package and prekey inventory ----

func TestKeyPackageFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &KeyPackage{}, map[string]int32{
		"deviceID":              1,
		"keyPackage":            2,
		"expiresAt":             3,
		"consumed":              4,
		"keyPackageID":          5,
		"signature":             6,
		"signatureAlgorithm":    7,
		"signatureInputVersion": 8,
		"keyVersion":            9,
		"protocol":              10,
		"cipherSuite":           11,
		"oneTime":               12,
		"issuedAt":              13,
		"tenantID":              14,
		"operationID":           15,
	})
}

func TestKeyPackageRejectionFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &KeyPackageRejection{}, map[string]int32{
		"keyPackageID": 1,
		"reason":       2,
	})
}

func TestUploadKeyPackagesRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &UploadKeyPackagesResp{}, map[string]int32{
		"accepted":   1,
		"rejected":   2,
		"remaining":  3,
		"rejections": 4,
	})
}

func TestFetchKeyPackageReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &FetchKeyPackageReq{}, map[string]int32{
		"userID":                1,
		"deviceID":              2,
		"operationID":           3,
		"protocol":              4,
		"cipherSuite":           5,
		"oneTime":               6,
		"requesterDeviceID":     7,
		"requesterKeyVersion":   8,
		"signature":             9,
		"signatureAlgorithm":    10,
		"signatureInputVersion": 11,
		"issuedAt":              12,
		"expiresAt":             13,
	})
}

func TestFetchKeyPackageRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &FetchKeyPackageResp{}, map[string]int32{
		"keyPackage": 1,
		"remaining":  2,
		"exhausted":  3,
	})
}
