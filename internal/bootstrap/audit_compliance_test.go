package bootstrap

import (
	"testing"
)

// TestAuditCompliance runs the full end-to-end Audit Compliance Test Suite
// covering all 6 functional domain requirements specified in docs/requirements/audit.md:
// 1. Authentication & Multi-Browser Session Isolation
// 2. Followers & Profile Visibility Rules
// 3. Posts, Privacy Levels & Comments with Images
// 4. Groups, Membership & Events with RSVPs
// 5. Chat Relationship Gate, Real-Time WS, Emojis & Stability
// 6. Notifications & Event Bus Integration
func TestAuditCompliance(t *testing.T) {
	t.Run("Auth_And_Session_Isolation", TestAuditCompliance_Auth)
	t.Run("Followers_And_Profile_Visibility", TestAuditCompliance_FollowersAndProfile)
	t.Run("Posts_Comments_And_Privacy", TestAuditCompliance_PostsAndComments)
	t.Run("Groups_Membership_And_Events", TestAuditCompliance_GroupsAndEvents)
	t.Run("Chat_Gate_RealTime_And_Resilience", TestAuditCompliance_Chat)
	t.Run("Notifications_And_EventBus", TestAuditCompliance_Notifications)
}
