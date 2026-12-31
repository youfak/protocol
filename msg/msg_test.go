package msg

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/openimsdk/protocol/sdkws"
)

// The server-accepted time lives on sdkws.MsgData (field 25) and travels
// through the MQ and persistence chain inside the embedded message. The
// carriers below must therefore keep embedding sdkws.MsgData with unchanged
// field numbers, and must never grow a second, top-level acceptedTime: a
// duplicate would create two sources of truth, and MsgDataToMongoByMQ carries
// a batch whose messages can have different accepted times.
// MsgDataToModifyByMQ must not carry it either: editing a message must never
// rewrite its server-accepted time.

func fieldByName(t *testing.T, m protoreflect.ProtoMessage, name string) protoreflect.FieldDescriptor {
	t.Helper()
	return m.ProtoReflect().Descriptor().Fields().ByName(protoreflect.Name(name))
}

func TestCarriersKeepEmbeddingMsgData(t *testing.T) {
	cases := []struct {
		name   string
		msg    protoreflect.ProtoMessage
		field  string
		number int32
		list   bool
	}{
		{"MsgDataToMQ", &MsgDataToMQ{}, "msgData", 2, false},
		{"MsgDataToDB", &MsgDataToDB{}, "msgData", 1, false},
		{"MsgDataToMongoByMQ", &MsgDataToMongoByMQ{}, "msgData", 3, true},
		{"PushMsgDataToMQ", &PushMsgDataToMQ{}, "msgData", 1, false},
		{"MsgDataToModifyByMQ", &MsgDataToModifyByMQ{}, "messages", 1, true},
	}
	for _, c := range cases {
		f := fieldByName(t, c.msg, c.field)
		if f == nil {
			t.Fatalf("%s lost the embedded %s", c.name, c.field)
		}
		if got := int32(f.Number()); got != c.number {
			t.Fatalf("%s.%s has field number %d, want %d", c.name, c.field, got, c.number)
		}
		if f.IsList() != c.list {
			t.Fatalf("%s.%s repeated=%v, want %v", c.name, c.field, f.IsList(), c.list)
		}
		if f.Message() == nil || f.Message().FullName() != protoreflect.FullName("openim.sdkws.MsgData") {
			t.Fatalf("%s.%s must keep embedding openim.sdkws.MsgData, got %v", c.name, c.field, f.Message())
		}
		if f.Message().Fields().ByName("acceptedTime") == nil {
			t.Fatalf("%s.%s must embed the sdkws.MsgData that carries acceptedTime", c.name, c.field)
		}
	}
}

func TestCarriersHaveNoTopLevelAcceptedTime(t *testing.T) {
	for _, c := range []struct {
		name string
		msg  protoreflect.ProtoMessage
	}{
		{"MsgDataToMQ", &MsgDataToMQ{}},
		{"MsgDataToDB", &MsgDataToDB{}},
		{"MsgDataToMongoByMQ", &MsgDataToMongoByMQ{}},
		{"PushMsgDataToMQ", &PushMsgDataToMQ{}},
		{"MsgDataToModifyByMQ", &MsgDataToModifyByMQ{}},
	} {
		fields := c.msg.ProtoReflect().Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			// Check the declared proto name and the JSON name, so a snake_case
			// duplicate (accepted_time) cannot slip past the guard.
			if f.Name() == "acceptedTime" || f.JSONName() == "acceptedTime" {
				t.Fatalf("%s must not carry a top-level acceptedTime (found field %d named %q, json %q); the accepted time travels inside the embedded sdkws.MsgData", c.name, f.Number(), f.Name(), f.JSONName())
			}
		}
	}
}

func TestEmbeddedMsgDataCarriesAcceptedTime(t *testing.T) {
	f := fieldByName(t, &sdkws.MsgData{}, "acceptedTime")
	if f == nil {
		t.Fatal("sdkws.MsgData lost the acceptedTime field")
	}
	if got := int32(f.Number()); got != 25 {
		t.Fatalf("sdkws.MsgData.acceptedTime has field number %d, want 25", got)
	}
	if got := f.Kind(); got != protoreflect.Int64Kind {
		t.Fatalf("sdkws.MsgData.acceptedTime has kind %s, want int64", got)
	}
}

