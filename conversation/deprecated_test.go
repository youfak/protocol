package conversation

import (
	"testing"

	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
)

// TestClearUserConversationMsgIsMarkedDeprecated guards the deprecation
// annotation on the legacy ClearUserConversationMsg entry point. The method
// must stay registered with an unchanged full name and unchanged request and
// response types, so older callers keep compiling and older wire traffic
// keeps decoding, while the descriptor must keep reporting the method as
// deprecated and no other conversation method may become deprecated.
func TestClearUserConversationMsgIsMarkedDeprecated(t *testing.T) {
	fd, err := protoregistry.GlobalFiles.FindFileByPath("conversation/conversation.proto")
	if err != nil {
		t.Fatalf("descriptor not found: %v", err)
	}
	svc := fd.Services().ByName("conversation")
	if svc == nil {
		t.Fatal("service conversation not found")
	}
	m := svc.Methods().ByName("ClearUserConversationMsg")
	if m == nil {
		t.Fatal("method ClearUserConversationMsg not found")
	}
	if got := string(m.FullName()); got != "openim.conversation.conversation.ClearUserConversationMsg" {
		t.Fatalf("unexpected full name %q", got)
	}
	if got := string(m.Input().FullName()); got != "openim.conversation.ClearUserConversationMsgReq" {
		t.Fatalf("unexpected input type %q", got)
	}
	if got := string(m.Output().FullName()); got != "openim.conversation.ClearUserConversationMsgResp" {
		t.Fatalf("unexpected output type %q", got)
	}
	opts, ok := m.Options().(*descriptorpb.MethodOptions)
	if !ok {
		t.Fatalf("unexpected options type %T", m.Options())
	}
	if !opts.GetDeprecated() {
		t.Fatal("ClearUserConversationMsg is not marked deprecated")
	}
	for i := 0; i < svc.Methods().Len(); i++ {
		other := svc.Methods().Get(i)
		if other.Name() == "ClearUserConversationMsg" {
			continue
		}
		o, _ := other.Options().(*descriptorpb.MethodOptions)
		if o.GetDeprecated() {
			t.Fatalf("unexpected deprecation on %s", other.Name())
		}
	}
}
