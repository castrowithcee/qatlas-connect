package cli

import (
	"strings"
	"testing"
)

// The tests of a call hold as they are when the vault process runs it: the same output, messages, codes, audit
// events and log entries, and a single entry each.
func TestCallsInTheVaultProcess(t *testing.T) {
	for name, test := range map[string]func(*testing.T){
		"time limit of a change":                 TestChangeAtItsLimitIsNotToBeRepeatedUnread,
		"time limit over MCP":                    TestMCPDeadlineReturnsTimeoutToolError,
		"interrupted change":                     TestInterruptedChangeIsLoggedOnce,
		"interrupted MCP server":                 TestInterruptedMCPServerLogsItsRunningCalls,
		"canceled MCP call":                      TestMCPCancellationStopsCoreAndSuppressesResponse,
		"MCP session log":                        TestMCPSessionLogRecordsBaselineNavigationAndInvokes,
		"MCP session log content":                TestMCPSessionLogHoldsNoContent,
		"MCP session log failure":                TestMCPSessionLogFailureLeavesResponsesAsTheyAre,
		"ends of a wait":                         TestWaitExitCodeNamesHowTheWaitEnded,
		"limits of a wait":                       TestWaitKeepsTheInvokeLimitAndRefusesWhatItCannotRun,
		"log failure of a wait":                  TestWaitReportsAnUnwritableLog,
		"interrupted wait":                       TestInterruptedWaitExitsWithItsOwnCode,
		"panic over MCP":                         TestMCPPanicEndsOnlyItsCall,
		"panic over the CLI":                     TestInvokeCommandReportsAPanic,
		"HTML characters":                        TestOutputsKeepHTMLCharactersReadable,
		"secrets the caller knows":               TestOutputsRedactSecretsWithHTMLCharacters,
		"not found":                              TestNotFoundIsTheSameRuntimeFailureInCLIAndMCP,
		"safe tool errors":                       TestMCPToolErrorsAreSafeAndProtocolErrorsStaySeparate,
		"codes of tool errors":                   TestMCPToolErrorsCarryCodeAndMessage,
		"diagnosis of transport":                 TestMCPAndCLITransportDiagnosisParity,
		"audit event over MCP":                   TestMCPConfirmedMutationKeepsAuditOffProtocol,
		"replaced file":                          TestLocalFileOverwriteConfirmationOverCLI,
		"replaced file over MCP":                 TestLocalFileOverwriteConfirmationOverMCP,
		"refused: misspelled names":              TestMisspelledNamesSuggestTheClosestOneOverCLIAndMCP,
		"arguments of several MiB":               TestInlineContentAtSchemaLimitReachesTheHandlerOverStdinAndMCP,
		"refused: no confirmation, with summary": TestConfirmationSummaryOnEverySurface,
		"refused: no confirmation":               TestConfirmationWithoutSummaryStaysUnchanged,
	} {
		t.Run(name, func(t *testing.T) {
			withCallsInVault(t)
			before := vaultCalls.Load()
			test(t)
			if ran := vaultCalls.Load() > before; ran == strings.HasPrefix(name, "refused: ") {
				t.Errorf("the vault process ran a call = %t, want it to run what the caller did not refuse", ran)
			}
		})
	}
}

// Every shipped tool meets its contract through the vault process as well.
func TestProviderConformanceInTheVaultProcess(t *testing.T) {
	withCallsInVault(t)
	conformanceVault = t.TempDir()
	wantNoSecretAsked(t, serveCalls(t, seedEncryptedVault(t, conformanceVault, "unused", "token-id", canaryVault, "s3cret-phrase")))
	want := int32(len(sharedRegistry().All()))
	before := vaultCalls.Load()

	t.Run("contracts", TestProviderConformance)

	if got := vaultCalls.Load() - before; got < want {
		t.Errorf("the vault process ran %d calls, want at least one of each of the %d tools", got, want)
	}
}
