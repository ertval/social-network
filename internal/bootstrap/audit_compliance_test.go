package bootstrap

import (
	"testing"
)

// TestAuditCompliance runs the full end-to-end Audit Compliance Test Suite
func TestAuditCompliance(t *testing.T) {
	t.Run("Auth_And_Session_Isolation", TestAuditCompliance_Auth)
	t.Run("Followers_And_Profile_Visibility", TestAuditCompliance_FollowersAndProfile)
	t.Run("Posts_Comments_And_Privacy", TestAuditCompliance_PostsAndComments)
	t.Run("Groups_Membership_And_Events", TestAuditCompliance_GroupsAndEvents)
	t.Run("Chat_Gate_RealTime_And_Resilience", TestAuditCompliance_Chat)
	t.Run("Notifications_And_EventBus", TestAuditCompliance_Notifications)
	t.Run("Extra", TestAuditCompliance_Extra)
}
