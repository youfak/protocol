package capability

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

func TestCapabilityOptionRoundTrip(t *testing.T) {
	want := &CapabilityOption{Name: "future.option", Mandatory: true}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got CapabilityOption
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the option:\nwant %v\n got %v", want, &got)
	}
	if !got.Mandatory {
		t.Fatal("a mandatory option must stay mandatory after a round trip")
	}
}

func TestCapabilityOptionPreservesUnknownFields(t *testing.T) {
	// An option added by a newer client must survive being carried through a
	// capability declaration so a forwarding build can reject an unknown
	// mandatory option instead of silently dropping it.
	payload := []byte("option field added by a newer client")
	rawOption, err := proto.Marshal(&CapabilityOption{Name: "future.option", Mandatory: true})
	if err != nil {
		t.Fatal(err)
	}
	rawOption = appendUnknownField(rawOption, 999, payload)

	rawOuter := protowire.AppendVarint(nil, 18<<3|2)
	rawOuter = protowire.AppendVarint(rawOuter, uint64(len(rawOption)))
	rawOuter = append(rawOuter, rawOption...)

	var got ClientCapabilities
	if err := proto.Unmarshal(rawOuter, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Options) != 1 {
		t.Fatalf("options = %d, want 1", len(got.Options))
	}
	option := got.Options[0]
	if option.Name != "future.option" || !option.Mandatory {
		t.Fatalf("known option fields lost: %v", option)
	}
	if !bytes.Contains(option.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field inside a capability option was dropped; a forwarding build must keep it to reject mandatory unknowns")
	}
}

func TestClientCapabilitiesSignatureBindingRoundTrip(t *testing.T) {
	want := &ClientCapabilities{
		DeviceID:              "device-1",
		UserID:                "user-1",
		Signature:             []byte{9, 8, 7},
		SignatureAlgorithm:    "Ed25519",
		SignatureInputVersion: "1",
		KeyVersion:            4,
		TenantID:              "tenant-1",
		Options: []*CapabilityOption{
			{Name: "future.option", Mandatory: true},
			{Name: "optional.flag", Mandatory: false},
		},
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
		t.Fatalf("round trip changed the signed declaration:\nwant %v\n got %v", want, &got)
	}
}

func TestCapabilityNegotiationSecurityFieldsRoundTrip(t *testing.T) {
	want := &CapabilityNegotiation{
		ConversationID:          "sg_1",
		PolicyVersion:           7,
		SecurityRequiredMissing: []Capability{Capability_CAPABILITY_GROUP_MLS, Capability_CAPABILITY_ATTACHMENT_E2EE},
		UnknownMandatoryOptions: []string{"future.option", "media.e2ee.v2"},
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
		t.Fatalf("round trip changed the security fields:\nwant %v\n got %v", want, &got)
	}
	if len(got.UnknownMandatoryOptions) != 2 {
		t.Fatalf("unknown mandatory options = %d, want 2", len(got.UnknownMandatoryOptions))
	}
}

func TestReportCapabilitiesRespOptionsAndExpiryRoundTrip(t *testing.T) {
	want := &ReportCapabilitiesResp{
		CapabilityVersion: 9,
		Rejected:          []Capability{Capability_CAPABILITY_WEBRTC},
		Reason:            CapabilityRejectionReason_CAPABILITY_REJECTION_REASON_UNKNOWN_MANDATORY_OPTION,
		RejectedOptions:   []string{"future.option"},
		ExpiresAt:         1710774468519 + 60000,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ReportCapabilitiesResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the response:\nwant %v\n got %v", want, &got)
	}
}

func TestCapabilityPolicyRoundTrip(t *testing.T) {
	want := &CapabilityPolicy{
		Required:         []Capability{Capability_CAPABILITY_AUTO_DELETE},
		SecurityRequired: []Capability{Capability_CAPABILITY_SINGLE_CHAT_E2EE, Capability_CAPABILITY_GROUP_MLS},
		PolicyVersion:    3,
		EvaluatedAt:      1710774468519,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got CapabilityPolicy
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the policy:\nwant %v\n got %v", want, &got)
	}
}

func TestGetMinimumSecureVersionRespCarriesPolicy(t *testing.T) {
	want := &GetMinimumSecureVersionResp{
		Minimum: &MinimumSecureVersion{RequiredVersion: "1.2.0", EffectiveAt: 1710774468519, Reason: "security update"},
		Policy: &CapabilityPolicy{
			SecurityRequired: []Capability{Capability_CAPABILITY_SINGLE_CHAT_E2EE},
			PolicyVersion:    2,
			EvaluatedAt:      1710774468519,
		},
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got GetMinimumSecureVersionResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the minimum secure version response:\nwant %v\n got %v", want, &got)
	}
	if got.Policy == nil || got.Policy.PolicyVersion != 2 {
		t.Fatalf("policy lost from minimum secure version response: %v", got.Policy)
	}
}

func TestClientCapabilitiesFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ClientCapabilities{}, map[string]int32{
		"deviceID":              1,
		"userID":                2,
		"sdkVersion":            3,
		"protocolVersion":       4,
		"minSecureVersion":      5,
		"maxSecureVersion":      6,
		"cipherSuite":           7,
		"capabilities":          8,
		"issuedAt":              9,
		"expiresAt":             10,
		"capabilityVersion":     11,
		"deprecated":            12,
		"signature":             13,
		"signatureAlgorithm":    14,
		"signatureInputVersion": 15,
		"keyVersion":            16,
		"tenantID":              17,
		"options":               18,
	})
}

func TestCapabilityNegotiationFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &CapabilityNegotiation{}, map[string]int32{
		"conversationID":          1,
		"agreed":                  2,
		"missing":                 3,
		"reason":                  4,
		"securityRequired":        5,
		"evaluatedAt":             6,
		"policyVersion":           7,
		"securityRequiredMissing": 8,
		"unknownMandatoryOptions": 9,
	})
}

func TestReportCapabilitiesRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ReportCapabilitiesResp{}, map[string]int32{
		"capabilityVersion": 1,
		"rejected":          2,
		"reason":            3,
		"rejectedOptions":   4,
		"expiresAt":         5,
	})
}

func TestGetMinimumSecureVersionRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &GetMinimumSecureVersionResp{}, map[string]int32{
		"minimum": 1,
		"policy":  2,
	})
}

func TestCapabilityOptionFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &CapabilityOption{}, map[string]int32{
		"name":      1,
		"mandatory": 2,
	})
}

func TestCapabilityPolicyFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &CapabilityPolicy{}, map[string]int32{
		"required":         1,
		"securityRequired": 2,
		"policyVersion":    3,
		"evaluatedAt":      4,
	})
}

func TestCapabilityEnumValuesAreStable(t *testing.T) {
	wantCapabilities := map[string]int32{
		"CAPABILITY_UNSPECIFIED":         0,
		"CAPABILITY_SINGLE_CHAT_E2EE":    1,
		"CAPABILITY_GROUP_MLS":           2,
		"CAPABILITY_ATTACHMENT_E2EE":     3,
		"CAPABILITY_AUTO_DELETE":         4,
		"CAPABILITY_DELETE_FOR_EVERYONE": 5,
		"CAPABILITY_ENCRYPTED_BACKUP":    6,
		"CAPABILITY_LEGACY_MIGRATION":    7,
		"CAPABILITY_DEVICE_DIRECTORY":    8,
		"CAPABILITY_KEY_TRANSPARENCY":    9,
		"CAPABILITY_LOCAL_SEARCH_INDEX":  10,
		"CAPABILITY_WEBRTC":              11,
		"CAPABILITY_MEDIA_E2EE":          12,
	}
	values := Capability(0).Descriptor().Values()
	if values.Len() != len(wantCapabilities) {
		t.Fatalf("Capability enum has %d values, want %d", values.Len(), len(wantCapabilities))
	}
	for name, num := range wantCapabilities {
		v := values.ByName(protoreflect.Name(name))
		if v == nil {
			t.Fatalf("Capability value %q disappeared", name)
		}
		if int32(v.Number()) != num {
			t.Fatalf("Capability value %q moved from %d to %d", name, num, v.Number())
		}
	}

	wantReasons := map[string]int32{
		"CAPABILITY_REJECTION_REASON_UNSPECIFIED":                  0,
		"CAPABILITY_REJECTION_REASON_MISSING_CAPABILITY":           1,
		"CAPABILITY_REJECTION_REASON_BELOW_MINIMUM_SECURE_VERSION": 2,
		"CAPABILITY_REJECTION_REASON_CAPABILITY_EXPIRED":           3,
		"CAPABILITY_REJECTION_REASON_CAPABILITY_REPLAYED":          4,
		"CAPABILITY_REJECTION_REASON_UNKNOWN_MANDATORY_OPTION":     5,
		"CAPABILITY_REJECTION_REASON_LIBRARY_UNAVAILABLE":          6,
	}
	reasonValues := CapabilityRejectionReason(0).Descriptor().Values()
	if reasonValues.Len() != len(wantReasons) {
		t.Fatalf("CapabilityRejectionReason enum has %d values, want %d", reasonValues.Len(), len(wantReasons))
	}
	for name, num := range wantReasons {
		v := reasonValues.ByName(protoreflect.Name(name))
		if v == nil {
			t.Fatalf("CapabilityRejectionReason value %q disappeared", name)
		}
		if int32(v.Number()) != num {
			t.Fatalf("CapabilityRejectionReason value %q moved from %d to %d", name, num, v.Number())
		}
	}
}
