package e2ee

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

func appendUnknownField(b []byte, fieldNum uint64, payload []byte) []byte {
	out := protowire.AppendVarint(b, fieldNum<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	return append(out, payload...)
}

func TestSignalEnvelopeRoundTrip(t *testing.T) {
	want := &EncryptedEnvelope{
		EnvelopeVersion: 1,
		Protocol:        ProtocolKind_PROTOCOL_KIND_SIGNAL,
		CipherSuite:     "signal-v4",
		SenderUserID:    "user-1",
		SenderDeviceID:  "device-1",
		ConversationID:  "si_1_2",
		Aad:             []byte{0x01, 0x02},
		DeviceCiphertexts: []*DeviceCiphertext{
			{TargetDeviceID: "device-2", Ciphertext: []byte{9, 9, 9}, KeyID: "prekey-7"},
			{TargetDeviceID: "device-3", Ciphertext: []byte{8, 8}},
		},
		SenderCounter: 42,
		SentAt:        1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got EncryptedEnvelope
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the envelope:\nwant %v\n got %v", want, &got)
	}
	if got.Mls != nil {
		t.Fatal("a Signal envelope must not carry an MLS message")
	}
	if len(got.DeviceCiphertexts) != 2 {
		t.Fatalf("device ciphertexts = %d, want 2", len(got.DeviceCiphertexts))
	}
}

func TestMLSEnvelopeRoundTrip(t *testing.T) {
	want := &EncryptedEnvelope{
		EnvelopeVersion: 1,
		Protocol:        ProtocolKind_PROTOCOL_KIND_MLS,
		CipherSuite:     "mls-1.0",
		SenderUserID:    "user-1",
		SenderDeviceID:  "device-1",
		ConversationID:  "sg_1",
		Aad:             []byte{0x03},
		Mls: &MLSMessage{
			Message: []byte{1, 2, 3, 4},
			GroupID: "mls-group-1",
			Epoch:   17,
			Kind:    MLSMessageKind_MLS_MESSAGE_KIND_APPLICATION,
		},
		SenderCounter: 7,
		SentAt:        1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got EncryptedEnvelope
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the envelope:\nwant %v\n got %v", want, &got)
	}
	if len(got.DeviceCiphertexts) != 0 {
		t.Fatal("an MLS envelope must not carry per-device Signal ciphertexts")
	}
}

func TestEnvelopePreservesUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&EncryptedEnvelope{ConversationID: "sg_1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	raw = appendUnknownField(raw, 999, payload)

	var got EncryptedEnvelope
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ConversationID != "sg_1" {
		t.Fatalf("known field lost: %q", got.ConversationID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}

func TestEnvelopeToleratesUnknownEnumValues(t *testing.T) {
	const futureKind = ProtocolKind(4242)
	const futureState = SecurityState(4242)
	want := &EncryptedEnvelope{
		ConversationID: "sg_1",
		Protocol:       futureKind,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got EncryptedEnvelope
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Protocol != futureKind {
		t.Fatalf("unknown protocol value not preserved: got %d, want %d", got.Protocol, futureKind)
	}

	rawState, err := proto.Marshal(&ConversationSecurityState{ConversationID: "sg_1", State: futureState})
	if err != nil {
		t.Fatal(err)
	}
	var gotState ConversationSecurityState
	if err := proto.Unmarshal(rawState, &gotState); err != nil {
		t.Fatal(err)
	}
	if gotState.State != futureState {
		t.Fatalf("unknown security state not preserved: got %d, want %d", gotState.State, futureState)
	}
}

func TestEnvelopeCarriesNoKeyMaterialFields(t *testing.T) {
	// The envelope must never gain a field that carries a secret, a key or an
	// attachment key: those stay inside the encrypted body. Adding one here
	// would leak exactly what the envelope exists to protect.
	fields := (&EncryptedEnvelope{}).ProtoReflect().Descriptor().Fields()
	allowed := map[string]bool{
		"envelopeVersion": true, "protocol": true, "cipherSuite": true,
		"senderUserID": true, "senderDeviceID": true, "conversationID": true,
		"aad": true, "deviceCiphertexts": true, "mls": true,
		"senderCounter": true, "sentAt": true,
	}
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		if !allowed[name] {
			t.Fatalf("envelope gained an unexpected field %q; key material and attachment keys must stay inside the encrypted body", name)
		}
	}
}

func TestProtocolKindsAreDistinct(t *testing.T) {
	// Signal and MLS must never collapse: a receiver that cannot tell them
	// apart would try to decrypt with the wrong protocol.
	if ProtocolKind_PROTOCOL_KIND_SIGNAL == ProtocolKind_PROTOCOL_KIND_MLS {
		t.Fatal("Signal and MLS must be different protocol kinds")
	}
}

// TestGetStatusCarriesSignatureBinding pins that a client can learn the tenant
// identifier and the canonical signature input version it must bind its device
// trust signatures to (ADR 0004 section 2.4). Without them a client cannot
// produce a signature the server will accept, and it must not guess.
func TestGetStatusCarriesSignatureBinding(t *testing.T) {
	fields := (&GetStatusResp{}).ProtoReflect().Descriptor().Fields()
	for _, name := range []string{"tenantID", "signatureInputVersion"} {
		if fields.ByName(protoreflect.Name(name)) == nil {
			t.Fatalf("GetStatusResp must carry %q", name)
		}
	}
}

func TestSecurityBlockedIsNotLegacy(t *testing.T) {
	// SECURITY_BLOCKED is a paused state, not permission to send plaintext.
	if SecurityState_SECURITY_STATE_SECURITY_BLOCKED == SecurityState_SECURITY_STATE_LEGACY {
		t.Fatal("SECURITY_BLOCKED must not collapse into LEGACY")
	}
	if SecurityState_SECURITY_STATE_SECURITY_BLOCKED == SecurityState_SECURITY_STATE_E2EE_ACTIVE {
		t.Fatal("SECURITY_BLOCKED must not collapse into E2EE_ACTIVE")
	}
}

func TestConversationSecurityStateRoundTrip(t *testing.T) {
	want := &ConversationSecurityState{
		ConversationID: "sg_1",
		Protocol:       ProtocolKind_PROTOCOL_KIND_MLS,
		State:          SecurityState_SECURITY_STATE_E2EE_REQUIRED,
		CipherSuite:    "mls-1.0",
		GroupID:        "mls-group-1",
		Epoch:          17,
		ActivationSeq:  120,
		StateVersion:   3,
		UpdatedAt:      1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ConversationSecurityState
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the state:\nwant %v\n got %v", want, &got)
	}
}

func TestSecurityEventCarriesNoSecretField(t *testing.T) {
	want := &SecurityEvent{
		EventID:        "event-1",
		ConversationID: "sg_1",
		DeviceID:       "device-1",
		Kind:           SecurityEventKind_SECURITY_EVENT_KIND_DECRYPT_FAILED,
		OccurredAt:     1710774468519,
		StateVersion:   3,
		Detail:         "authentication failed",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got SecurityEvent
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the event:\nwant %v\n got %v", want, &got)
	}

	fields := got.ProtoReflect().Descriptor().Fields()
	allowed := map[string]bool{
		"eventID": true, "conversationID": true, "deviceID": true,
		"kind": true, "occurredAt": true, "stateVersion": true, "detail": true,
	}
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		if !allowed[name] {
			t.Fatalf("security event gained an unexpected field %q; it must never carry a body, a key or a ciphertext", name)
		}
	}
}
