// Copyright © 2023 OpenIM. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package constant

import "testing"

// TestDeviceRevocationNotificationIsRoutable pins the placement the device
// revocation trigger depends on.
//
// A notification is only delivered when its content type lies in the
// notification range, and a client routes the friend, user and group ranges to
// their own handlers before anything else sees them. A value that drifts into
// one of those ranges would silently stop reaching the handler that asks for a
// reconciliation round, so the drift must fail here instead.
func TestDeviceRevocationNotificationIsRoutable(t *testing.T) {
	if DeviceRevocationNotification < NotificationBegin || DeviceRevocationNotification > NotificationEnd {
		t.Fatalf("DeviceRevocationNotification = %d, want within [%d, %d]",
			DeviceRevocationNotification, NotificationBegin, NotificationEnd)
	}

	ranges := []struct {
		name       string
		begin, end int
	}{
		{"friend", FriendApplicationApprovedNotification, FriendsInfoUpdateNotification},
		{"user", UserNotificationBegin, UserNotificationEnd},
		{"group", GroupNotificationBegin, GroupInfoSetNameNotification},
		{"super group", SuperGroupNotificationBegin, SuperGroupNotificationEnd},
		{"conversation", ConversationPrivateChatNotification, ConversationDeleteNotification},
		{"business", BusinessNotificationBegin, BusinessNotificationEnd},
	}
	for _, r := range ranges {
		if DeviceRevocationNotification >= r.begin && DeviceRevocationNotification <= r.end {
			t.Fatalf("DeviceRevocationNotification = %d falls inside the %s range [%d, %d]",
				DeviceRevocationNotification, r.name, r.begin, r.end)
		}
	}

	others := map[int]string{
		OANotification:                 "OANotification",
		MsgRevokeNotification:          "MsgRevokeNotification",
		DeleteMsgsNotification:         "DeleteMsgsNotification",
		ModifyMessageNotification:      "ModifyMessageNotification",
		HasReadReceipt:                 "HasReadReceipt",
		StreamMsgNotification:          "StreamMsgNotification",
		ConversationUnreadNotification: "ConversationUnreadNotification",
	}
	if name, clash := others[DeviceRevocationNotification]; clash {
		t.Fatalf("DeviceRevocationNotification collides with %s", name)
	}
}
