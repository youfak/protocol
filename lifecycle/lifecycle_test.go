package lifecycle

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func appendUnknownField(b []byte, fieldNum uint64, payload []byte) []byte {
	out := protowire.AppendVarint(b, fieldNum<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	return append(out, payload...)
}

func TestConversationLifecyclePolicyRoundTrip(t *testing.T) {
	want := &ConversationLifecyclePolicy{
		ConversationID:   "sg_1",
		OwnerUserID:      "user-1",
		TtlSeconds:       86400,
		Basis:            ExpirationBasis_EXPIRATION_BASIS_AFTER_SEND,
		PolicyVersion:    3,
		EffectiveFromSeq: 120,
		UpdatedAt:        1710774468519,
		IsGroup:          true,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ConversationLifecyclePolicy
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the policy:\nwant %v\n got %v", want, &got)
	}
}

func TestPolicyPreservesUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&ConversationLifecyclePolicy{ConversationID: "sg_1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	raw = appendUnknownField(raw, 999, payload)

	var got ConversationLifecyclePolicy
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped")
	}
}

func TestTombstoneCarriesNoBody(t *testing.T) {
	// A tombstone must never contain the original body or an attachment secret.
	// The field set is checked here so that adding one later fails loudly.
	want := &MessageTombstone{
		ConversationID: "sg_1",
		Seq:            42,
		ServerMsgID:    "server-msg-1",
		Scope:          DeleteScope_DELETE_SCOPE_FOR_EVERYONE,
		VisibleTo:      []string{"user-1", "user-2"},
		Reason:         DeleteReason_DELETE_REASON_USER_DELETED,
		DeleteVersion:  7,
		DeletedAt:      1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got MessageTombstone
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the tombstone:\nwant %v\n got %v", want, &got)
	}

	fields := got.ProtoReflect().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		switch name {
		case "conversationID", "seq", "serverMsgID", "scope", "visibleTo",
			"reason", "deleteVersion", "deletedAt":
		default:
			t.Fatalf("tombstone gained an unexpected field %q; it must never carry a body or an attachment secret", name)
		}
	}
}

func TestDeleteScopesAreDistinct(t *testing.T) {
	// FOR_ME must never collapse into FOR_EVERYONE: collapsing them would delete
	// the other party's copy.
	if DeleteScope_DELETE_SCOPE_FOR_ME == DeleteScope_DELETE_SCOPE_FOR_EVERYONE {
		t.Fatal("the two delete scopes must be different values")
	}
}

func TestDeleteMessagesReportsPartialFailure(t *testing.T) {
	want := &DeleteMessagesResp{
		DeleteVersion: 9,
		DeletedSeqs:   []int64{1, 2},
		FailedSeqs:    []int64{3},
		Partial:       true,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got DeleteMessagesResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the response:\nwant %v\n got %v", want, &got)
	}
	if !got.Partial {
		t.Fatal("a partial result must never be reported as a full success")
	}
}

func TestLifecycleSyncCursorRoundTrip(t *testing.T) {
	want := &LifecycleSyncCursor{
		UserID:            "user-1",
		DeviceID:          "device-1",
		DeleteVersion:     11,
		PolicyVersion:     4,
		SyncedAt:          1710774468519,
		NeedsFullSnapshot: true,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got LifecycleSyncCursor
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the cursor:\nwant %v\n got %v", want, &got)
	}
}

func TestExpirationToleratesUnknownEnumValue(t *testing.T) {
	const future = ExpirationBasis(4242)
	want := &MessageExpiration{ConversationID: "sg_1", Seq: 1, Basis: future}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got MessageExpiration
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.Basis != future {
		t.Fatalf("unknown enum value not preserved: got %d, want %d", got.Basis, future)
	}
}
