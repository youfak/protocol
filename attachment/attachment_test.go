package attachment

import (
	"bytes"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// allowedFields is the complete, reviewed field set of this module.
//
// AGENTS.md section 16 requires the attachment key, the original file name, the
// original MIME type, the plaintext hash and every media property to stay
// inside the end-to-end encrypted body. The guard below therefore fails on any
// new field and on any new message, so that adding one is a deliberate,
// reviewed change rather than an accident.
var allowedFields = map[string][]string{
	"AttachmentDescriptor":              {"objectID", "containerVersion", "ciphertextLength", "chunkSize", "role", "derivedFromObjectID", "storageExpiresAt", "attachmentDestroyAt", "remoteAvailability"},
	"AttachmentKeyValues":               {"key", "values"},
	"AttachmentSignPart":                {"partNumber", "url", "query", "header"},
	"AttachmentAuthSignParts":           {"url", "query", "header", "parts"},
	"InitiateE2EEUploadReq":             {"objectID", "containerVersion", "ciphertextLength", "chunkSize", "partSize", "maxParts", "ciphertextChecksum", "checksumAlgorithm", "operationID", "storagePolicy", "requestedStorageTTLSeconds"},
	"InitiateE2EEUploadResp":            {"objectID", "uploadID", "partSize", "sign", "expireTime", "storageExpiresAt"},
	"SignE2EEUploadPartsReq":            {"uploadID", "partNumbers", "operationID"},
	"SignE2EEUploadPartsResp":           {"url", "query", "header", "parts", "expireTime"},
	"CompleteE2EEUploadReq":             {"uploadID", "parts", "ciphertextChecksum", "operationID"},
	"CompleteE2EEUploadResp":            {"objectID", "ciphertextLength", "completedAt", "unreferencedExpiresAt", "storageExpiresAt"},
	"AbortE2EEUploadReq":                {"uploadID", "operationID"},
	"AbortE2EEUploadResp":               {},
	"GetE2EEAttachmentURLReq":           {"objectID", "operationID"},
	"GetE2EEAttachmentURLResp":          {"objectID", "url", "expireTime", "ciphertextLength"},
	"AttachmentLifecycleEvent":          {"objectID", "kind", "occurredAt", "lifecycleVersion", "conversationID", "seq", "referenceID", "attachmentID", "clientMsgID", "storageExpiresAt", "destroyVersion", "reason", "requestID"},
	"ListAttachmentLifecycleEventsReq":  {"sinceVersion", "limit", "operationID"},
	"ListAttachmentLifecycleEventsResp": {"events", "currentVersion", "hasMore", "needsFullSnapshot"},
}

// stableFieldNumbers pins the wire numbers of the messages a released build
// may already have written. A field number must never be reassigned.
var stableFieldNumbers = map[string]map[string]int32{
	"AttachmentDescriptor": {
		"objectID":            1,
		"containerVersion":    2,
		"ciphertextLength":    3,
		"chunkSize":           4,
		"role":                5,
		"derivedFromObjectID": 6,
		"storageExpiresAt":    7,
		"attachmentDestroyAt": 8,
		"remoteAvailability":  9,
	},
	"InitiateE2EEUploadReq": {
		"objectID":                   1,
		"containerVersion":           2,
		"ciphertextLength":           3,
		"chunkSize":                  4,
		"partSize":                   5,
		"maxParts":                   6,
		"ciphertextChecksum":         7,
		"checksumAlgorithm":          8,
		"operationID":                9,
		"storagePolicy":              10,
		"requestedStorageTTLSeconds": 11,
	},
	"CompleteE2EEUploadReq": {
		"uploadID":           1,
		"parts":              2,
		"ciphertextChecksum": 3,
		"operationID":        4,
	},
	"GetE2EEAttachmentURLReq": {
		"objectID":    1,
		"operationID": 2,
	},
	"GetE2EEAttachmentURLResp": {
		"objectID":         1,
		"url":              2,
		"expireTime":       3,
		"ciphertextLength": 4,
	},
	// ADR 0014 requires the reference identifier to be pinned by the field
	// number guard as well, not only by the field name guard.
	"AttachmentLifecycleEvent": {
		"objectID":         1,
		"kind":             2,
		"occurredAt":       3,
		"lifecycleVersion": 4,
		"conversationID":   5,
		"seq":              6,
		"referenceID":      7,
		"attachmentID":     8,
		"clientMsgID":      9,
		"storageExpiresAt": 10,
		"destroyVersion":   11,
		"reason":           12,
		"requestID":        13,
	},
}

func TestModuleCarriesOnlyReviewedFields(t *testing.T) {
	messages := File_attachment_attachment_proto.Messages()
	seen := make(map[string]bool, messages.Len())
	for i := 0; i < messages.Len(); i++ {
		message := messages.Get(i)
		name := string(message.Name())
		want, ok := allowedFields[name]
		if !ok {
			t.Fatalf("message %q is new; review it against AGENTS.md section 16 and add it to allowedFields before it can ship", name)
		}
		seen[name] = true

		got := make(map[string]bool, message.Fields().Len())
		for j := 0; j < message.Fields().Len(); j++ {
			got[string(message.Fields().Get(j).Name())] = true
		}
		for _, field := range want {
			if !got[field] {
				t.Errorf("message %q lost field %q", name, field)
			}
			delete(got, field)
		}
		for field := range got {
			t.Errorf("message %q gained field %q; an attachment key, an original file name, an original MIME type, a plaintext hash and every media property must stay inside the encrypted body", name, field)
		}
	}
	for name := range allowedFields {
		if !seen[name] {
			t.Errorf("message %q disappeared from the module", name)
		}
	}
}

func TestFieldNumbersAreStable(t *testing.T) {
	for messageName, fields := range stableFieldNumbers {
		message := File_attachment_attachment_proto.Messages().ByName(protoreflect.Name(messageName))
		if message == nil {
			t.Fatalf("message %q is missing", messageName)
		}
		for fieldName, want := range fields {
			field := message.Fields().ByName(protoreflect.Name(fieldName))
			if field == nil {
				t.Fatalf("%s.%s is missing", messageName, fieldName)
			}
			if got := int32(field.Number()); got != want {
				t.Errorf("%s.%s has field number %d, want %d; a field number must never be reassigned", messageName, fieldName, got, want)
			}
		}
	}
}

func TestDescriptorRoundTrip(t *testing.T) {
	want := &AttachmentDescriptor{
		ObjectID:            "obj-3f9a1c7e5b2d4068",
		ContainerVersion:    AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1,
		CiphertextLength:    214,
		ChunkSize:           65536,
		Role:                AttachmentRole_ATTACHMENT_ROLE_ORIGINAL,
		DerivedFromObjectID: "",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got AttachmentDescriptor
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the descriptor:\nwant %v\n got %v", want, &got)
	}
}

func TestDerivedObjectReferencesItsOriginal(t *testing.T) {
	thumbnail := &AttachmentDescriptor{
		ObjectID:            "obj-thumb",
		ContainerVersion:    AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1,
		CiphertextLength:    1024,
		ChunkSize:           65536,
		Role:                AttachmentRole_ATTACHMENT_ROLE_THUMBNAIL,
		DerivedFromObjectID: "obj-original",
	}
	raw, err := proto.Marshal(thumbnail)
	if err != nil {
		t.Fatal(err)
	}
	var got AttachmentDescriptor
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.DerivedFromObjectID != "obj-original" {
		t.Fatalf("derived object lost its original: %q", got.DerivedFromObjectID)
	}
}

func TestDescriptorPreservesUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&AttachmentDescriptor{ObjectID: "obj-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	out := protowire.AppendVarint(nil, 999<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	out = append(out, payload...)
	raw = append(raw, out...)

	var got AttachmentDescriptor
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ObjectID != "obj-1" {
		t.Fatalf("known field lost: %q", got.ObjectID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}

func TestDescriptorToleratesUnknownEnumValues(t *testing.T) {
	const futureVersion = AttachmentContainerVersion(4242)
	const futureRole = AttachmentRole(4242)
	want := &AttachmentDescriptor{
		ObjectID:         "obj-1",
		ContainerVersion: futureVersion,
		Role:             futureRole,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got AttachmentDescriptor
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ContainerVersion != futureVersion {
		t.Fatalf("unknown container version not preserved: got %d, want %d", got.ContainerVersion, futureVersion)
	}
	if got.Role != futureRole {
		t.Fatalf("unknown role not preserved: got %d, want %d", got.Role, futureRole)
	}
}

func TestContainerVersionsAndRolesAreDistinct(t *testing.T) {
	if AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_UNSPECIFIED == AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1 {
		t.Fatal("an unspecified container version must not collapse into a real one")
	}
	roles := []AttachmentRole{
		AttachmentRole_ATTACHMENT_ROLE_ORIGINAL,
		AttachmentRole_ATTACHMENT_ROLE_THUMBNAIL,
		AttachmentRole_ATTACHMENT_ROLE_COVER,
		AttachmentRole_ATTACHMENT_ROLE_WAVEFORM,
	}
	seen := make(map[AttachmentRole]bool, len(roles))
	for _, role := range roles {
		if seen[role] {
			t.Fatalf("role %d is duplicated; garbage collection could not tell the objects apart", role)
		}
		seen[role] = true
	}
}

// The three lifetimes must stay separate: the server storage lifetime and the
// all-device destruction deadline live here, while the message lifetime lives in
// the lifecycle module and the local retention policy never leaves the client.
func TestDescriptorKeepsTheThreeLifetimesApart(t *testing.T) {
	fields := (&AttachmentDescriptor{}).ProtoReflect().Descriptor().Fields()
	for _, name := range []string{"storageExpiresAt", "attachmentDestroyAt", "remoteAvailability"} {
		if fields.ByName(protoreflect.Name(name)) == nil {
			t.Fatalf("AttachmentDescriptor must carry %q", name)
		}
	}
	for _, name := range []string{
		"messageExpiresAt",
		"expiresAt",
		"localRetentionPolicy",
		"localAvailability",
		"localRetention",
	} {
		if fields.ByName(protoreflect.Name(name)) != nil {
			t.Fatalf("AttachmentDescriptor must not carry %q: the message lifetime belongs to the lifecycle module and the local retention policy must never reach the server", name)
		}
	}
}

func TestStorageExpiryAndDestructionAreDistinctStates(t *testing.T) {
	// A remote expiry must never read as an all-device destruction: after a
	// storage expiry a downloaded local copy stays usable, while a destruction
	// must remove it.
	if AttachmentRemoteAvailability_ATTACHMENT_REMOTE_AVAILABILITY_EXPIRED == AttachmentRemoteAvailability_ATTACHMENT_REMOTE_AVAILABILITY_DESTROYED {
		t.Fatal("a storage expiry must not collapse into an all-device destruction")
	}
	if AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_STORAGE_EXPIRED == AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DESTROY_REQUESTED {
		t.Fatal("a storage expiry event must not collapse into a destruction event")
	}
}

func TestUploadRequestRoundTrip(t *testing.T) {
	want := &InitiateE2EEUploadReq{
		ObjectID:           "obj-1",
		ContainerVersion:   AttachmentContainerVersion_ATTACHMENT_CONTAINER_VERSION_E2AT_V1,
		CiphertextLength:   214,
		ChunkSize:          65536,
		PartSize:           5 * 1024 * 1024,
		MaxParts:           32,
		CiphertextChecksum: []byte{1, 2, 3, 4},
		ChecksumAlgorithm:  "sha256",
		OperationID:        "op-1",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got InitiateE2EEUploadReq
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the request:\nwant %v\n got %v", want, &got)
	}
}

func TestServiceExposesTheReviewedRPCs(t *testing.T) {
	services := File_attachment_attachment_proto.Services()
	if services.Len() != 1 {
		t.Fatalf("the module declares %d services, want exactly 1", services.Len())
	}
	service := services.Get(0)
	if string(service.Name()) != "AttachmentService" {
		t.Fatalf("service is %q, want AttachmentService", service.Name())
	}
	want := []string{
		"InitiateE2EEUpload",
		"SignE2EEUploadParts",
		"CompleteE2EEUpload",
		"AbortE2EEUpload",
		"GetE2EEAttachmentURL",
		"ListAttachmentLifecycleEvents",
	}
	methods := service.Methods()
	if methods.Len() != len(want) {
		t.Fatalf("the service declares %d methods, want %d", methods.Len(), len(want))
	}
	for _, name := range want {
		if methods.ByName(protoreflect.Name(name)) == nil {
			t.Errorf("the service lost the %q method", name)
		}
	}
}

// The object level kinds existed before reference level events were added.
// Their numbers are frozen: renumbering one would silently change the meaning
// of an event a released build already wrote (AGENTS.md section 109).
func TestObjectLevelKindsKeepTheirNumbers(t *testing.T) {
	want := map[AttachmentLifecycleEventKind]int32{
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_UNSPECIFIED:       0,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_BOUND:             1,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_STORAGE_EXPIRED:   2,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DESTROY_REQUESTED: 3,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DELETED:           4,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DELETE_FAILED:     5,
	}
	for kind, number := range want {
		if got := int32(kind); got != number {
			t.Errorf("object level kind %v has number %d, want %d; an enum number must never be reassigned", kind, got, number)
		}
	}
}

// A reference level kind must never collide with an object level kind or with
// another reference level kind: DESTROY_REQUESTED, DELETED and
// REFERENCE_DESTROYED are three different facts.
func TestReferenceLevelKindsDoNotCollide(t *testing.T) {
	kinds := []AttachmentLifecycleEventKind{
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_BOUND,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_STORAGE_EXPIRED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DESTROY_REQUESTED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DELETED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_DELETE_FAILED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_ACCESS_REVOKED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_REFERENCE_DESTROYED,
		AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_RESEND_REQUESTED,
	}
	seen := make(map[AttachmentLifecycleEventKind]bool, len(kinds))
	for _, kind := range kinds {
		if seen[kind] {
			t.Fatalf("kind %d is duplicated", kind)
		}
		seen[kind] = true
	}
	if int32(AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_ACCESS_REVOKED) != 6 {
		t.Error("ACCESS_REVOKED must stay on number 6")
	}
	if int32(AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_REFERENCE_DESTROYED) != 7 {
		t.Error("REFERENCE_DESTROYED must stay on number 7")
	}
	if int32(AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_RESEND_REQUESTED) != 8 {
		t.Error("RESEND_REQUESTED must stay on number 8")
	}
}

// AGENTS.md section 84 forbids using 0 or an empty string for an unknown
// value, so every reference level field must carry explicit presence.
func TestReferenceFieldsHaveExplicitPresence(t *testing.T) {
	fields := (&AttachmentLifecycleEvent{}).ProtoReflect().Descriptor().Fields()
	for _, name := range []string{
		"referenceID",
		"attachmentID",
		"clientMsgID",
		"storageExpiresAt",
		"destroyVersion",
		"reason",
		"requestID",
	} {
		field := fields.ByName(protoreflect.Name(name))
		if field == nil {
			t.Fatalf("AttachmentLifecycleEvent lost %q", name)
		}
		if !field.HasPresence() {
			t.Errorf("%q must have explicit presence: a zero or an empty string must never stand for unknown", name)
		}
	}
}

func TestAbsentReferenceFieldIsNotZero(t *testing.T) {
	var event AttachmentLifecycleEvent
	field := event.ProtoReflect().Descriptor().Fields().ByName("destroyVersion")
	if event.ProtoReflect().Has(field) {
		t.Fatal("an unset optional field must be absent, not zero")
	}
	if event.DestroyVersion != nil {
		t.Fatal("an unset optional field must not materialize as a zero value")
	}

	event.DestroyVersion = proto.Uint64(0)
	if !event.ProtoReflect().Has(field) {
		t.Fatal("an explicitly set zero must stay distinguishable from an absent value")
	}
}

func TestLifecycleEventReferenceRoundTrip(t *testing.T) {
	want := &AttachmentLifecycleEvent{
		ObjectID:         "obj-1",
		Kind:             AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_ACCESS_REVOKED,
		OccurredAt:       1735000000000,
		LifecycleVersion: 12,
		ConversationID:   "conv-1",
		Seq:              7,
		ReferenceID:      proto.String("ref-9f3c2a7d51b84e60a1c2d3e4f5061728"),
		AttachmentID:     proto.String("att-1"),
		ClientMsgID:      proto.String("cm-1"),
		StorageExpiresAt: proto.Uint64(1735000600000),
		DestroyVersion:   proto.Uint64(3),
		Reason:           proto.String("storage_expiry"),
		RequestID:        proto.String("req-1"),
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got AttachmentLifecycleEvent
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the event:\nwant %v\n got %v", want, &got)
	}
}

// An older build must still parse an event a newer build wrote, and must keep
// the reference level fields it does not understand instead of dropping them.
func TestLifecycleEventPreservesUnknownReferenceFields(t *testing.T) {
	raw, err := proto.Marshal(&AttachmentLifecycleEvent{
		ObjectID:    "obj-1",
		Kind:        AttachmentLifecycleEventKind_ATTACHMENT_LIFECYCLE_EVENT_KIND_REFERENCE_DESTROYED,
		ReferenceID: proto.String("ref-1"),
	})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	out := protowire.AppendVarint(nil, 999<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	out = append(out, payload...)
	raw = append(raw, out...)

	var got AttachmentLifecycleEvent
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ReferenceID == nil || *got.ReferenceID != "ref-1" {
		t.Fatalf("known field lost: %v", got.ReferenceID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}

// The event must stay free of everything AGENTS.md section 16 keeps inside the
// encrypted body, now that reference level fields were added.
func TestLifecycleEventCarriesNoAttachmentSecret(t *testing.T) {
	forbidden := []string{
		"key", "secret", "filename", "mime", "hash", "plaintext",
		"content", "body", "text", "url",
	}
	fields := (&AttachmentLifecycleEvent{}).ProtoReflect().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		name := strings.ToLower(string(fields.Get(i).Name()))
		for _, bad := range forbidden {
			if strings.Contains(name, bad) {
				t.Errorf("field %q looks like %q; an attachment key, an original file name, an original MIME type, a plaintext hash and every media property must stay inside the encrypted body", name, bad)
			}
		}
	}
}

// The event contract types storageExpiresAt and destroyVersion as unsigned 64
// bit integers (AGENTS.md section 84), so the protocol must not narrow them.
func TestReferenceVersionsAreUnsigned(t *testing.T) {
	fields := (&AttachmentLifecycleEvent{}).ProtoReflect().Descriptor().Fields()
	for _, name := range []string{"storageExpiresAt", "destroyVersion"} {
		field := fields.ByName(protoreflect.Name(name))
		if field == nil {
			t.Fatalf("AttachmentLifecycleEvent lost %q", name)
		}
		if field.Kind() != protoreflect.Uint64Kind {
			t.Errorf("%q is %v, want uint64: the event contract types it as an unsigned 64 bit integer", name, field.Kind())
		}
	}
}
