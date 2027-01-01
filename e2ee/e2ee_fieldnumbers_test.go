package e2ee

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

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

// assertEnumValues pins the committed numbers of an enum. A renumbered enum
// value silently changes the meaning of an already encoded message, and an
// enum value that disappears changes what an older build accepts.
func assertEnumValues(t *testing.T, values protoreflect.EnumValueDescriptors, want map[string]int32) {
	t.Helper()
	if values.Len() != len(want) {
		t.Fatalf("enum has %d values, want %d: a new value must use a new number and be recorded here", values.Len(), len(want))
	}
	for name, num := range want {
		v := values.ByName(protoreflect.Name(name))
		if v == nil {
			t.Fatalf("enum value %q disappeared", name)
		}
		if int32(v.Number()) != num {
			t.Fatalf("enum value %q moved from %d to %d", name, num, v.Number())
		}
	}
}

func TestDeviceCiphertextFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &DeviceCiphertext{}, map[string]int32{
		"targetDeviceID": 1,
		"ciphertext":     2,
		"keyID":          3,
		"nonce":          4,
		// ADR 0034 section 11.1 (DEC-96): the per-device Signal message kind
		// is an additive field on a new number. Fields 1-4 never move.
		"kind": 5,
	})
}

func TestMLSMessageFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &MLSMessage{}, map[string]int32{
		"message": 1,
		"groupID": 2,
		"epoch":   3,
		"kind":    4,
	})
}

func TestEncryptedEnvelopeFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &EncryptedEnvelope{}, map[string]int32{
		"envelopeVersion":   1,
		"protocol":          2,
		"cipherSuite":       3,
		"senderUserID":      4,
		"senderDeviceID":    5,
		"conversationID":    6,
		"aad":               7,
		"deviceCiphertexts": 8,
		"mls":               9,
		"senderCounter":     10,
		"sentAt":            11,
	})
}

func TestConversationSecurityStateFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ConversationSecurityState{}, map[string]int32{
		"conversationID": 1,
		"protocol":       2,
		"state":          3,
		"cipherSuite":    4,
		"groupID":        5,
		"epoch":          6,
		"activationSeq":  7,
		"stateVersion":   8,
		"updatedAt":      9,
	})
}

func TestSecurityEventFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &SecurityEvent{}, map[string]int32{
		"eventID":        1,
		"conversationID": 2,
		"deviceID":       3,
		"kind":           4,
		"occurredAt":     5,
		"stateVersion":   6,
		"detail":         7,
	})
}

func TestGetStatusReqFieldNumbersAreStable(t *testing.T) {
	// GetStatusReq carries no field today. A new one must use a new number and
	// be recorded here instead of appearing silently.
	assertFieldNumbers(t, &GetStatusReq{}, map[string]int32{})
}

func TestGetStatusRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &GetStatusResp{}, map[string]int32{
		"enabled":               1,
		"userVisible":           2,
		"securityEnforced":      3,
		"serverVersion":         4,
		"minSecureVersion":      5,
		"supportedCipherSuites": 6,
		"serverTime":            7,
		"protocolVersion":       8,
		"tenantID":              9,
		"signatureInputVersion": 10,
	})
}

func TestConversationSecurityStateRPCFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &GetConversationSecurityStateReq{}, map[string]int32{
		"conversationID": 1,
	})
	assertFieldNumbers(t, &GetConversationSecurityStateResp{}, map[string]int32{
		"state": 1,
	})
	assertFieldNumbers(t, &UpdateConversationSecurityStateReq{}, map[string]int32{
		"state":       1,
		"operationID": 2,
	})
	assertFieldNumbers(t, &UpdateConversationSecurityStateResp{}, map[string]int32{
		"state":               1,
		"conflict":            2,
		"currentStateVersion": 3,
	})
}

func TestE2EEEnumValuesAreStable(t *testing.T) {
	assertEnumValues(t, ProtocolKind(0).Descriptor().Values(), map[string]int32{
		"PROTOCOL_KIND_UNSPECIFIED": 0,
		"PROTOCOL_KIND_SIGNAL":      1,
		"PROTOCOL_KIND_MLS":         2,
	})
	assertEnumValues(t, SecurityState(0).Descriptor().Values(), map[string]int32{
		"SECURITY_STATE_UNSPECIFIED":      0,
		"SECURITY_STATE_LEGACY":           1,
		"SECURITY_STATE_UPGRADE_PENDING":  2,
		"SECURITY_STATE_KEY_NEGOTIATING":  3,
		"SECURITY_STATE_E2EE_ACTIVE":      4,
		"SECURITY_STATE_E2EE_REQUIRED":    5,
		"SECURITY_STATE_SECURITY_BLOCKED": 6,
	})
	assertEnumValues(t, MLSMessageKind(0).Descriptor().Values(), map[string]int32{
		"MLS_MESSAGE_KIND_UNSPECIFIED": 0,
		"MLS_MESSAGE_KIND_APPLICATION": 1,
		"MLS_MESSAGE_KIND_PROPOSAL":    2,
		"MLS_MESSAGE_KIND_COMMIT":      3,
		"MLS_MESSAGE_KIND_WELCOME":     4,
	})
	assertEnumValues(t, SecurityEventKind(0).Descriptor().Values(), map[string]int32{
		"SECURITY_EVENT_KIND_UNSPECIFIED":           0,
		"SECURITY_EVENT_KIND_IDENTITY_CHANGED":      1,
		"SECURITY_EVENT_KIND_DEVICE_AUTHORIZED":     2,
		"SECURITY_EVENT_KIND_DEVICE_REVOKED":        3,
		"SECURITY_EVENT_KIND_DECRYPT_FAILED":        4,
		"SECURITY_EVENT_KIND_KEY_PACKAGE_EXHAUSTED": 5,
		"SECURITY_EVENT_KIND_EPOCH_GAP":             6,
		"SECURITY_EVENT_KIND_SECURITY_BLOCKED":      7,
		"SECURITY_EVENT_KIND_PROTOCOL_UNSUPPORTED":  8,
		"SECURITY_EVENT_KIND_LIBRARY_UNAVAILABLE":   9,
	})
}