// externalReferenceID travels inside the embedded sdkws.MsgData as well. The
// carriers must therefore not grow a second, top-level copy of it: a duplicate
// would create two sources of truth for the same business reference.

func TestEmbeddedMsgDataCarriesExternalReferenceID(t *testing.T) {
	f := fieldByName(t, &sdkws.MsgData{}, "externalReferenceID")
	if f == nil {
		t.Fatal("sdkws.MsgData lost the externalReferenceID field")
	}
	if got := int32(f.Number()); got != 26 {
		t.Fatalf("sdkws.MsgData.externalReferenceID has field number %d, want 26", got)
	}
	if got := f.Kind(); got != protoreflect.StringKind {
		t.Fatalf("sdkws.MsgData.externalReferenceID has kind %s, want string", got)
	}
}

func TestCarriersHaveNoTopLevelExternalReferenceID(t *testing.T) {
	for _, c := range []struct {
		name string
		msg  protoreflect.ProtoMessage
	}{
		{"MsgDataToMQ", &MsgDataToMQ{}},
		{"MsgDataToDB", &MsgDataToDB{}},
		{"MsgDataToMongoByMQ", &MsgDataToMongoByMQ{}},
		{"PushMsgDataToMQ", &PushMsgDataToMQ{}},
		{"MsgDataToModifyByMQ", &MsgDataToModifyByMQ{}},
	} {
		fields := c.msg.ProtoReflect().Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			if f.Name() == "externalReferenceID" || f.JSONName() == "externalReferenceID" {
				t.Fatalf("%s must not carry a top-level externalReferenceID (found field %d named %q, json %q); the business reference travels inside the embedded sdkws.MsgData", c.name, f.Number(), f.Name(), f.JSONName())
			}
		}
	}
}

// e2eeEnvelope also travels inside the embedded sdkws.MsgData; the carriers
// must not grow a second, top-level copy of it.

func TestEmbeddedMsgDataCarriesE2EEEnvelope(t *testing.T) {
	f := fieldByName(t, &sdkws.MsgData{}, "e2eeEnvelope")
	if f == nil {
		t.Fatal("sdkws.MsgData lost the e2eeEnvelope field")
	}
	if got := int32(f.Number()); got != 27 {
		t.Fatalf("sdkws.MsgData.e2eeEnvelope has field number %d, want 27", got)
	}
	if got := f.Kind(); got != protoreflect.MessageKind {
		t.Fatalf("sdkws.MsgData.e2eeEnvelope has kind %s, want message", got)
	}
	if f.Message() == nil || f.Message().FullName() != protoreflect.FullName("openim.e2ee.EncryptedEnvelope") {
		t.Fatalf("sdkws.MsgData.e2eeEnvelope must carry openim.e2ee.EncryptedEnvelope, got %v", f.Message())
	}
}

func TestCarriersHaveNoTopLevelE2EEEnvelope(t *testing.T) {
	for _, c := range []struct {
		name string
		msg  protoreflect.ProtoMessage
	}{
		{"MsgDataToMQ", &MsgDataToMQ{}},
		{"MsgDataToDB", &MsgDataToDB{}},
		{"MsgDataToMongoByMQ", &MsgDataToMongoByMQ{}},
		{"PushMsgDataToMQ", &PushMsgDataToMQ{}},
		{"MsgDataToModifyByMQ", &MsgDataToModifyByMQ{}},
	} {
		fields := c.msg.ProtoReflect().Descriptor().Fields()
		for i := 0; i < fields.Len(); i++ {
			f := fields.Get(i)
			if f.Name() == "e2eeEnvelope" || f.JSONName() == "e2eeEnvelope" {
				t.Fatalf("%s must not carry a top-level e2eeEnvelope (found field %d named %q, json %q); the envelope travels inside the embedded sdkws.MsgData", c.name, f.Number(), f.Name(), f.JSONName())
			}
		}
	}
}
