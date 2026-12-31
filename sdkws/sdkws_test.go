package sdkws

import (
	"testing"

	"github.com/openimsdk/protocol/attachment"
	"github.com/openimsdk/protocol/e2ee"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The attachment references of a message are the only E2EE field this module
// carries, and they must stay outside `content`, which holds the encrypted
// body (AGENTS.md section 16, ADR 0009).

func TestMsgDataCarriesAttachmentDescriptors(t *testing.T) {
	want := &MsgData{
		SendID:      "user-1",
		RecvID:      "user-2",
		ClientMsgID: "client-1",
		ContentType: 1,
		Content:     []byte("envelope ciphertext"),
		Attachments: []*attachment.AttachmentDescriptor{
			{
				ObjectID:         "obj-1",
				ContainerVersion: attachment.AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1,
				CiphertextLength: 214,
				ChunkSize:        65536,
				Role:             attachment.AttachmentRole_ATTACHMENT_ROLE_ORIGINAL,
			},
			{
				ObjectID:            "obj-2",
				ContainerVersion:    attachment.AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1,
				CiphertextLength:    1024,
				ChunkSize:           65536,
				Role:                attachment.AttachmentRole_ATTACHMENT_ROLE_THUMBNAIL,
				DerivedFromObjectID: "obj-1",
			},
		},
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got MsgData
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the message:\nwant %v\n got %v", want, &got)
	}
	if len(got.Attachments) != 2 {
		t.Fatalf("attachments = %d, want 2", len(got.Attachments))
	}
}

func TestMsgDataWithoutAttachmentsStaysEmpty(t *testing.T) {
	// A message with no attachment must not gain an empty descriptor entry, and
	// an older build must read it as a message without attachments.
	raw, err := proto.Marshal(&MsgData{SendID: "user-1", Content: []byte("body")})
	if err != nil {
		t.Fatal(err)
	}
	var got MsgData
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Attachments) != 0 {
		t.Fatalf("attachments = %d, want 0", len(got.Attachments))
	}
}

func TestMsgDataAttachmentFieldNumberIsStable(t *testing.T) {
	field := (&MsgData{}).ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name("attachments"))
	if field == nil {
		t.Fatal("MsgData lost the attachments field")
	}
	if got := int32(field.Number()); got != 24 {
		t.Fatalf("attachments has field number %d, want 24; a field number must never be reassigned", got)
	}
	if !field.IsList() {
		t.Fatal("attachments must stay a repeated field")
	}
}

func TestMsgDataAcceptedTimeFieldNumberIsStable(t *testing.T) {
	fields := (&MsgData{}).ProtoReflect().Descriptor().Fields()
	field := fields.ByName(protoreflect.Name("acceptedTime"))
	if field == nil {
		t.Fatal("MsgData lost the acceptedTime field")
	}
	if got := int32(field.Number()); got != 25 {
		t.Fatalf("acceptedTime has field number %d, want 25; a field number must never be reassigned", got)
	}
	if got := field.Kind(); got != protoreflect.Int64Kind {
		t.Fatalf("acceptedTime has kind %s, want int64", got)
	}
	if field.IsList() || field.IsMap() || field.Cardinality() != protoreflect.Optional {
		t.Fatal("acceptedTime must stay a singular scalar field")
	}
	if f13 := fields.ByNumber(13); f13 != nil {
		t.Fatalf("MsgData field 13 is the pre-existing upstream gap and must stay unused, found %q", f13.Name())
	}
}

func TestMsgDataExternalReferenceIDFieldNumberIsStable(t *testing.T) {
	field := (&MsgData{}).ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name("externalReferenceID"))
	if field == nil {
		t.Fatal("MsgData lost the externalReferenceID field")
	}
	if got := int32(field.Number()); got != 26 {
		t.Fatalf("externalReferenceID has field number %d, want 26; a field number must never be reassigned", got)
	}
	if got := field.Kind(); got != protoreflect.StringKind {
		t.Fatalf("externalReferenceID has kind %s, want string", got)
	}
	if field.IsList() || field.IsMap() || field.Cardinality() != protoreflect.Optional {
		t.Fatal("externalReferenceID must stay a singular scalar field")
	}
}

func TestMsgDataE2EEEnvelopeFieldNumberIsStable(t *testing.T) {
	field := (&MsgData{}).ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name("e2eeEnvelope"))
	if field == nil {
		t.Fatal("MsgData lost the e2eeEnvelope field")
	}
	if got := int32(field.Number()); got != 27 {
		t.Fatalf("e2eeEnvelope has field number %d, want 27; a field number must never be reassigned", got)
	}
	if got := field.Kind(); got != protoreflect.MessageKind {
		t.Fatalf("e2eeEnvelope has kind %s, want message", got)
	}
	if field.Message() == nil || field.Message().FullName() != protoreflect.FullName("openim.e2ee.EncryptedEnvelope") {
		t.Fatalf("e2eeEnvelope must carry openim.e2ee.EncryptedEnvelope, got %v", field.Message())
	}
	if field.IsList() || field.IsMap() || field.Cardinality() != protoreflect.Optional {
		t.Fatal("e2eeEnvelope must stay a singular message field")
	}
}

func TestMsgDataE2EEEnvelopeRoundTrip(t *testing.T) {
	want := &MsgData{
		SendID:      "user-1",
		RecvID:      "user-2",
		ClientMsgID: "client-1",
		E2EeEnvelope: &e2ee.EncryptedEnvelope{
			EnvelopeVersion: 1,
			Protocol:        e2ee.ProtocolKind_PROTOCOL_KIND_SIGNAL,
			CipherSuite:     "signal-v4",
			ConversationID:  "si_1_2",
			SenderCounter:   1,
			SentAt:          1710774468519,
		},
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got MsgData
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the message:\nwant %v\n got %v", want, &got)
	}
}
