# The Rust shell's tests and their Go replacements (W1, W2, W4)

> The Tauri shell's Rust sources named below are gone from the tree (W6); they are at the tag `desktop-tauri-last`.

Every `#[test]` in `desktop/src-tauri/src/*.rs` and `desktop/src-tauri/tests/*.rs`, one row each, with the Go test that replaces it. The list was made with a grep of the Rust sources and checked against `go test -list` of each package. No row is left for a later step.

| | `src/` | `tests/` | All |
| --- | ---: | ---: | ---: |
| Rust tests | 114 | 42 | 156 |
| Ported to Go in W1 (the core) | 69 | 28 | 97 |
| Ported to Go in W2 (the window) | 6 | 14 | 20 |
| Ported to Go in W4 (the updater) | 39 | 0 | 39 |

- **W2:** three in `app.rs` that checked Tauri's own pages and the development switches, the three tests of the dialog queue in `dialogs.rs`, and all of `tests/lockdown.rs`, which `desktop/shell/lockdown` replaces.
- **W4:** the 39 tests of `update_cache.rs`, `update_net.rs` and `update_policy.rs`; `desktop/shell/update/TESTS.md` has them with what the port added.
- **What a test cannot show** is in the smoke (`scripts/smoke.sh`), which drives a development build against the stand-in: the Tauri smoke's checks and the spike's S1 to S3.

## How to run them

