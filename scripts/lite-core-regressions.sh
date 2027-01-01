#!/usr/bin/env bash
# Safe controlled fixtures only. No provider/agent account, production data,
# real phone, public relay, external channel or deployment.
set -euo pipefail
node "$(dirname "$0")/generate-lite-skill-catalog.mjs" --check
cd "$(dirname "$0")/../server-go"
# Require the pinned local Node Relay integration, in addition to mock wire tests.
export ALMA_TEST_LOCAL_RELAY=1
tests='^(TestRunTextTurn|TestRunToolTurn|TestRunAbort|TestRunSteering|TestApplyHistoryInGo|TestTrackerEmitsStreamEpochAndPartIndex|TestOverlayLiveMessagesReplacesPartsAndSetsWatermark|TestNodeLessMidTurnCompactionPersistsEarlierTurns|TestMessages|TestTurnsListsTheUserMessagesOnThePath|TestTurnMessagesKeepClearedOutputs|TestG146TurnFileBytes|TestG146PrepareTurnFile|TestMaterialize|TestG161ChunkedUpload|TestApproveAndDeny|TestGrantsSurviveRestart|TestPermissionApproval|TestAllowInThisChatStaysInThisChat|TestReapedSessionIsResumed|TestGuardCancelOnAbort|TestStreamTextReasoningTools|TestPersistSessionSendsOnlyLastUserMessage|TestPermissionRequest|TestCancelPrompt|TestSystemPromptAppendOnSessionNew|TestSystemPromptAppendResumesOpenSession|TestClientRegistersAndConnects|TestClientE2ETokenHashAndDefaultName|TestClientProxiesHTTPProto2AndProto1|TestClientStreamedBodyAcks|TestClientLocalSocketAndUnknownTunnel|TestClientNormalCloseReconnectsWithoutError|TestClientE2ETunnel|TestCryptoVectors|TestSessionRoundTrip|TestSessionStrictOrder|TestSessionDropsReplayedFrames|TestPhoneProof|TestG146TurnAttachmentsSaved|TestLitePromptReduction|TestLiteNativeSkills|TestLiteSkipsAutomaticMemory|TestLiteMemoryActivity|TestMemoryUpstreamProfile|TestLiteLocalRelayFullTransport|TestLiteBundledSkillInventory|TestLiteCoreToolSet|TestLiteSkillCatalogAndAlwaysInject|TestLiteManagedSkillCatalog|TestLiteHistoricalBoardFingerprints|TestLiteDirectSkillExecution|TestLiteComputerUseRoutes|TestLiteManagedComputerUseRuntime|TestLiteManagedComputerUseACP|TestLiteProfile|TestLiteBrowserProduct|TestLiteChromeRelayOfflineHTTP|TestLiteInboxKeepsChat|TestInboxQuestion|TestInboxApproval|TestInboxReplies|TestTurnSkillsNamed|TestChromeRelayScreenshotModelOutput|TestEditDiffMatchesNode|TestStreamCompactionMatchesNode|TestAsideClaudeReportsItsBackgroundJob|TestAsideGoesBeforeTheNextReply|TestQuestionWaitBudget|TestLiteToolWire|TestLiteToolDiscoveryOffline|TestRunToolSearchActivation|TestRunDeferredToolCalledDirectly|TestTurnLoadedTools|TestLiteThreadIdentityAcrossTwentyTurns|TestLiteGuideNeverRecallsOtherThreads)$'
for mode in 0 1; do
  echo "=== ALMA_LITE=$mode: safe local core regressions ==="
  ALMA_LITE="$mode" go test -count=1 -v -timeout 5m \
    ./internal/turns ./internal/threadshttp ./internal/attachments \
    ./internal/toolapproval ./internal/userquestion ./internal/acpsession ./ai/acp ./internal/mobilerelay \
    ./internal/relaye2e ./internal/turnprompt ./internal/memories ./internal/turnprep \
    ./internal/skills ./internal/mcpclient ./internal/liteprofile ./internal/smallws ./internal/server -run "$tests"
done
