package e2ee

import (
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The tests in this file look the Signal message kind up by name in the
// descriptor instead of naming the generated symbols, so that a build without
// the field reports a failing assertion rather than a compile error.
//
// ADR 0034 section 11.1 (DEC-96) approves B7: DeviceCiphertext carries the
// Signal message kind of one device explicitly. The kind must come from what
// the Signal library actually produced; a receiver must reject an unknown or
// missing kind and must never try both kinds.

// signalKindField returns the kind field of DeviceCiphertext, or nil.
func signalKindField() protoreflect.FieldDescriptor {
	return (&DeviceCiphertext{}).ProtoReflect().Descriptor().Fields().ByName("kind")
}

// signalKindEnum returns the SignalMessageKind enum of this module, or nil.
func signalKindEnum() protoreflect.EnumDescriptor {
	return (&DeviceCiphertext{}).ProtoReflect().Descriptor().ParentFile().Enums().ByName("SignalMessageKind")
}

func requireSignalKindField(t *testing.T) protoreflect.FieldDescriptor {
	t.Helper()
	fd := signalKindField()
	if fd == nil {
		t.Fatal("DeviceCiphertext must carry the per-device Signal message kind (ADR 0034 B7)")
	}
	return fd
}

func TestSignalMessageKindEnumValuesAreStable(t *testing.T) {
	enum := signalKindEnum()
	if enum == nil {
		t.Fatal("the e2ee module must declare the SignalMessageKind enum")
	}
	assertEnumValues(t, enum.Values(), map[string]int32{
		"SIGNAL_MESSAGE_KIND_UNSPECIFIED": 0,
		"SIGNAL_MESSAGE_KIND_PREKEY":      1,
		"SIGNAL_MESSAGE_KIND_WHISPER":     2,
	})
}

func TestDeviceCiphertextKindIsANewNumberedEnumField(t *testing.T) {
	fd := requireSignalKindField(t)
	if fd.Number() != 5 {
		t.Fatalf("kind is field %d, want 5: fields 1-4 must never move", fd.Number())
	}
	if fd.Kind() != protoreflect.EnumKind {
		t.Fatalf("kind is %s, want an enum: it must never carry opaque bytes or free text", fd.Kind())
	}
	if got := string(fd.Enum().FullName()); got != "openim.e2ee.SignalMessageKind" {
		t.Fatalf("kind uses enum %q, want openim.e2ee.SignalMessageKind", got)
	}
}

func TestAMissingKindIsUnspecified(t *testing.T) {
	fd := requireSignalKindField(t)
	var msg DeviceCiphertext
	if got := msg.ProtoReflect().Get(fd).Enum(); got != 0 {
		t.Fatalf("an absent kind reads as %d, want 0 (UNSPECIFIED): a missing kind must never look like a usable one", got)
	}
}

func TestSignalEnvelopeCarriesADifferentKindPerDevice(t *testing.T) {
	fd := requireSignalKindField(t)
	first := &DeviceCiphertext{TargetDeviceID: "device-2", Ciphertext: []byte{9, 9, 9}, KeyID: "prekey-7"}
	first.ProtoReflect().Set(fd, protoreflect.ValueOfEnum(1))
	second := &DeviceCiphertext{TargetDeviceID: "device-3", Ciphertext: []byte{8, 8}}
	second.ProtoReflect().Set(fd, protoreflect.ValueOfEnum(2))

	raw, err := proto.Marshal(&EncryptedEnvelope{
		EnvelopeVersion:   1,
		Protocol:          ProtocolKind_PROTOCOL_KIND_SIGNAL,
		DeviceCiphertexts: []*DeviceCiphertext{first, second},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got EncryptedEnvelope
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.DeviceCiphertexts) != 2 {
		t.Fatalf("device ciphertexts = %d, want 2", len(got.DeviceCiphertexts))
	}
	if k := got.DeviceCiphertexts[0].ProtoReflect().Get(fd).Enum(); k != 1 {
		t.Fatalf("first device kind = %d, want 1 (PREKEY)", k)
	}
	if k := got.DeviceCiphertexts[1].ProtoReflect().Get(fd).Enum(); k != 2 {
		t.Fatalf("second device kind = %d, want 2 (WHISPER)", k)
	}
}

func TestDeviceCiphertextPreservesAnUnknownKind(t *testing.T) {
	fd := requireSignalKindField(t)
	const futureKind = protoreflect.EnumNumber(4242)

	msg := &DeviceCiphertext{TargetDeviceID: "device-2", Ciphertext: []byte{7}}
	msg.ProtoReflect().Set(fd, protoreflect.ValueOfEnum(futureKind))
	raw, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	var got DeviceCiphertext
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if k := got.ProtoReflect().Get(fd).Enum(); k != futureKind {
		t.Fatalf("an unknown kind was not preserved: got %d, want %d; an older build must not silently drop it", k, futureKind)
	}
}

func TestDeviceCiphertextCarriesNoKeyMaterialField(t *testing.T) {
	fields := (&DeviceCiphertext{}).ProtoReflect().Descriptor().Fields()
	allowed := map[string]bool{
		"targetDeviceID": true, "ciphertext": true, "keyID": true,
		"nonce": true, "kind": true,
	}
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		if !allowed[name] {
			t.Fatalf("DeviceCiphertext gained an unexpected field %q; key material and secrets must stay inside the encrypted body", name)
		}
	}
}