From `desktop/shell`, after `bash wails/fork.sh` once (the module's Wails `replace` needs `.wails/`), with Go on the PATH:

```
go test -race ./...                       # the core, the app, the dialogs, the lockdown test and the updater
go test -race -tags dev ./app ./update    # the development build's switches and folders
CGO_ENABLED=0 go test ./filename ./nav ./deeplink ./outside ./downloads ./menuspec ./datadir ./keychain ./launch ./dialogs ./lockdown
go vet ./... && go vet -tags dev ./app ./update
gofmt -l $(git ls-files '*.go')   # not `gofmt -l .`: that walks the generated .wails/ copy
GOOS=windows CGO_ENABLED=0 go build ./...
GOOS=linux CGO_ENABLED=0 go vet ./filename ./nav ./deeplink ./outside ./downloads ./menuspec ./datadir ./keychain ./launch
```

- **Race detector:** `-race` needs cgo on macOS, so the race run uses cgo. The core packages also pass with `CGO_ENABLED=0`; the keychain then has no Security.framework and answers "unavailable", which the rules handle safely.
- **`CGO_ENABLED=0 go test ./...` on macOS:** it fails in `app`, `cmd/scriobh-desktop` and `cmd/spike`, because Wails refuses to build there without cgo (`internal/buildguard`).
- **`make desktop-go-test`** at the root runs the vet, both race runs and the Windows build, with the cgo deployment target set to macOS 13.0 (without it the linker warns that Wails' Objective-C objects say a newer macOS). **`make desktop-go-smoke`** runs the smoke (it opens a window).
- **Test programs:** `launch` builds the stand-in (`desktop/testdata/standin`) and the production server (`go build -trimpath -tags prod -ldflags "-s -w …" ./cmd/scriobh`, as `desktop/scripts/sidecar.sh` does) from the repository's root module, once per run. A build that fails fails the tests: they never skip.
  - `SCRIOBH_REAL_SERVER` may name a server built already. It must then exist.
- **The root module's `internal/repocheck`:** it skips the generated `desktop/shell/.wails/` copy (it used to read Wails' own examples and tests there), so it passes with the copy present, and so do `internal/shortcuts` and its drift test.
- **Data folders:** every launch in the tests has a data folder of its own under the test's temporary directory, never the real one.

## The table

| # | Rust file | Rust test | Go replacement | Note |
| --- | --- | --- | --- | --- |
| 1 | `src/app.rs` | `a_refused_address_is_explained_by_what_happened` | `launch` TestARefusedAddressIsExplainedByWhatHappened | From app.rs refusal_text; still checks desktop/ui/error.js has words for each kind. |
| 2 | `src/app.rs` | `zoom_moves_in_tenths_and_stays_in_range` | `menuspec` TestZoomMovesInTenthsAndStaysInRange | From app.rs next_zoom. |
| 3 | `src/app.rs` | `a_page_title_becomes_a_plain_window_title` | `nav` TestAPageTitleBecomesAPlainWindowTitle | From app.rs window_title. |
| 4 | `src/app.rs` | `the_error_address_carries_text_only` | `dialogs` TestTheErrorQuestionCarriesPlainTextOnly | There is no error page and no address (decision 6). What replaces it: the native question carries the server's last lines as plain text only, cut from the front, with no control or bidi character. |
| 5 | `src/app.rs` | `the_tail_is_cut_from_the_front_on_a_character_boundary` | `launch` TestTheTailIsCutFromTheFrontOnACharacterBoundary | From app.rs last_bytes; also the exit texts. |
| 6 | `src/app.rs` | `only_the_shells_own_origin_counts_as_its_page` | `lockdown` TestNoServiceIsBoundAndTheAssetServerAnswersNothing | The Go shell has no page of its own for a link to reach: no HTML, script or style in its tree, and Wails' asset server answers every request with 403 (smoke 4b sees it). |
| 7 | `src/app.rs` | `a_development_build_never_defaults_to_the_real_data_folder_or_keychain` | `app` TestADevelopmentBuildNeverDefaultsToTheRealDataFolderOrKeychain (`-tags dev`) and TestAReleaseBuildTakesNoSwitch | The switches are in app/options_dev.go behind the dev build tag. |
| 8 | `src/datadir.rs` | `macos_location` | `datadir` TestMacOSLocation | The rule takes the platform as a parameter, so it runs on every host with / paths (Rust: macOS only). |
| 9 | `src/datadir.rs` | `linux_location` | `datadir` TestLinuxLocation | As above (Rust: Linux only). |
| 10 | `src/datadir.rs` | `windows_location` | `datadir` TestWindowsLocation | Runs on every host; the exact Windows path is asserted on Windows (Rust: Windows only). |
| 11 | `src/datadir.rs` | `state_is_read_from_two_file_names` | `datadir` TestStateIsReadFromTwoFileNames |  |
| 12 | `src/datadir.rs` | `a_data_folder_that_cannot_be_read_is_not_a_first_run` | `datadir` TestADataFolderThatCannotBeReadIsNotAFirstRun | Unix only, as in Rust. |
| 13 | `src/deeplink.rs` | `the_listed_routes_parse` | `deeplink` TestTheListedRoutesParse |  |
| 14 | `src/deeplink.rs` | `hostile_and_malformed_links_name_nothing` | `deeplink` TestHostileAndMalformedLinksNameNothing |  |
| 15 | `src/deeplink.rs` | `a_parsed_route_is_always_one_of_the_shapes` | `deeplink` TestAParsedRouteIsAlwaysOneOfTheShapes |  |
| 16 | `src/deeplink.rs` | `arguments_are_classified_by_shape_alone` | `deeplink` TestArgumentsAreClassifiedByShapeAlone |  |
| 17 | `src/deeplink.rs` | `a_file_name_shown_in_a_notice_is_sanitised_and_short` | `deeplink` TestAFileNameShownInANoticeIsSanitisedAndShort |  |
| 18 | `src/deeplink.rs` | `the_first_meaningful_argument_wins` | `deeplink` TestTheFirstMeaningfulArgumentWins |  |
| 19 | `src/dialogs.rs` | `only_the_explicit_label_of_the_other_button_is_consent` | `outside` TestOnlyTheExplicitLabelOfTheOtherButtonIsConsent | From dialogs.rs is_explicit_other. |
| 20 | `src/dialogs.rs` | `dialogs_run_one_at_a_time_in_request_order` | `dialogs` TestDialogsRunOneAtATimeInRequestOrder | The one queue for every dialog, on every system (Rust queued only on GTK). |
| 21 | `src/dialogs.rs` | `a_callback_that_panics_does_not_stop_the_queue` | `dialogs` TestACallbackThatPanicsDoesNotStopTheQueue |  |
| 22 | `src/dialogs.rs` | `a_callback_may_ask_for_another_dialog` | `dialogs` TestACallbackMayAskForAnotherDialog |  |
| 23 | `src/downloads.rs` | `only_a_few_downloads_are_in_flight_and_a_finished_one_makes_room` | `downloads` TestOnlyAFewDownloadsAreInFlightAndAFinishedOneMakesRoom |  |
| 24 | `src/downloads.rs` | `a_place_is_given_back_on_every_path_that_drops_the_entry` | `downloads` TestAPlaceIsGivenBackOnEveryPathThatDropsTheEntry |  |
| 25 | `src/downloads.rs` | `a_finished_download_is_matched_by_its_path_or_else_by_its_address` | `downloads` TestAFinishedDownloadIsMatchedByItsPathOrElseByItsAddress |  |
| 26 | `src/filename.rs` | `the_superscript_device_names_are_reserved_too` | `filename` TestTheSuperscriptDeviceNamesAreReservedToo |  |
| 27 | `src/filename.rs` | `keeps_an_ordinary_name` | `filename` TestKeepsAnOrdinaryName |  |
| 28 | `src/filename.rs` | `keeps_only_the_last_component` | `filename` TestKeepsOnlyTheLastComponent |  |
| 29 | `src/filename.rs` | `a_name_that_is_only_dots_or_separators_becomes_the_fallback` | `filename` TestANameThatIsOnlyDotsOrSeparatorsBecomesTheFallback |  |
| 30 | `src/filename.rs` | `drops_leading_dots_so_nothing_is_saved_hidden` | `filename` TestDropsLeadingDotsSoNothingIsSavedHidden |  |
| 31 | `src/filename.rs` | `removes_control_and_direction_characters` | `filename` TestRemovesControlAndDirectionCharacters |  |
| 32 | `src/filename.rs` | `replaces_characters_windows_forbids` | `filename` TestReplacesCharactersWindowsForbids |  |
| 33 | `src/filename.rs` | `defuses_reserved_windows_names` | `filename` TestDefusesReservedWindowsNames |  |
| 34 | `src/filename.rs` | `drops_trailing_dots_and_spaces` | `filename` TestDropsTrailingDotsAndSpaces |  |
| 35 | `src/filename.rs` | `cuts_an_overlong_name_and_keeps_the_extension` | `filename` TestCutsAnOverlongNameAndKeepsTheExtension |  |
| 36 | `src/filename.rs` | `the_result_is_always_a_plain_name` | `filename` TestTheResultIsAlwaysAPlainName |  |
| 37 | `src/keychain.rs` | `a_first_run_makes_a_key_stores_it_and_passes_it` | `keychain` TestAFirstRunMakesAKeyStoresItAndPassesIt |  |
| 38 | `src/keychain.rs` | `a_stored_key_is_used_when_there_is_no_key_file` | `keychain` TestAStoredKeyIsUsedWhenThereIsNoKeyFile |  |
| 39 | `src/keychain.rs` | `a_key_file_beats_the_keychain_and_the_person_is_told` | `keychain` TestAKeyFileBeatsTheKeychainAndThePersonIsTold |  |
| 40 | `src/keychain.rs` | `an_existing_key_file_stays_the_key_and_nothing_is_written` | `keychain` TestAnExistingKeyFileStaysTheKeyAndNothingIsWritten |  |
| 41 | `src/keychain.rs` | `data_without_any_key_is_not_given_a_new_keychain_key_silently` | `keychain` TestDataWithoutAnyKeyIsNotGivenANewKeychainKeySilently |  |
| 42 | `src/keychain.rs` | `a_failing_keychain_on_existing_data_is_not_the_same_answer_as_no_keychain` | `keychain` TestAFailingKeychainOnExistingDataIsNotTheSameAnswerAsNoKeychain |  |
| 43 | `src/keychain.rs` | `a_keychain_key_and_a_key_file_together_are_not_silent` | `keychain` TestAKeychainKeyAndAKeyFileTogetherAreNotSilent |  |
| 44 | `src/keychain.rs` | `a_keychain_that_cannot_be_read_stops_the_launch_when_data_has_no_key_file` | `keychain` TestAKeychainThatCannotBeReadStopsTheLaunchWhenDataHasNoKeyFile |  |
| 45 | `src/keychain.rs` | `a_keychain_that_cannot_be_read_is_never_written_and_only_blocks_where_it_must` | `keychain` TestAKeychainThatCannotBeReadIsNeverWrittenAndOnlyBlocksWhereItMust |  |
| 46 | `src/keychain.rs` | `a_data_folder_that_could_not_be_looked_at_stops_the_launch_before_the_keychain_is_asked` | `keychain` TestADataFolderThatCouldNotBeLookedAtStopsTheLaunchBeforeTheKeychainIsAsked |  |
| 47 | `src/keychain.rs` | `a_keychain_that_refuses_the_write_leaves_the_key_file_in_use` | `keychain` TestAKeychainThatRefusesTheWriteLeavesTheKeyFileInUse |  |
| 48 | `src/keychain.rs` | `a_keychain_that_forgets_is_not_trusted` | `keychain` TestAKeychainThatForgetsIsNotTrusted |  |
| 49 | `src/keychain.rs` | `a_stored_value_that_is_not_a_key_is_neither_used_nor_replaced` | `keychain` TestAStoredValueThatIsNotAKeyIsNeitherUsedNorReplaced |  |
| 50 | `src/keychain.rs` | `a_failed_or_weak_generator_gives_no_key` | `keychain` TestAFailedOrWeakGeneratorGivesNoKey |  |
| 51 | `src/keychain.rs` | `generated_keys_are_64_hex_characters_and_differ` | `keychain` TestGeneratedKeysAre64HexCharactersAndDiffer |  |
| 52 | `src/keychain.rs` | `real_keychain_round_trip` | `keychain` TestRealKeychainRoundTrip | Opt-in, as in Rust (#[ignore]): SCRIOBH_REAL_KEYCHAIN=1. |
| 53 | `src/launch.rs` | `the_listen_line_is_read_strictly` | `launch` TestTheListenLineIsReadStrictly |  |
| 54 | `src/launch.rs` | `tokens_are_64_hex_characters_and_differ` | `launch` TestTokensAre64HexCharactersAndDiffer |  |
| 55 | `src/launch.rs` | `the_proof_is_the_one_the_server_makes` | `launch` TestTheProofIsTheOneTheServerMakes |  |
| 56 | `src/launch.rs` | `only_exactly_one_right_proof_is_accepted` | `launch` TestOnlyExactlyOneRightProofIsAccepted |  |
| 57 | `src/launch.rs` | `the_shell_key_is_the_one_the_server_derives` | `launch` TestTheShellKeyIsTheOneTheServerDerives |  |
| 58 | `src/launch.rs` | `save_now_and_its_status_are_asked_with_the_key_and_read_strictly` | `launch` TestSaveNowAndItsStatusAreAskedWithTheKeyAndReadStrictly |  |
| 59 | `src/launch.rs` | `a_look_at_the_head_stops_at_the_end_of_the_head` | `launch` TestALookAtTheHeadStopsAtTheEndOfTheHead |  |
| 60 | `src/launch.rs` | `the_child_environment_is_the_contracts_and_drops_inherited_settings` | `launch` TestTheChildEnvironmentIsTheContractsAndDropsInheritedSettings |  |
| 61 | `src/launch.rs` | `the_tail_keeps_the_last_lines_and_cuts_long_ones` | `launch` TestTheTailKeepsTheLastLinesAndCutsLongOnes |  |
| 62 | `src/launch.rs` | `secrets_and_control_characters_are_removed_from_what_is_shown` | `launch` TestSecretsAndControlCharactersAreRemovedFromWhatIsShown |  |
| 63 | `src/launch.rs` | `a_line_is_handed_over_whole_and_a_long_one_is_cut_once_and_marked` | `launch` TestALineIsHandedOverWholeAndALongOneIsCutOnceAndMarked |  |
| 64 | `src/launch.rs` | `the_start_of_a_secret_left_at_a_cut_is_removed` | `launch` TestTheStartOfASecretLeftAtACutIsRemoved |  |
| 65 | `src/menu.rs` | `no_accelerator_is_a_chord_the_app_uses` | `menuspec` TestNoAcceleratorIsAChordTheAppUses | Reads internal/shortcuts.DesktopChords() directly, not APP_CHORDS; the full screen chords are checked too. |
| 66 | `src/menu.rs` | `accelerators_are_unique` | `menuspec` TestAcceleratorsAreUnique | The full screen chords are counted too. |
| 67 | `src/nav.rs` | `a_mail_link_loses_the_parameters_that_attach_files` | `nav` TestAMailLinkLosesTheParametersThatAttachFiles |  |
| 68 | `src/nav.rs` | `the_app_origin_is_127_0_0_1_only` | `nav` TestTheAppOriginIs127001Only |  |
| 69 | `src/nav.rs` | `another_port_host_or_scheme_is_not_the_app` | `nav` TestAnotherPortHostOrSchemeIsNotTheApp |  |
| 70 | `src/nav.rs` | `the_url_parser_normalises_odd_loopback_spellings_to_the_same_host` | `nav` TestTheURLParserNormalisesOddLoopbackSpellingsToTheSameHost |  |
| 71 | `src/nav.rs` | `web_and_mail_links_are_offered_and_never_loaded` | `nav` TestWebAndMailLinksAreOfferedAndNeverLoaded |  |
| 72 | `src/nav.rs` | `everything_else_is_dropped` | `nav` TestEverythingElseIsDropped |  |
| 73 | `src/nav.rs` | `downloads_come_only_from_the_app_or_its_own_blobs` | `nav` TestDownloadsComeOnlyFromTheAppOrItsOwnBlobs |  |
| 74 | `src/nav.rs` | `the_question_shows_the_real_host` | `nav` TestTheQuestionShowsTheRealHost |  |
| 75 | `src/nav.rs` | `export_goes_to_the_project_being_shown` | `nav` TestExportGoesToTheProjectBeingShown |  |
| 76 | `src/update_cache.rs` | `a_package_and_its_answer_are_kept_and_read_back_whole` | `update/cache` TestAPackageAndItsAnswerAreKeptAndReadBackWhole | Ported in W4 (desktop/shell/update/TESTS.md). |
| 77 | `src/update_cache.rs` | `what_is_cut_short_or_missing_is_not_read` | `update/cache` TestWhatIsCutShortOrMissingIsNotRead | Ported in W4 (desktop/shell/update/TESTS.md). |
| 78 | `src/update_cache.rs` | `a_package_that_cannot_be_kept_leaves_the_one_that_was_waiting` | `update/cache` TestAPackageThatCannotBeKeptLeavesTheOneThatWasWaiting | Ported in W4 (desktop/shell/update/TESTS.md). |
| 79 | `src/update_cache.rs` | `a_store_interrupted_between_its_renames_loses_nothing` | `update/cache` TestAStoreInterruptedBetweenItsRenamesLosesNothing | Ported in W4 (desktop/shell/update/TESTS.md). |
| 80 | `src/update_cache.rs` | `a_failed_store_changes_nothing` | `update/cache` TestAFailedStoreChangesNothing | Ported in W4 (desktop/shell/update/TESTS.md). |
| 81 | `src/update_cache.rs` | `the_files_and_the_folder_are_private` | `update/cache` TestTheFilesAndTheFolderArePrivate | Ported in W4 (desktop/shell/update/TESTS.md). |
| 82 | `src/update_net.rs` | `a_download_within_the_limits_is_returned` | `update/net` TestADownloadWithinTheLimitsIsReturned | Ported in W4 (desktop/shell/update/TESTS.md). |
| 83 | `src/update_net.rs` | `a_package_that_says_it_is_too_big_is_refused_at_once` | `update/net` TestAPackageThatSaysItIsTooBigIsRefusedAtOnce | Ported in W4 (desktop/shell/update/TESTS.md). |
| 84 | `src/update_net.rs` | `a_package_that_grows_past_the_limit_is_abandoned` | `update/net` TestAPackageThatGrowsPastTheLimitIsAbandoned | Ported in W4 (desktop/shell/update/TESTS.md). |
| 85 | `src/update_net.rs` | `a_download_that_stalls_ends_when_the_person_turns_the_switch_off` | `update/net` TestADownloadThatStallsEndsWhenThePersonTurnsTheSwitchOff | Ported in W4 (desktop/shell/update/TESTS.md). |
| 86 | `src/update_net.rs` | `the_watcher_ends_when_the_download_is_dropped_before_it_finishes` | `update/net` TestTheWatcherEndsWhenTheDownloadIsDroppedBeforeItFinishes | Ported in W4 (desktop/shell/update/TESTS.md). |
| 87 | `src/update_net.rs` | `a_failed_download_is_a_failure_and_a_limit_wins_over_it` | `update/net` TestAFailedDownloadIsAFailureAndALimitWinsOverIt | Ported in W4 (desktop/shell/update/TESTS.md). |
| 88 | `src/update_net.rs` | `a_redirect_is_followed_only_over_https_and_only_a_few_times` | `update/net` TestARedirectIsFollowedOnlyOverHttpsAndOnlyAFewTimes | Ported in W4 (desktop/shell/update/TESTS.md). |
| 89 | `src/update_policy.rs` | `only_a_package_that_can_replace_itself_installs` | `update/policy` TestOnlyAPackageThatCanReplaceItselfInstalls | Ported in W4 (desktop/shell/update/TESTS.md). |
| 90 | `src/update_policy.rs` | `consent_is_unasked_until_answered_and_an_answer_is_kept` | `update/policy` TestConsentIsUnaskedUntilAnsweredAndAnAnswerIsKept | Ported in W4 (desktop/shell/update/TESTS.md). |
| 91 | `src/update_policy.rs` | `an_answer_that_cannot_be_kept_is_not_a_yes` | `update/policy` TestAnAnswerThatCannotBeKeptIsNotAYes | Ported in W4 (desktop/shell/update/TESTS.md). |
| 92 | `src/update_policy.rs` | `the_time_of_the_last_attempt_is_a_markers_modification_time` | `update/policy` TestTheTimeOfTheLastAttemptIsAMarkersModificationTime | Ported in W4 (desktop/shell/update/TESTS.md). |
| 93 | `src/update_policy.rs` | `a_failed_install_is_said_once` | `update/policy` TestAFailedInstallIsSaidOnce | Ported in W4 (desktop/shell/update/TESTS.md). |
| 94 | `src/update_policy.rs` | `nothing_is_checked_before_the_question_is_answered_or_after_a_no` | `update/policy` TestNothingIsCheckedBeforeTheQuestionIsAnsweredOrAfterANo | Ported in W4 (desktop/shell/update/TESTS.md). |
| 95 | `src/update_policy.rs` | `after_a_yes_the_first_check_waits_for_the_window_and_the_next_for_a_day` | `update/policy` TestAfterAYesTheFirstCheckWaitsForTheWindowAndTheNextForADay | Ported in W4 (desktop/shell/update/TESTS.md). |
| 96 | `src/update_policy.rs` | `a_start_within_a_day_of_the_last_attempt_does_not_check` | `update/policy` TestAStartWithinADayOfTheLastAttemptDoesNotCheck | Ported in W4 (desktop/shell/update/TESTS.md). |
| 97 | `src/update_policy.rs` | `a_wrong_clock_cannot_silence_checks_for_more_than_a_day` | `update/policy` TestAWrongClockCannotSilenceChecksForMoreThanADay | Ported in W4 (desktop/shell/update/TESTS.md). |
| 98 | `src/update_policy.rs` | `the_help_switch_takes_effect_within_a_poll_and_a_no_stops_it_again` | `update/policy` TestTheHelpSwitchTakesEffectWithinAPollAndANoStopsItAgain | Ported in W4 (desktop/shell/update/TESTS.md). |
| 99 | `src/update_policy.rs` | `a_marker_that_cannot_be_written_does_not_make_a_check_every_poll` | `update/policy` TestAMarkerThatCannotBeWrittenDoesNotMakeACheckEveryPoll | Ported in W4 (desktop/shell/update/TESTS.md). |
| 100 | `src/update_policy.rs` | `the_menu_item_says_where_an_update_stands` | `update/policy` TestTheMenuItemSaysWhereAnUpdateStands | Ported in W4 (desktop/shell/update/TESTS.md). |
| 101 | `src/update_policy.rs` | `text_from_the_update_server_is_cut_and_cleaned` | `update/policy` TestTextFromTheUpdateServerIsCutAndCleaned | Ported in W4 (desktop/shell/update/TESTS.md). |
| 102 | `src/update_policy.rs` | `the_committed_configuration_has_no_update_source` | `update/policy` TestAnUnstampedBuildHasNoUpdateSource and `update` TestABuildWithNoEndpointNeverDials | Ported in W4: the Go source is the linker's values, empty unless stamped (desktop/shell/update/TESTS.md). |
| 103 | `src/update_policy.rs` | `a_real_key_and_an_https_address_name_the_host` | `update/policy` TestARealKeyAndAnHttpsAddressNameTheHost | Ported in W4 (desktop/shell/update/TESTS.md). |
| 104 | `src/update_policy.rs` | `placeholders_plain_http_and_missing_parts_are_not_a_source` | `update/policy` TestPlaceholdersPlainHttpAndMissingPartsAreNotASource | Ported in W4 (desktop/shell/update/TESTS.md). |
| 105 | `src/update_policy.rs` | `the_release_page_is_derived_from_the_update_address_and_nothing_else` | `update/policy` TestTheReleasePageIsDerivedFromTheUpdateAddressAndNothingElse | Ported in W4 (desktop/shell/update/TESTS.md). |
| 106 | `src/update_policy.rs` | `the_app_is_found_from_its_program_and_judged_by_where_it_is` | `update/policy` TestTheAppIsFoundFromItsProgramAndJudgedByWhereItIs | Ported in W4 (desktop/shell/update/TESTS.md). |
| 107 | `src/update_policy.rs` | `the_wait_for_the_pages_ends_on_their_answers_or_on_the_limit` | `update/policy` TestTheWaitForThePagesEndsOnTheirAnswersOrOnTheLimit | Ported in W4 (desktop/shell/update/TESTS.md). |
| 108 | `src/update_policy.rs` | `the_restart_question_explains_the_macos_keychain_prompt_only_on_a_mac` | `update/policy` TestTheRestartQuestionExplainsTheMacosKeychainPromptOnlyOnAMac | Ported in W4 (desktop/shell/update/TESTS.md). |
| 109 | `src/update_policy.rs` | `the_first_question_says_what_is_asked_of_whom_and_exactly_what_is_revealed` | `update/policy` TestTheFirstQuestionSaysWhatIsAskedOfWhomAndExactlyWhatIsRevealed | Ported in W4 (desktop/shell/update/TESTS.md). |
| 110 | `src/update_policy.rs` | `a_package_may_only_come_from_the_projects_own_release_at_its_tag` | `update/policy` TestAPackageMayOnlyComeFromTheProjectsOwnReleaseAtItsTag | Ported in W4 (desktop/shell/update/TESTS.md). |
| 111 | `src/update_policy.rs` | `switching_off_that_cannot_be_done_is_an_error_not_a_success` | `update/policy` TestSwitchingOffThatCannotBeDoneIsAnErrorNotASuccess | Ported in W4 (desktop/shell/update/TESTS.md). |
| 112 | `src/update_policy.rs` | `the_appimage_must_be_a_file_this_person_can_replace` | `update/policy` TestTheAppimageMustBeAFileThisPersonCanReplace | Ported in W4 (desktop/shell/update/TESTS.md). |
| 113 | `src/update_policy.rs` | `the_question_waits_for_a_page_with_no_place_to_type` | `update/policy` TestTheQuestionWaitsForAPageWithNoPlaceToType | Ported in W4 (desktop/shell/update/TESTS.md). |
| 114 | `src/update_policy.rs` | `what_is_not_confirmed_saved_is_told_to_the_person` | `update/policy` TestWhatIsNotConfirmedSavedIsToldToThePerson | Ported in W4 (desktop/shell/update/TESTS.md). |
| 115 | `tests/launch.rs` | `a_launch_follows_the_contract_and_a_quit_is_clean` | `launch` TestALaunchFollowsTheContractAndAQuitIsClean |  |
| 116 | `tests/launch.rs` | `without_a_key_the_variable_is_absent_not_empty` | `launch` TestWithoutAKeyTheVariableIsAbsentNotEmpty |  |
| 117 | `tests/launch.rs` | `a_second_server_on_the_same_data_reports_already_running` | `launch` TestASecondServerOnTheSameDataReportsAlreadyRunning |  |
| 118 | `tests/launch.rs` | `a_server_that_never_prints_its_address_times_out_with_its_last_words` | `launch` TestAServerThatNeverPrintsItsAddressTimesOutWithItsLastWords |  |
| 119 | `tests/launch.rs` | `a_server_that_listens_but_is_never_healthy_times_out` | `launch` TestAServerThatListensButIsNeverHealthyTimesOut |  |
| 120 | `tests/launch.rs` | `a_server_that_dies_at_once_gives_its_status_and_its_last_lines` | `launch` TestAServerThatDiesAtOnceGivesItsStatusAndItsLastLines |  |
| 121 | `tests/launch.rs` | `a_server_that_prints_the_token_or_the_key_does_not_get_them_shown` | `launch` TestAServerThatPrintsTheTokenOrTheKeyDoesNotGetThemShown |  |
| 122 | `tests/launch.rs` | `a_server_that_ignores_the_request_is_killed_after_the_grace_period` | `launch` TestAServerThatIgnoresTheRequestIsKilledAfterTheGracePeriod | Unix only, as in Rust. |
| 123 | `tests/launch.rs` | `a_server_is_not_left_behind_when_its_handle_is_dropped` | `launch` TestAServerIsNotLeftBehindWhenItsHandleIsClosed | Go has no destructor: Close is the drop. |
| 124 | `tests/launch.rs` | `a_program_that_is_not_there_is_a_spawn_error` | `launch` TestAProgramThatIsNotThereIsASpawnError |  |
| 125 | `tests/launch.rs` | `a_crash_after_start_is_seen_with_its_last_line` | `launch` TestACrashAfterStartIsSeenWithItsLastLine |  |
| 126 | `tests/launch.rs` | `the_stand_in_answers_only_to_its_own_address_and_has_no_lockout` | `launch` TestTheStandInAnswersOnlyToItsOwnAddressAndHasNoLockout |  |
| 127 | `tests/launch.rs` | `the_stand_in_stops_by_itself_when_its_standard_input_closes` | `launch` TestTheStandInStopsByItselfWhenItsStandardInputCloses |  |
| 128 | `tests/launch.rs` | `the_stand_in_ignores_a_standard_input_that_is_not_a_pipe` | `launch` TestTheStandInIgnoresAStandardInputThatIsNotAPipe | Unix only, as in Rust. |
| 129 | `tests/launch.rs` | `the_stand_in_comes_back_on_the_port_it_had` | `launch` TestTheStandInComesBackOnThePortItHad |  |
| 130 | `tests/launch.rs` | `a_program_that_answers_healthz_without_the_proof_is_not_sent_the_token` | `launch` TestAProgramThatAnswersHealthzWithoutTheProofIsNotSentTheToken |  |
| 131 | `tests/launch.rs` | `the_token_is_not_sent_to_a_program_that_took_the_port_after_the_first_look` | `launch` TestTheTokenIsNotSentToAProgramThatTookThePortAfterTheFirstLook |  |
| 132 | `tests/launch.rs` | `the_right_proof_gets_the_address_and_each_challenge_is_new` | `launch` TestTheRightProofGetsTheAddressAndEachChallengeIsNew |  |
| 133 | `tests/lockdown.rs` | `no_capability_grants_anything_or_names_a_remote_origin` | `lockdown` TestNoServiceIsBoundAndTheAssetServerAnswersNothing | No service bound, no raw message handler, the asset server answers 403. |
| 134 | `tests/lockdown.rs` | `the_configuration_exposes_no_api_to_pages_and_declares_no_window` | `lockdown` TestTheWindowLetsNoPageEmitAndDeniesEveryPermission | AllowSimpleEventEmit off, every permission denied, no inspector, no injected script or style, one window made in code with its policy. |
| 135 | `tests/lockdown.rs` | `the_updater_is_configured_for_https_a_signature_and_no_downgrade` | `lockdown` TestTheUpdaterIsGivenOnlyTheBuildsConfiguration | https, the signature and the version are the updater's own rules (update/policy, update/net, W4); this pins that the source is the linker's values only, and that the build script stamps none unless given an https address. |
| 136 | `tests/lockdown.rs` | `the_shell_registers_no_command_injects_no_script_and_serves_no_protocol` | `lockdown` TestTheShellRunsNoScriptInAPageAndShowsDialogsOnlyThroughTheQueue | No ExecJS, no event sent to a page, no protocol; dialogs only through the queue; the webview callbacks never wait. |
| 137 | `tests/lockdown.rs` | `the_shell_depends_on_no_plugin_that_talks_to_pages` | `lockdown` TestTheShellDependsOnNothingNewAndWailsCarriesOnlyTheReviewedPatches | The module's direct dependencies, Wails v3.1.0 by its tree hash, and the six patches. |
| 138 | `tests/lockdown.rs` | `the_shells_own_page_has_no_inline_script_or_style_and_loads_nothing_from_elsewhere` | `lockdown` TestNoServiceIsBoundAndTheAssetServerAnswersNothing | There is no page of the shell's own at all. |
| 139 | `tests/lockdown.rs` | `the_server_binary_and_keys_are_not_in_the_repository` | `lockdown` TestTheServerBinaryAndKeysAreNotInTheRepository |  |
| 140 | `tests/lockdown.rs` | `every_error_kind_the_shell_asks_for_is_in_the_error_page` | `dialogs` TestEveryErrorKindTheShellAsksForHasItsWords | Every kind the app asks the error question for has words, and they are desktop/ui/error.js's. |
| 141 | `tests/lockdown.rs` | `a_package_is_installed_by_one_call_that_needs_the_proof_and_by_nothing_else` | `lockdown` TestAPackageIsInstalledByOneCallThatNeedsThePermit and TestTheServerIsStoppedBeforeEveryRestart | install.Package and policy.NewInstallPermit are each called once, in update/updater.go; the restart's order; the server stopped before every restart. |
| 142 | `tests/lockdown.rs` | `no_code_path_reads_an_update_source_from_anywhere_but_the_configuration` | `lockdown` TestTheUpdaterIsGivenOnlyTheBuildsConfiguration | update.New is called once, with update.BuildConfig() only. The network rules in one place and the environment read in one file stay update's own test (TestTheNetworkRulesLiveInOnePlaceAndNothingReadsAnUpdateSourceFromOutside). |
| 143 | `tests/lockdown.rs` | `a_release_build_has_no_switch_that_starts_or_answers_an_update` | `lockdown` TestAReleaseBuildHasNoDevelopmentSwitch | Asks go list which files a release build (-tags production) takes; build-macos.sh also checks the built shell's strings. |
| 144 | `tests/lockdown.rs` | `the_daily_check_and_the_background_download_show_nothing_and_take_no_focus` | `lockdown` TestTheBackgroundCheckShowsNothingAndTakesNoFocus |  |
| 145 | `tests/lockdown.rs` | `the_public_update_key_is_committed_and_is_a_public_key` | `lockdown` TestThePublicUpdateKeyIsCommittedAndIsAPublicKey |  |
| 146 | `tests/lockdown.rs` | `a_new_dialog_backend_is_reviewed_before_it_can_answer_the_first_question` | `lockdown` TestANewDialogBackendIsReviewedBeforeItCanAnswerTheFirstQuestion | One backend, Wails' own dialogs, whose answer can only be a pressed button's label. |
| 147 | `tests/real_server.rs` | `real_server_follows_the_current_contract` | `launch` TestRealServerFollowsTheCurrentContract | Against the production server built from this tree; never skipped. |
| 148 | `tests/real_server.rs` | `real_server_exits_by_itself_when_its_standard_input_closes` | `launch` TestRealServerExitsByItselfWhenItsStandardInputCloses | Against the production server built from this tree; never skipped. |
| 149 | `tests/real_server.rs` | `real_server_stops_cleanly_when_its_input_output_and_error_all_lose_their_reader` | `launch` TestRealServerStopsCleanlyWhenItsInputOutputAndErrorAllLoseTheirReader | Against the production server built from this tree; never skipped. |
| 150 | `tests/real_server.rs` | `real_server_comes_back_on_the_same_port_and_a_second_one_is_already_running` | `launch` TestRealServerComesBackOnTheSamePortAndASecondOneIsAlreadyRunning | Against the production server built from this tree; never skipped. |
| 151 | `tests/real_server.rs` | `the_shell_environment_names_are_the_ones_the_real_server_accepts` | `launch` TestTheShellEnvironmentNamesAreTheOnesTheRealServerAccepts | Against the production server built from this tree; never skipped. |
| 152 | `tests/real_server.rs` | `real_server_answers_save_now_to_the_shells_key_and_to_nothing_else` | `launch` TestRealServerAnswersSaveNowToTheShellsKeyAndToNothingElse | Against the production server built from this tree; never skipped. |
| 153 | `tests/review_args.rs` | `a_launch_argument_that_is_not_utf8_does_not_panic` | `deeplink` TestALaunchArgumentThatIsNotUTF8DoesNotPanic | The shell's part (dropping the argument, then classifying what is left), asked directly. The Rust test starts the shell binary; that run comes back with the window (W2). |
| 154 | `tests/review_launch.rs` | `a_child_that_has_exited_is_not_ready_because_something_else_answers_healthz` | `launch` TestAChildThatHasExitedIsNotReadyBecauseSomethingElseAnswersHealthz | Unix only, as in Rust. |
| 155 | `tests/review_launch.rs` | `a_secret_that_straddles_the_line_limit_is_still_removed_from_the_tail` | `launch` TestASecretThatStraddlesTheLineLimitIsStillRemovedFromTheTail | Unix only, as in Rust. |
| 156 | `tests/trickle.rs` | `a_trickling_answer_is_cut_off_at_the_deadline` | `launch` TestATricklingAnswerIsCutOffAtTheDeadline |  |

## Go tests with no Rust test of their own

These cover code the Rust shell had in `app.rs` without a test, and what is new in the Go stores.

| Go package | Go test | What it adds |
| --- | --- | --- |
| `datadir` | TestANoticeIsSaidOnce | app.rs tell_once: the empty marker files. |
| `datadir` | TestTheShellAndTheServerAgreeOnTheDataDirectory | The shell's data folder is the server's (internal/config.DesktopDataDir) wherever that is an absolute path. |
| `datadir` | TestTheShellsOwnFolderIsWhereTheTauriShellKeptIt | app.rs own_dir: the Tauri folders for app.scriobh (dirs 7, Tauri 2.12), so markers and consent carry over. |
| `downloads` | TestThePrivateFolderIsPrivateAndEmptiedWhole | app.rs private_dir, clear_downloads and move_file. |
| `keychain` | TestS7 | S7, run by hand (below). |
| `keychain` | TestTheSaidOnceMarkersKeepTheirNames | The marker names of app.rs tell_once. |
| `keychain` | TestTheSecretServiceSessionAgreesOnAKeyAndRoundTrips | The Linux backend's Diffie-Hellman session crypto, on any host. |
| `keychain` | TestTheWindowsPasswordIsUTF16LittleEndianAndReadStrictly | The Windows backend's target name and UTF-16LE blob, on any host. |
| `launch` | TestSaveAnswersAreIntegersOfTheRightSize | The strict reading serde_json gave save-now and save-status, case by case. |
| `nav` | TestTheParserGivesTheFormABrowserGives | The WHATWG-style parse nav's rules are written against. |
| `outside` | TestOutsideAddressesAreOfferedCleanedAndOpenedOnlyOnAYes | app.rs offer_outside, which had no test. |

## The window's port and the socket (docs/plans/DESKTOP-IPC.md, stage 1)

The server's window port now answers only the launch token's holder, and the server also listens on a socket. The shell reads `SOCKET <path>` after `LISTEN`, asks `/healthz` (with the challenge) over the socket, proves whoever holds the window's port over TCP with its own fresh challenge before the window is given its address and again in `StartURL`, and sends save-now and save-status over the socket only. The Rust tests that asked the port these things (`tests/launch.rs`, `tests/real_server.rs`) keep their rows above; their Go replacements were changed as follows.

| Go package | Go test | What changed or was added |
| --- | --- | --- |
| `launch` | TestTheSocketLineIsRequired | New. `ParseSocket` takes the rest of the line (the macOS data folder has a space), only an absolute path, no control character; a server that prints `LISTEN` and never `SOCKET` (the stand-in's `no-socket` mode) is not called ready. |
| `launch` | TestSaveNowAndItsStatusAreAskedWithTheKeyAndReadStrictly, TestSaveAnswersAreIntegersOfTheRightSize | The canned server is a socket; the request carries `Host: localhost`. |
| `launch` | TestRealServerFollowsTheCurrentContract | The real server's `desktop/socket` names the socket of its `SOCKET` line; plain `/healthz` is 200 over the socket and 404 on the port; the socket refuses pages, the start address and sign-in; the port refuses REST without the launch cookie; the Host check with the challenge. |
| `launch` | TestRealServerAnswersSaveNowToTheShellsKeyAndToNothingElse | Over the socket (`ShellAccess` gives the socket and the key); the port answers a bare save-status as an unknown address. |
| `launch` | TestASecondServerOnTheSameDataReportsAlreadyRunning, TestTheStandInAnswersOnlyToItsOwnAddressAndHasNoLockout | The first server's socket still answers; the stand-in has the port check (plain `/healthz` 404 on the port, 200 with the challenge and over the socket). |
| `lockdown` | TestTheShellsKeyGoesOnlyOverTheSocketAndThePortIsAskedOnlyForItsProof | New. The shell's key header is sent by `shellCall` alone, over the socket; the launch asks the window's port nothing but `/healthz` with a fresh challenge. |

**The stand-in** (`desktop/testdata/standin`, in the root module) listens on a socket as the server does and prints `SOCKET`; it has the server's port check (the start address, the launch cookie, `/healthz` with a challenge, and its own `/standin/` routes, which the Tauri shell's tests reach on the port), counts its refusals (`/standin/refusals`) and writes each to standard error. Its proof modes are the port's; the socket always proves itself.

**The smoke** (`scripts/smoke.sh`) asks the stand-in over its socket (`/standin/seen`, the expected download bytes), checks that the port answers a program without the cookie nothing, and requires that the whole window session of sections 1 to 4b caused no refusal but the smoke's own two. Section 11 is new: the development build of the real server as the sidecar, the profile made first by hand, then a window session of eight pages, signed in through the embedded issuer; from outside, lsof sees one TCP listener on 127.0.0.1 and the socket; and the server's count of the port check's refusals at its stop is 0. The first run of section 11 found 53 refusals, all the service worker's precache, which asked with `credentials: "omit"`; the worker now asks with the page's credentials.

## S7: the keychain both ways on macOS

The question: does the Go store read an item keyring 4.2 wrote, and does keyring 4.2 read one the Go store wrote? Both ways were checked on macOS 26.6 on 2026-11-30, with throwaway service names. The app's own item (service `Scriobh`) was not touched.

**The Rust side** is a throwaway program in a scratch folder, `<scratch>/s7`, not committed:
- `Cargo.toml` asks for `keyring = "=4.2.0"`, and `desktop/src-tauri/Cargo.lock` is copied in, so the build resolved the same crates: `keyring` 4.2.0, `keyring-core` 1.0.1, `apple-native-keyring-store` 1.0.2, `security-framework` 3.7.0 and `security-framework-sys` 2.17.0.
- Its `main.rs` calls `keyring::Entry::new(service, "instance-secret-key")`, then `set_password`, `get_password` or `delete_credential`, the same calls `keychain.rs` makes.
- It refuses any service that is `Scriobh` or does not start with `Scriobh S7 `.

**The Go side** is `TestS7` in `keychain/s7_darwin_test.go`, built once into one test binary, so the same program did every step. It does nothing unless `SCRIOBH_S7_SERVICE` is set.

```
cd <scratch>/s7 && cargo build --offline           # the keyring 4.2 program
go test -c -o <scratch>/s7/keychain.test ./keychain  # from desktop/shell

# 1. keyring writes; Go reads
./target/debug/s7 write "Scriobh S7 rust-<n>" <64 hex>
SCRIOBH_S7_SERVICE="Scriobh S7 rust-<n>" SCRIOBH_S7_ACTION=read SCRIOBH_S7_VALUE=<same> SCRIOBH_S7_ASK=0 ./keychain.test -test.run '^TestS7$'
SCRIOBH_S7_SERVICE="Scriobh S7 rust-<n>" SCRIOBH_S7_ACTION=read SCRIOBH_S7_VALUE=<same> ./keychain.test -test.run '^TestS7$'

# 2. Go writes; keyring reads
SCRIOBH_S7_SERVICE="Scriobh S7 go-<n>" SCRIOBH_S7_ACTION=write SCRIOBH_S7_VALUE=<64 hex> ./keychain.test -test.run '^TestS7$'
./target/debug/s7 read "Scriobh S7 go-<n>"

# 3. each program deletes its own item; both are gone
./target/debug/s7 delete "Scriobh S7 rust-<n>"
SCRIOBH_S7_SERVICE="Scriobh S7 go-<n>" SCRIOBH_S7_ACTION=delete SCRIOBH_S7_ASK=0 ./keychain.test -test.run '^TestS7$'
./target/debug/s7 read "Scriobh S7 rust-<n>"; ./target/debug/s7 read "Scriobh S7 go-<n>"   # both: NoEntry
```

**What happened** (the screen was not watched; this is what the programs reported):
1. **keyring wrote; Go read it.**
   - The first read ran with the keychain's questions turned off (`SCRIOBH_S7_ASK=0`, which calls `SecKeychainSetUserInteractionAllowed(false)`). It was refused with `errSecAuthFailed` (-25293). That is what a read gets when macOS would have to ask: the item's access list trusts only the program that made it.
   - The second read ran with questions allowed, under a 75-second limit. It returned after about 6 seconds with exactly the 64 characters keyring had written. **PASS.**
2. **Go wrote; keyring read it.**
   - The Go store read back its own item with questions off, so the program that made an item is not asked.
   - The keyring program then read it, also returning after about 6 seconds, with exactly the value the Go store wrote. **PASS.**
3. **Clean-up:** each program deleted its own item. The Go delete ran with questions off, so it needed none; the keyring delete returned at once. A read of either name afterwards gave `NoEntry`. **PASS.**

**What this means for the switch:** a program other than the one that wrote the item has to be let in, so the installed app's first launch of the Go shell will ask once for the keychain, as the build plan expects. It must be allowed. A keychain that is refused while the data folder has data and no key file stops the launch (`KeychainBlocksStart`). It never makes a new key.

## Where the Go differs from the Rust

- **Addresses are read as a browser reads them.** The Rust rules ran on the `url` crate (the WHATWG URL standard); Go's `net/url` keeps what it is given. So `nav.Parse` makes the canonical form first:
  - lower-case scheme and host, and the IPv4 spellings `0x7f.1` and `2130706433`;
  - an international host in its `xn--` form (UTS 46 through `golang.org/x/net/idna`);
  - the default port dropped, dot segments removed, and anything outside printable ASCII percent-encoded.

  A few addresses a browser accepts are refused here (`http:example.com` with no slashes, a malformed host). Every rule treats a refusal as "not the app, not offered", which is the safe side.
- **No destructor.** A `launch.Running` must be closed (`Close`, a `defer`) where Rust killed the child when its handle was dropped.
- **No wiping.** Go strings cannot be wiped, so the token and the key are not zeroed when they are no longer used (Rust held them in `Zeroizing` buffers).
- **The error window becomes a native question** (decision 6). So `percent_encode` and `is_shell_page` have no Go counterpart: their rows name what replaces them, the question's plain text and the shell having no page at all.
- **The data folder rule is the server's own function** (`internal/config.DesktopDataDir`), with the Rust shell's extra rule that a path that is not absolute gives no folder. One difference comes with it: the server trims spaces around the variables and the Rust shell did not.
- **Proofs come from the server's own code.** The `/healthz` proof is computed by `internal/desktopidp` (`NewLaunch(token).Proof`). The shell key uses its label, `desktopidp.ShellKeyLabel`. Both test vectors the Rust held pass.
- **The macOS keychain** uses the same legacy Security.framework calls keyring 4.2 makes, through cgo:
  - `SecKeychainCopyDomainDefault`, `SecKeychainFindGenericPassword`, `SecKeychainAddGenericPassword` and `SecKeychainItemModifyAttributesAndData`, in the user's default keychain, with no access object.
  - One difference: on a rewrite, the Go store finds the item without reading its password first, so a rewrite asks one question fewer.
- **The Linux store** speaks the Secret Service over `godbus`:
  - the same Diffie-Hellman session (`dh-ietf1024-sha256-aes128-cbc-pkcs7`);
  - the attributes `service` and `username`, the label `keyring:instance-secret-key@<service>`, the content type `application/octet-stream`, and the `default` alias.

## Not verified

- **The Windows store** (`danieljoos/wincred`, target `instance-secret-key.<service>`, Enterprise, UTF-16LE) compiles (`GOOS=windows`) and its encoding is tested on macOS. It has not run against a Credential Manager.
- **The Linux Secret Service store** compiles (`GOOS=linux`, `GOOS=freebsd`) and its session crypto is tested on macOS. It has not run against a Secret Service daemon.
- **The socket on Windows and Linux.** The launch dials `unix` on every system; it ran on macOS only.
- **Every `launch` test ran on macOS only.** The Windows `CREATE_NO_WINDOW` flag, and stopping on Windows (closing standard input, no `SIGTERM`), compile but have not run.
- **The Windows known-folder lookup for the shell's own folder** (`FOLDERID_LocalAppData`) compiles but has not run.
- **`review_args`:** the Rust test started the shell binary with a non-UTF-8 argument. The Go test asks the shell's part directly; the smoke (section 2) hands a non-UTF-8 argument to a second launch of the development build and checks that it exits cleanly and the app keeps running.
