package app

import "testing"

func TestLiteCollaborationLegacyRestore(t *testing.T) {
	updRestoreTestEnv(t)
	t.Setenv("ALMA_LITE", "0")
	before := New()
	t.Cleanup(before.Close)
	before.cvEnter("/team")
	before.cvTeam().selected = "test-channel"
	before.updSaveRestore()

	t.Setenv("ALMA_LITE", "1")
	after, drain := updNewQueueApp(t)
	after.updRestoreArm()
	drain()
	if after.updRestore.pending != nil || after.cvRoute() != "" || cvTeamStates[after] != nil {
		t.Fatalf("restored stale Team before connection: route=%q team=%v pending=%v", after.cvRoute(), cvTeamStates[after] != nil, after.updRestore.pending != nil)
	}
}
