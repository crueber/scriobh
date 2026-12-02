# The updater's tests: Rust to Go

> The Tauri shell's Rust sources named below are gone from the tree (W6); they are at the tag `desktop-tauri-last`.

Every `#[test]` in `desktop/src-tauri/src/update_policy.rs` (26), `update_cache.rs` (6) and `update_net.rs` (7), with
the Go test that replaces it. `updater.rs` had no tests; what the Go port adds is listed after. Run with
`cd desktop/shell && go test -race ./update/...`.

## update_policy.rs → `update/policy`

| Rust test | Go test |
| --- | --- |
| `only_a_package_that_can_replace_itself_installs` | `TestOnlyAPackageThatCanReplaceItselfInstalls` |
| `consent_is_unasked_until_answered_and_an_answer_is_kept` | `TestConsentIsUnaskedUntilAnsweredAndAnAnswerIsKept` |
| `an_answer_that_cannot_be_kept_is_not_a_yes` | `TestAnAnswerThatCannotBeKeptIsNotAYes` |
| `the_time_of_the_last_attempt_is_a_markers_modification_time` | `TestTheTimeOfTheLastAttemptIsAMarkersModificationTime` |
| `a_failed_install_is_said_once` | `TestAFailedInstallIsSaidOnce` |
| `nothing_is_checked_before_the_question_is_answered_or_after_a_no` | `TestNothingIsCheckedBeforeTheQuestionIsAnsweredOrAfterANo` |
| `after_a_yes_the_first_check_waits_for_the_window_and_the_next_for_a_day` | `TestAfterAYesTheFirstCheckWaitsForTheWindowAndTheNextForADay` |
| `a_start_within_a_day_of_the_last_attempt_does_not_check` | `TestAStartWithinADayOfTheLastAttemptDoesNotCheck` |
| `a_wrong_clock_cannot_silence_checks_for_more_than_a_day` | `TestAWrongClockCannotSilenceChecksForMoreThanADay` |
| `the_help_switch_takes_effect_within_a_poll_and_a_no_stops_it_again` | `TestTheHelpSwitchTakesEffectWithinAPollAndANoStopsItAgain` |
| `a_marker_that_cannot_be_written_does_not_make_a_check_every_poll` | `TestAMarkerThatCannotBeWrittenDoesNotMakeACheckEveryPoll` |
| `the_menu_item_says_where_an_update_stands` | `TestTheMenuItemSaysWhereAnUpdateStands` |
| `text_from_the_update_server_is_cut_and_cleaned` | `TestTextFromTheUpdateServerIsCutAndCleaned` |
| `the_committed_configuration_has_no_update_source` | `TestAnUnstampedBuildHasNoUpdateSource` (policy) and `TestABuildWithNoEndpointNeverDials` (update): the Go source is the linker's values, empty unless stamped |
| `a_real_key_and_an_https_address_name_the_host` | `TestARealKeyAndAnHttpsAddressNameTheHost` |
| `placeholders_plain_http_and_missing_parts_are_not_a_source` | `TestPlaceholdersPlainHttpAndMissingPartsAreNotASource` |
| `the_release_page_is_derived_from_the_update_address_and_nothing_else` | `TestTheReleasePageIsDerivedFromTheUpdateAddressAndNothingElse` |
| `the_app_is_found_from_its_program_and_judged_by_where_it_is` | `TestTheAppIsFoundFromItsProgramAndJudgedByWhereItIs` |
| `the_wait_for_the_pages_ends_on_their_answers_or_on_the_limit` | `TestTheWaitForThePagesEndsOnTheirAnswersOrOnTheLimit` |
| `the_restart_question_explains_the_macos_keychain_prompt_only_on_a_mac` | `TestTheRestartQuestionExplainsTheMacosKeychainPromptOnlyOnAMac` |
| `the_first_question_says_what_is_asked_of_whom_and_exactly_what_is_revealed` | `TestTheFirstQuestionSaysWhatIsAskedOfWhomAndExactlyWhatIsRevealed` |
| `a_package_may_only_come_from_the_projects_own_release_at_its_tag` | `TestAPackageMayOnlyComeFromTheProjectsOwnReleaseAtItsTag` (every Rust case, plus dot segments, an empty query or fragment, empty user information, an empty port and a backslash, which Go's URL parser does not normalise as the URL standard does) |
| `switching_off_that_cannot_be_done_is_an_error_not_a_success` | `TestSwitchingOffThatCannotBeDoneIsAnErrorNotASuccess` |
| `the_appimage_must_be_a_file_this_person_can_replace` | `TestTheAppimageMustBeAFileThisPersonCanReplace` |
| `the_question_waits_for_a_page_with_no_place_to_type` | `TestTheQuestionWaitsForAPageWithNoPlaceToType` |
| `what_is_not_confirmed_saved_is_told_to_the_person` | `TestWhatIsNotConfirmedSavedIsToldToThePerson` |

Also in `update/policy`, from elsewhere in the Rust shell:

| Rust | Go test |
| --- | --- |
| `dialogs.rs`: `an_answer_is_consent_only_when_it_is_the_explicit_label_of_the_other_button` | `TestOnlyTheExplicitLabelOfTheOtherButtonIsConsent` |
| `app.rs` `own_dir` (no test): the markers and the cache at Tauri's paths | `TestTheMarkersAndTheCacheAreWhereTheTauriShellKeptThem` |
| `Bundle::current` (no test): the stamped kind | `TestTheStampedBundleKindIsReadExactly` |
| the plugin's key search, without the bare `{os}-{arch}` | `TestThePlatformKeyIsTheBundlesNeverABareOsArch` |

## update_cache.rs → `update/cache`

| Rust test | Go test |
| --- | --- |
| `a_package_and_its_answer_are_kept_and_read_back_whole` | `TestAPackageAndItsAnswerAreKeptAndReadBackWhole` |
| `what_is_cut_short_or_missing_is_not_read` | `TestWhatIsCutShortOrMissingIsNotRead` |
| `a_package_that_cannot_be_kept_leaves_the_one_that_was_waiting` | `TestAPackageThatCannotBeKeptLeavesTheOneThatWasWaiting` (the folder's making is made to fail: Go's `RemoveAll` would remove the file the Rust test put in its place) |
| `a_store_interrupted_between_its_renames_loses_nothing` | `TestAStoreInterruptedBetweenItsRenamesLosesNothing` |
| `a_failed_store_changes_nothing` | `TestAFailedStoreChangesNothing` |
| `the_files_and_the_folder_are_private` | `TestTheFilesAndTheFolderArePrivate` |

## update_net.rs → `update/net`

| Rust test | Go test |
| --- | --- |
| `a_download_within_the_limits_is_returned` | `TestADownloadWithinTheLimitsIsReturned` |
| `a_package_that_says_it_is_too_big_is_refused_at_once` | `TestAPackageThatSaysItIsTooBigIsRefusedAtOnce` |
| `a_package_that_grows_past_the_limit_is_abandoned` | `TestAPackageThatGrowsPastTheLimitIsAbandoned` |
| `a_download_that_stalls_ends_when_the_person_turns_the_switch_off` | `TestADownloadThatStallsEndsWhenThePersonTurnsTheSwitchOff` |
| `the_watcher_ends_when_the_download_is_dropped_before_it_finishes` | `TestTheWatcherEndsWhenTheDownloadIsDroppedBeforeItFinishes` (dropped = its context cancelled) |
| `a_failed_download_is_a_failure_and_a_limit_wins_over_it` | `TestAFailedDownloadIsAFailureAndALimitWinsOverIt` |
| `a_redirect_is_followed_only_over_https_and_only_a_few_times` | `TestARedirectIsFollowedOnlyOverHttpsAndOnlyAFewTimes` |
| the compile-time `const _: () = assert!(…)` on the limits | `TestTheLimitsAreTheOnesTheNotesState` |

Added, against local `httptest` servers: `TestAnHTTPRedirectIsRefused`, `TestAnHTTPSRedirectIsFollowedFiveTimesAndNoMore`,
`TestAnOversizePackageIsRefused` (announced, unannounced, and an oversize manifest), `TestATransferThatStallsOrRunsTooLongEnds`
(idle, no headers, the whole-download deadline, a check that never answers), `TestTheCheckSaysNoContentAndRefusesAFailedStatus`.

## updater.rs (no Rust tests) → `update`

The verification chain, with the Tauri CLI fixtures in `desktop/scripts/testdata` and throwaway keys made in the test:

| What | Go test |
| --- | --- |
| a good signature | `TestAGoodSignatureForTheAnnouncedVersionIsAccepted` |
| the wrong key | `TestASignatureByAnotherKeyIsRefused` |
| a tampered file | `TestATamperedPackageIsRefused` |
| a version mismatch in the trusted comment | `TestAVersionThePackageWasNotSignedForIsRefused`, `TestATrustedCommentChangedAfterSigningIsRefused` |
| a missing signature | `TestAMissingOrGarbledSignatureIsRefused`, `TestASignatureWithNoVersionIsRefused` |
| the committed key is a key | `TestTheCommittedPublicKeyIsAMinisignKey` |
| the plugin's version comparison | `TestVersionsCompareAsSemver` |

The refusals (a) to (g) of `docs/UPDATES.md`, "Testing", item 4, against a local manifest server standing in for
github.com:

| Refusal | Go test |
| --- | --- |
| (a) a package signed with a different key | `TestRefusalAAPackageSignedWithAnotherKey` |
| (b) a package changed by one byte after signing | `TestRefusalBAPackageChangedByOneByteAfterSigning` |
| (c) `latest.json` announcing a lower version | `TestRefusalCAManifestAnnouncingALowerVersion` |
| (d) N+1 announced with N's package and signature | `TestRefusalDANewerVersionWithTheOldPackageAndSignature` |
| (e) no entry for this platform | `TestRefusalEAManifestWithNoEntryForThisPlatform` |
| (f) a manifest that is not JSON | `TestRefusalFAManifestThatIsNotJSON` |
| (g) a `.deb` offered a newer version | `TestRefusalGADebIsToldAndNeverInstalls` |

The rest:

| What | Go test |
| --- | --- |
| a build with no endpoint never dials | `TestABuildWithNoEndpointNeverDials` |
| download, verify, keep, across GitHub's redirect to its asset host; restored at the next start | `TestAPackageIsDownloadedVerifiedAndKeptAcrossARedirectToGitHubsAssetHost` |
| the package address is checked before a byte is fetched | `TestAPackageAddressThatIsNotTheProjectsReleaseIsNeverFetched` |
| a redirect through plain http | `TestAPackageRedirectedOverPlainHTTPIsRefused` |
| the first question: explicit label only, and a calm page | `TestTheFirstQuestionTakesOnlyTheExplicitLabelAsConsent` |
| a download never waits for a message to be closed (Rust's `dialogs::info` did not wait) | `TestADownloadDoesNotWaitForAMessageToBeClosed` |
| the switch turned off ends a background download | `TestTheSwitchIsReadAgainAndABackgroundDownloadStopsWhenItIsTurnedOff` |
| one install call, taking a permit; the order of a restart | `TestOnlyOneInstallCallAndItTakesAPermit` |
| the network rules in `update/net` only; only `policy/env.go` reads the environment | `TestTheNetworkRulesLiveInOnePlaceAndNothingReadsAnUpdateSourceFromOutside` |
| **rollback:** a Tauri-format `.app.tar.gz` of a higher version installed over a fake `Scriobh.app` (macOS) | `TestTheGoUpdaterInstallsATauriFormatAppOfAHigherVersion` (Go's tar and `tar -C dir -czf`) |
| a failed install leaves the old app and is said once | `TestAnInstallThatFailsLeavesTheOldAppAndIsSaidOnceAtTheNextStart` |
| a translocated app is told and not changed | `TestAnAppThatCannotBeReplacedWhereItIsIsToldAndNotChanged` |
| unconfirmed text: Keep Writing first, Update Anyway only by its label | `TestTextThatMayNotBeSavedIsAskedAboutWithKeepWritingFirst` |

## tauri-plugin-updater 2.14.1 → `update/install`

The plugin's install behaviour, ported with its own tests where it has them:

| Plugin test (or behaviour) | Go test |
| --- | --- |
| extraction dropping the first component | `TestTheAppArchiveIsExtractedWithItsFirstComponentDropped` |
| (added) nothing written outside the folder | `TestAnArchiveThatWouldWriteOutsideItsFolderIsRefused` |
| `swap_bundle_exchanges_the_two_bundles_in_place` | `TestTheSwapLeavesTheNewBundleAndTheOldOneGoes` (macOS) |
| the temporary folder on the app's disk | `TestATempFolderOnAnotherDiskIsNotUsed` (macOS) |
| the two-rename fallback | `TestWhereTheSwapIsNotSupportedTwoRenamesAreUsed` (macOS) |
| the administrator fallback | `TestAFolderThatCannotBeChangedAsksForAnAdministrator`, `TestTheAppCanRunTheAdministratorScriptItself` (macOS) |
| `privileged_install_command_quotes_every_path` | `TestThePrivilegedInstallCommandQuotesEveryPath` (macOS) |
| `privileged_install_script_quotes_every_path` | `TestThePrivilegedInstallScriptQuotesEveryPath` (macOS) |
| `replace_bundle_moves_the_staged_bundle_into_place`, `replace_bundle_restores_the_current_bundle_when_the_move_fails` | `TestReplaceBundleMovesAndRestores` (macOS) |
| `keeps_the_backup_…`, `moves_the_backup_to_the_fallback_dir_…`, `keeps_the_backup_in_place_…`, `drops_the_backup_…` | `TestTheBackupIsKeptOnlyWhenThePreviousAppWasNotRestored` (macOS) |
| install with a permit | `TestPackageInstallsAnAppWithAPermit` (macOS), `TestPackageRefusesAnythingWithoutAValidPermitForThisSystem` |
| `it_escapes_correctly_for_nsis` | `TestNsisArgumentsAreEscapedAsThePluginDoes` |
| the installer payload (PE, or a zip holding one) | `TestTheInstallerIsStagedOnlyIfItIsAProgram` |
| `appimage_install_rejects_a_payload_that_is_not_an_appimage` | `TestTheAppImageInstallRejectsAPayloadThatIsNotAnAppImage` |
| `appimage_install_writes_an_appimage_payload` | `TestTheAppImageInstallWritesTheNewFileWithTheOldPermissions` |
| `appimage_install_extracts_a_compressed_appimage` | `TestTheAppImageInstallExtractsACompressedAppImage` |
| `appimage_install_restores_the_app_when_the_archive_has_no_appimage` | `TestTheAppImageInstallRestoresTheAppWhenTheArchiveHasNoAppImage` |
| the new file written beside the AppImage, on its own disk (the review's atomic replacement, ad55477c) | `TestTheAppImageInstallLeavesTheOldFileWhenItCannotWriteBesideIt`, `TestTheAppImageInstallLeavesNoTemporaryFile` |

The AppImage tests run on any Unix (here, macOS); the Windows install itself (`ShellExecute`) is compiled, not run.
