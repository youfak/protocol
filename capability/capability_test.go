package capability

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

func TestClientCapabilitiesRoundTrip(t *testing.T) {
	want := &ClientCapabilities{
		DeviceID:          "device-1",
		UserID:            "user-1",
		SdkVersion:        "3.8.0",
		ProtocolVersion:   "1",
		MinSecureVersion:  "1",
		MaxSecureVersion:  "2",
		CipherSuite:       "0x0001",
		Capabilities:      []Capability{Capability_CAPABILITY_SINGLE_CHAT_E2EE, Capability_CAPABILITY_GROUP_MLS},
		IssuedAt:          1710774468519,
		ExpiresAt:         1710774468519 + 86400000,
		CapabilityVersion: 5,
		Deprecated:        true,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ClientCapabilities
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the message:\nwant %v\n got %v", want, &got)
	}
}

func TestClientCapabilitiesPreservesUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&ClientCapabilities{DeviceID: "device-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer client")
	raw = appendUnknownField(raw, 999, payload)

	var got ClientCapabilities
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceID != "device-1" {
		t.Fatalf("known field lost: %q", got.DeviceID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped")
	}
}

func TestClientCapabilitiesToleratesUnknownEnumValue(t *testing.T) {
	const future = Capability(4242)
	want := &ClientCapabilities{DeviceID: "device-1", Capabilities: []Capability{future}}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ClientCapabilities
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Capabilities) != 1 || got.Capabilities[0] != future {
		t.Fatalf("unknown capability value not preserved: %v", got.Capabilities)
	}
}

func TestReservedCapabilitiesAreDeclaredButSeparate(t *testing.T) {
	// WebRTC and media E2EE are negotiated separately and are both off in this
	// phase. They must exist as distinct values so a client can report them as
	// unsupported instead of silently implying support.
	if Capability_CAPABILITY_WEBRTC == Capability_CAPABILITY_MEDIA_E2EE {
		t.Fatal("WebRTC and media E2EE must be separate capabilities")
	}
	if Capability_CAPABILITY_WEBRTC == Capability_CAPABILITY_UNSPECIFIED ||
		Capability_CAPABILITY_MEDIA_E2EE == Capability_CAPABILITY_UNSPECIFIED {
		t.Fatal("reserved capabilities must not share the unspecified value")
	}
}

func TestCapabilityNegotiationReportsMissingAndReason(t *testing.T) {
	want := &CapabilityNegotiation{
		ConversationID:   "sg_1",
		Agreed:           []Capability{Capability_CAPABILITY_SINGLE_CHAT_E2EE},
		Missing:          []Capability{Capability_CAPABILITY_GROUP_MLS},
		Reason:           CapabilityRejectionReason_CAPABILITY_REJECTION_REASON_MISSING_CAPABILITY,
		SecurityRequired: true,
		EvaluatedAt:      1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got CapabilityNegotiation
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the negotiation:\nwant %v\n got %v", want, &got)
	}
	if !got.SecurityRequired {
		t.Fatal("a missing security capability must stay flagged as blocking")
	}
}
