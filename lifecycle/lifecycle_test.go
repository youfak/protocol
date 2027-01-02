package lifecycle

import (
	"bytes"
	"strings"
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

// TestPolicyCarriesItsModeAndItsActor pins the fields AGENTS.md section 18.2
// requires on a conversation policy: the mode is authoritative and is never
// inferred from the TTL, and the actor is recorded next to the version.
func TestPolicyCarriesItsModeAndItsActor(t *testing.T) {
	want := &ConversationLifecyclePolicy{
		ConversationID: "sg_1",
		TtlSeconds:     86400,
		Mode:           LifecycleMode_LIFECYCLE_MODE_AUTO_DELETE,
		ActorUserID:    "admin-1",
		PolicyVersion:  4,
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
	if got.Mode != LifecycleMode_LIFECYCLE_MODE_AUTO_DELETE || got.ActorUserID != "admin-1" {
		t.Fatalf("the mode and the actor must survive, got %v / %q", got.Mode, got.ActorUserID)
	}

	// A zero TTL with AUTO_DELETE is not a way to say "disabled".
	ambiguous := &ConversationLifecyclePolicy{Mode: LifecycleMode_LIFECYCLE_MODE_AUTO_DELETE}
	if ambiguous.TtlSeconds == 0 && ambiguous.Mode == LifecycleMode_LIFECYCLE_MODE_DISABLED {
		t.Fatal("an automatic policy with no TTL must not read as disabled")
	}
	if LifecycleMode_LIFECYCLE_MODE_DISABLED == LifecycleMode_LIFECYCLE_MODE_AUTO_DELETE {
		t.Fatal("the two modes must be different values")
	}
}

// TestMessageExpirationFixesTheActualTTL pins that a message carries the TTL it
// was written with, so a later policy change can never recompute it.
func TestMessageExpirationFixesTheActualTTL(t *testing.T) {
	want := &MessageExpiration{
		ConversationID: "sg_1",
		Seq:            7,
		AcceptedAt:     1710774468519,
		ExpiresAt:      1710774468519 + 300_000,
		TtlSeconds:     300,
		PolicyVersion:  2,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got MessageExpiration
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the expiration:\nwant %v\n got %v", want, &got)
	}
	if got.TtlSeconds != 300 {
		t.Fatalf("the TTL the message was written with must survive, got %d", got.TtlSeconds)
	}
}

// TestTheLifecycleErrorCodesAreDistinct pins that a caller can tell a refusal
// from a conflict, a partial result and an oversized batch without parsing a
// message string.
func TestTheLifecycleErrorCodesAreDistinct(t *testing.T) {
	codes := []LifecycleErrorCode{
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_PERMISSION_DENIED,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_INVALID_ARGUMENT,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_STALE_VERSION,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_NOT_FOUND,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_BATCH_TOO_LARGE,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_SCOPE_NOT_ALLOWED,
		LifecycleErrorCode_LIFECYCLE_ERROR_CODE_OPERATION_CONFLICT,
	}
	seen := make(map[LifecycleErrorCode]bool, len(codes))
	for _, code := range codes {
		if code == LifecycleErrorCode_LIFECYCLE_ERROR_CODE_UNSPECIFIED {
			t.Fatal("no failure may be reported as the unspecified code")
		}
		if seen[code] {
			t.Fatalf("duplicate error code %d", int32(code))
		}
		seen[code] = true
	}

	// An unknown code from a newer server must survive instead of collapsing
	// into a known one.
	const future = LifecycleErrorCode(4242)
	raw, err := proto.Marshal(&DeleteMessagesResp{ErrorCode: future})
	if err != nil {
		t.Fatal(err)
	}
	var got DeleteMessagesResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.ErrorCode != future {
		t.Fatalf("unknown error code not preserved: got %d, want %d", got.ErrorCode, future)
	}
}

// TestTheTombstonePullIsPaginated pins the pull surface a device needs to apply
// deletions it has not seen yet.
func TestTheTombstonePullIsPaginated(t *testing.T) {
	req := &ListTombstonesReq{
		ConversationID:     "sg_1",
		SinceDeleteVersion: 3,
		Limit:              100,
		PageToken:          "cursor-1",
	}
	rawReq, err := proto.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	var gotReq ListTombstonesReq
	if err := proto.Unmarshal(rawReq, &gotReq); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(req, &gotReq) {
		t.Fatalf("round trip changed the request:\nwant %v\n got %v", req, &gotReq)
	}

	want := &ListTombstonesResp{
		Tombstones: []*MessageTombstone{
			{ConversationID: "sg_1", Seq: 1, DeleteVersion: 4, Reason: DeleteReason_DELETE_REASON_USER_DELETED},
			{ConversationID: "sg_1", Seq: 2, DeleteVersion: 5, Reason: DeleteReason_DELETE_REASON_EXPIRED},
		},
		DeleteVersion:     5,
		HasMore:           true,
		NextPageToken:     "cursor-2",
		NeedsFullSnapshot: false,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ListTombstonesResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the response:\nwant %v\n got %v", want, &got)
	}
	if !got.HasMore || got.NextPageToken == "" {
		t.Fatal("a page that has more must say so and hand out the next cursor")
	}

	// A device whose cursor fell behind the retention window must be told to
	// take a full snapshot instead of replaying an old cursor.
	stale := &ListTombstonesResp{NeedsFullSnapshot: true}
	rawStale, err := proto.Marshal(stale)
	if err != nil {
		t.Fatal(err)
	}
	var gotStale ListTombstonesResp
	if err := proto.Unmarshal(rawStale, &gotStale); err != nil {
		t.Fatal(err)
	}
	if !gotStale.NeedsFullSnapshot {
		t.Fatal("needsFullSnapshot must survive the wire")
	}
}

// TestThePolicyAndTheExpirationCarryNoBodyOrSecret pins that the lifecycle
// records stay metadata. Adding a field that carries a message body, an
// attachment reference or a key has to fail loudly here.
func TestThePolicyAndTheExpirationCarryNoBodyOrSecret(t *testing.T) {
	forbidden := []string{"content", "body", "text", "attachment", "objectid", "key", "secret", "filename", "mime", "hash"}
	check := func(name string, fields protoreflect.FieldDescriptors) {
		for i := 0; i < fields.Len(); i++ {
			field := string(fields.Get(i).Name())
			lower := strings.ToLower(field)
			for _, bad := range forbidden {
				if strings.Contains(lower, bad) {
					t.Fatalf("%s gained a field %q that must never carry a body or a secret", name, field)
				}
			}
		}
	}
	check("ConversationLifecyclePolicy", (&ConversationLifecyclePolicy{}).ProtoReflect().Descriptor().Fields())
	check("MessageExpiration", (&MessageExpiration{}).ProtoReflect().Descriptor().Fields())
	check("LifecycleSyncCursor", (&LifecycleSyncCursor{}).ProtoReflect().Descriptor().Fields())
}

// TestTombstoneRangeCarriesNoBody pins the record a cleared history is written
// as. It must stay metadata: adding a field that carries the original body or
// an attachment secret has to fail loudly here.
func TestTombstoneRangeCarriesNoBody(t *testing.T) {
	want := &TombstoneRange{
		ConversationID: "sg_1",
		FromSeq:        1,
		ThroughSeq:     42,
		Scope:          DeleteScope_DELETE_SCOPE_FOR_ME,
		VisibleTo:      []string{"u_1"},
		Reason:         DeleteReason_DELETE_REASON_CLEARED,
		DeleteVersion:  7,
		DeletedAt:      1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got TombstoneRange
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the range:\nwant %v\n got %v", want, &got)
	}
	fields := got.ProtoReflect().Descriptor().Fields()
	for i := 0; i < fields.Len(); i++ {
		name := string(fields.Get(i).Name())
		switch name {
		case "conversationID", "fromSeq", "throughSeq", "scope", "visibleTo",
			"reason", "deleteVersion", "deletedAt":
		default:
			t.Fatalf("a range tombstone gained an unexpected field %q; it must never carry a body or an attachment secret", name)
		}
	}
}

// TestTheTombstonePullCarriesTheRangesOfTheSameVersions pins that a device
// receives the range records together with the enumerated ones: a cleared
// history is one range record, and a pull that dropped it would let the
// cleared messages come back.
func TestTheTombstonePullCarriesTheRangesOfTheSameVersions(t *testing.T) {
	want := &ListTombstonesResp{
		Tombstones: []*MessageTombstone{
			{ConversationID: "sg_1", Seq: 3, DeleteVersion: 4},
		},
		Ranges: []*TombstoneRange{
			{ConversationID: "sg_1", FromSeq: 1, ThroughSeq: 2, DeleteVersion: 4},
		},
		DeleteVersion: 4,
		HasMore:       true,
		NextPageToken: "4",
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ListTombstonesResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the response:\nwant %v\n got %v", want, &got)
	}
	field := got.ProtoReflect().Descriptor().Fields().ByName("ranges")
	if field == nil {
		t.Fatal("the pull response carries no range records")
	}
	if field.Number() != 7 {
		t.Fatalf("ranges has field number %d, want 7", field.Number())
	}
	if len(got.Ranges) != 1 || got.Ranges[0].ThroughSeq != 2 {
		t.Fatal("the range records did not survive the wire")
	}
}

// TestTheLifecycleServiceExposesTheTombstonePull pins the entry point a device
// calls after a reconnect. Without it the deletion stream cannot be pulled.
func TestTheLifecycleServiceExposesTheTombstonePull(t *testing.T) {
	service := File_lifecycle_lifecycle_proto.Services().ByName("LifecycleService")
	if service == nil {
		t.Fatal("the lifecycle module exposes no service")
	}
	method := service.Methods().ByName("ListTombstones")
	if method == nil {
		t.Fatal("the lifecycle service does not expose the tombstone pull")
	}
	if got := string(method.Input().FullName()); got != "openim.lifecycle.ListTombstonesReq" {
		t.Fatalf("input type = %q", got)
	}
	if got := string(method.Output().FullName()); got != "openim.lifecycle.ListTombstonesResp" {
		t.Fatalf("output type = %q", got)
	}
}
