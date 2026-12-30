package auth

import (
	"bytes"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// appendUnknownField appends a length-delimited field this build does not know
// about, standing in for a field added by a newer peer.
func appendUnknownField(b []byte, fieldNum uint64, payload []byte) []byte {
	out := protowire.AppendVarint(b, fieldNum<<3|2)
	out = protowire.AppendVarint(out, uint64(len(payload)))
	return append(out, payload...)
}

// assertFieldNumbers pins the committed field numbers of a message.
//
// AGENTS.md section 7.2 allows adding fields but never moving or renumbering an
// existing one. Update this list when a field is added, and use a new number.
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

func TestParseTokenRespFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &ParseTokenResp{}, map[string]int32{
		"userID":            1,
		"platformID":        2,
		"expireTimeSeconds": 4,
		"deviceID":          5,
		"deviceBound":       6,
	})
}

func TestGetUserTokenReqFieldNumbersAreStable(t *testing.T) {
	assertFieldNumbers(t, &GetUserTokenReq{}, map[string]int32{
		"platformID":                  1,
		"userID":                      2,
		"deviceID":                    3,
		"deviceProof":                 4,
		"deviceProofIssuedAt":         5,
		"deviceProofExpiresAt":        6,
		"deviceKeyVersion":            7,
		"deviceSignatureInputVersion": 8,
		"operationID":                 9,
	})
}

// TestParseTokenRespDoesNotReuseFieldThree keeps the skipped number unusable. A
// number that was skipped in an earlier version may still be understood by a
// deployed peer, so reusing it would change the meaning of old bytes.
func TestParseTokenRespDoesNotReuseFieldThree(t *testing.T) {
	fields := (&ParseTokenResp{}).ProtoReflect().Descriptor().Fields()
	if fd := fields.ByNumber(protoreflect.FieldNumber(3)); fd != nil {
		t.Fatalf("field number 3 must stay unused, found %q", fd.Name())
	}
}

// TestResponseFromAServerWithoutDeviceBindingIsNotBound pins the compatibility
// rule: a server that predates device binding replies without fields 5 and 6,
// and that response must never look device-bound. A client that reads it as
// bound would enter an encrypted session on a token the server does not scope
// to a device.
func TestResponseFromAServerWithoutDeviceBindingIsNotBound(t *testing.T) {
	raw, err := proto.Marshal(&ParseTokenResp{
		UserID:            "user-1",
		PlatformID:        2,
		ExpireTimeSeconds: 1710774468,
	})
	if err != nil {
		t.Fatal(err)
	}

	var got ParseTokenResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.DeviceBound {
		t.Fatal("a response without the device fields must not look device-bound")
	}
	if got.DeviceID != "" {
		t.Fatalf("device id = %q, want empty", got.DeviceID)
	}
}

func TestEmptyTokenRequestDoesNotClaimADevice(t *testing.T) {
	var req GetUserTokenReq
	if req.DeviceID != "" {
		t.Fatalf("device id = %q, want empty", req.DeviceID)
	}
	if len(req.DeviceProof) != 0 {
		t.Fatalf("device proof = %v, want empty", req.DeviceProof)
	}
}

func TestDeviceBindingRoundTrip(t *testing.T) {
	want := &ParseTokenResp{
		UserID:            "user-1",
		PlatformID:        2,
		ExpireTimeSeconds: 1710774468,
		DeviceID:          "device-1",
		DeviceBound:       true,
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got ParseTokenResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the response: want %v, got %v", want, &got)
	}
}

func TestTokenRequestCarriesDeviceAndProof(t *testing.T) {
	want := &GetUserTokenReq{
		PlatformID:  2,
		UserID:      "user-1",
		DeviceID:    "device-1",
		DeviceProof: []byte{1, 2, 3, 4},
	}
	raw, err := proto.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got GetUserTokenReq
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(want, &got) {
		t.Fatalf("round trip changed the request: want %v, got %v", want, &got)
	}
}

func TestTokenMessagesPreserveUnknownFields(t *testing.T) {
	raw, err := proto.Marshal(&ParseTokenResp{UserID: "user-1"})
	if err != nil {
		t.Fatal(err)
	}
	payload := []byte("added by a newer server")
	raw = appendUnknownField(raw, 999, payload)

	var got ParseTokenResp
	if err := proto.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if got.UserID != "user-1" {
		t.Fatalf("known field lost: %q", got.UserID)
	}
	if !bytes.Contains(got.ProtoReflect().GetUnknown(), payload) {
		t.Fatal("unknown field was dropped; an older build must preserve it")
	}
}
