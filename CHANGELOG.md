# Changelog

## [0.5.0](https://github.com/lukassto/zaslon/compare/v0.4.1...v0.5.0) (2026-12-22)


### Features

* **grant:** scoped, time-limited owner grants for repo files ([#144](https://github.com/lukassto/zaslon/issues/144)) ([7598cb7](https://github.com/lukassto/zaslon/commit/7598cb70fbb5e690b2f4d2d300d20ac1b603e835))
* **taint:** let a session's taint decay after a quiet period ([#133](https://github.com/lukassto/zaslon/issues/133)) ([d348ad8](https://github.com/lukassto/zaslon/commit/d348ad81f698132ec0b50767bc8473d8887075f7))
* **taint:** show which session is blocked and how to lift it ([#143](https://github.com/lukassto/zaslon/issues/143)) ([7a228e9](https://github.com/lukassto/zaslon/commit/7a228e9b2d65b8d202e9b5e5f7e1d1f0cac950bf))


### Bug fixes

* **hook:** name the part and the value that caused a denial ([#131](https://github.com/lukassto/zaslon/issues/131)) ([ba68c97](https://github.com/lukassto/zaslon/commit/ba68c97a6bbeb7628b3729bd77f78701075041db))
* **policy:** guard every write to CI configuration files the same way ([#138](https://github.com/lukassto/zaslon/issues/138)) ([9696cfa](https://github.com/lukassto/zaslon/commit/9696cfa0b1a4226d89ee8ca029032d813c1f83f3))
* **policy:** let a pipeline that prints only variable names pass ([#135](https://github.com/lukassto/zaslon/issues/135)) ([f004438](https://github.com/lukassto/zaslon/commit/f00443838e6b99e8f452d68467765d4ae37d5c9d))
* **policy:** let interpreter.network match network calls, not helper modules ([#132](https://github.com/lukassto/zaslon/issues/132)) ([652f48f](https://github.com/lukassto/zaslon/commit/652f48fe3690a1bee9b9ea6b40d9102fe0a6a29f))
* **popup:** build on Windows again and give the macOS dry runs room ([#148](https://github.com/lukassto/zaslon/issues/148)) ([42608a6](https://github.com/lukassto/zaslon/commit/42608a67eaf329d13f14aa53d549bb3811ac217e))
* **popup:** keep the popup working after a long sleep or a dead battery ([#139](https://github.com/lukassto/zaslon/issues/139)) ([6007cdb](https://github.com/lukassto/zaslon/commit/6007cdb94662f9a2aa6761b0313629133d8a3cc8))
* **popup:** keep the wait below the host's hook timeout and the reminder alive ([#145](https://github.com/lukassto/zaslon/issues/145)) ([be72684](https://github.com/lukassto/zaslon/commit/be726846357da35ae6766a1ba123668e787a0f95))
* **popup:** open the session's own window instead of the call's folder ([#146](https://github.com/lukassto/zaslon/issues/146)) ([253c26a](https://github.com/lukassto/zaslon/commit/253c26a31f0bc918d02a776eab3e887b6858d32d))
* **popup:** raise the session's VS Code window without a session link by default ([#150](https://github.com/lukassto/zaslon/issues/150)) ([bdee404](https://github.com/lukassto/zaslon/commit/bdee404afd5bb8044c322662980f0b722eb2361c))
* **provenance:** trust values the owner typed in the session ([#130](https://github.com/lukassto/zaslon/issues/130)) ([a4c0de6](https://github.com/lukassto/zaslon/commit/a4c0de69d21cd8884e6b2d28f191b5da8da67460))
* **secrets:** do not fingerprint public values of a dotenv file ([#129](https://github.com/lukassto/zaslon/issues/129)) ([61d81c2](https://github.com/lukassto/zaslon/commit/61d81c217da837c195b48aeb73ee09d3ecb25c90))
* **secrets:** do not fingerprint public values of an environment dump ([#141](https://github.com/lukassto/zaslon/issues/141)) ([2c907f1](https://github.com/lukassto/zaslon/commit/2c907f1cd1cdf94126b4f830e2088bac3ae9be86))
* **secrets:** let the agent read the task output of its own session ([#136](https://github.com/lukassto/zaslon/issues/136)) ([eafa4de](https://github.com/lukassto/zaslon/commit/eafa4de0dc96512bef236a3b0b331a608968732b))
* **secrets:** never record a dotenv value part that the plain rule would not ([#137](https://github.com/lukassto/zaslon/issues/137)) ([f90fee3](https://github.com/lukassto/zaslon/commit/f90fee3f461ad07dca9c181228399bd5ef072e78))
* **shell:** do not read a descriptor duplication such as 2&gt;&1 as a file write ([#140](https://github.com/lukassto/zaslon/issues/140)) ([add598d](https://github.com/lukassto/zaslon/commit/add598d4070464cc9304f4571b3de738d7da1ef1))

## [0.4.1](https://github.com/lukassto/zaslon/compare/v0.4.0...v0.4.1) (2026-12-21)


### Features

* **cli:** calm zaslon update output with a progress bar and notes on request ([#124](https://github.com/lukassto/zaslon/issues/124)) ([0eac45a](https://github.com/lukassto/zaslon/commit/0eac45a7d8ad66c2d1c3108dcfec334390684f55))
* **cli:** step lines for init, uninstall, doctor and popup install ([#125](https://github.com/lukassto/zaslon/issues/125)) ([6bc65ed](https://github.com/lukassto/zaslon/commit/6bc65ed4451c60b86b4ecdd2a7c90d87812f93f2))


### Chores

* release the terminal look as a patch ([#127](https://github.com/lukassto/zaslon/issues/127)) ([a57cde5](https://github.com/lukassto/zaslon/commit/a57cde526b7d429e83972abb297c1c4d2e0d4151))

## [0.4.0](https://github.com/lukassto/zaslon/compare/v0.3.1...v0.4.0) (2026-12-20)


### Features

* **popup:** show a long command as a review summary with the lines that matter ([#117](https://github.com/lukassto/zaslon/issues/117)) ([ea5a3e0](https://github.com/lukassto/zaslon/commit/ea5a3e01917daaa68bd4c2e40ceb45341da84ecb))
* **popup:** Zaslon.app helper so side notifications carry the Zaslon icon ([#118](https://github.com/lukassto/zaslon/issues/118)) ([3c032f6](https://github.com/lukassto/zaslon/commit/3c032f6c4d96578f5ed6226260c315c6d474a4fe))
* **ui:** premium Activity and Sessions pages ([#112](https://github.com/lukassto/zaslon/issues/112)) ([90855de](https://github.com/lukassto/zaslon/commit/90855ded4e706c24ef449dd200e9fff0d8607657))
* **ui:** premium Health and Settings pages, console dock and cleanup ([#115](https://github.com/lukassto/zaslon/issues/115)) ([234c9d7](https://github.com/lukassto/zaslon/commit/234c9d7d4e4169bde78e718099b9c747430be7e8))
* **ui:** premium Learn, Rules and Query pages ([#114](https://github.com/lukassto/zaslon/issues/114)) ([1c53172](https://github.com/lukassto/zaslon/commit/1c53172a0f864b735fd140d3c938dc3824f28337))
* **ui:** premium Overview and Approvals pages ([#113](https://github.com/lukassto/zaslon/issues/113)) ([1929b5e](https://github.com/lukassto/zaslon/commit/1929b5e2f1fab4e540b1fdcc7e4a65ea5c4d9a69))
* **ui:** premium tokens, shell and button ([#111](https://github.com/lukassto/zaslon/issues/111)) ([3e10e9d](https://github.com/lukassto/zaslon/commit/3e10e9de03ac22a99b1d179098429df16019c9fa))
* **ui:** trust hosts and release sessions from a tabbed approvals page ([#109](https://github.com/lukassto/zaslon/issues/109)) ([2f29822](https://github.com/lukassto/zaslon/commit/2f298225b2014a8709642b30bb0ff0b26c6387f9))
* **ui:** white logo, a favicon and the title Zaslon Dashboard ([#108](https://github.com/lukassto/zaslon/issues/108)) ([ba99d49](https://github.com/lukassto/zaslon/commit/ba99d496dbf0090c7541189f3af6eca28688f5f0))


### Bug fixes

* **policy:** ask before an edit tool changes a path a denied command touched ([#110](https://github.com/lukassto/zaslon/issues/110)) ([e029ae6](https://github.com/lukassto/zaslon/commit/e029ae678f946895f2e5f2602e9ec81cbf2fb57d))
* **policy:** do not read zaslon allow as a call when an inline script only writes it as text ([#116](https://github.com/lukassto/zaslon/issues/116)) ([64ec7ed](https://github.com/lukassto/zaslon/commit/64ec7ede36f9371b68ca91bedc80c22358f2f8e3))
* **popup:** accept a scrolling review box on a screen too low for the grown window ([#122](https://github.com/lukassto/zaslon/issues/122)) ([27b6309](https://github.com/lukassto/zaslon/commit/27b6309e39679fe5d19c3b1cd505a57391c93983))
* **popup:** build the notifier command test only on POSIX hosts ([#120](https://github.com/lukassto/zaslon/issues/120)) ([dd8cd3e](https://github.com/lukassto/zaslon/commit/dd8cd3eb79a241f028b3038c09ea0426426ee33f))

## [0.3.1](https://github.com/lukassto/zaslon/compare/v0.3.0...v0.3.1) (2026-12-18)


### Features

* **hook:** show a short summary of the command instead of the whole command ([#90](https://github.com/lukassto/zaslon/issues/90)) ([5b89820](https://github.com/lukassto/zaslon/commit/5b8982028be8a3170dcb0bdf003ab832da0b718c))
* **popup:** count down in the footer and open the waiting session from the reminder ([#91](https://github.com/lukassto/zaslon/issues/91)) ([e24a78b](https://github.com/lukassto/zaslon/commit/e24a78b3d5dc825c57d34fdddef4b618fe6f5374))
* **popup:** show the arming delay as a line that draws around Allow once ([#107](https://github.com/lukassto/zaslon/issues/107)) ([bac70a3](https://github.com/lukassto/zaslon/commit/bac70a33de5a9649387dade09d820e5848162844))
* **taint:** let the person name trusted hosts whose fetches do not taint a session ([#104](https://github.com/lukassto/zaslon/issues/104)) ([f05fcb9](https://github.com/lukassto/zaslon/commit/f05fcb9cf29a7db8a9759c9a9f5ad434fe234e0a))


### Bug fixes

* **ci:** let the version rule judge the version a Release-As footer pins ([#96](https://github.com/lukassto/zaslon/issues/96)) ([ac8aa47](https://github.com/lukassto/zaslon/commit/ac8aa4707a0455f3d24a78c8d9412e819b091dbc))
* **policy:** allow a recursive delete under a required variable ([#87](https://github.com/lukassto/zaslon/issues/87)) ([509ac59](https://github.com/lukassto/zaslon/commit/509ac59e5dfc1fc4f489974eac373d6956e93345))
* **policy:** ask for a literal Bearer or Basic credential on the command line ([#86](https://github.com/lukassto/zaslon/issues/86)) ([3cf3c34](https://github.com/lukassto/zaslon/commit/3cf3c34bc5a0acfff06c5fc9d8cc12a443421b4d))
* **policy:** do not read the arguments of pnpm exec as install sources ([#92](https://github.com/lukassto/zaslon/issues/92)) ([1b1eae1](https://github.com/lukassto/zaslon/commit/1b1eae1601007daae515c1ebd39873f2f5c919bb))
* **popup:** accept a countdown that is visible for the whole wait in the self test ([#106](https://github.com/lukassto/zaslon/issues/106)) ([d699c73](https://github.com/lukassto/zaslon/commit/d699c7356bceb619157062bac93c6a9422a94139))
* **popup:** call it Zaslon in the notification and the deny message ([#101](https://github.com/lukassto/zaslon/issues/101)) ([95f47bb](https://github.com/lukassto/zaslon/commit/95f47bbe78de3504c9cee92de7a5b8547b1419bb))
* **popup:** check the working directory as a macOS path on every build ([#98](https://github.com/lukassto/zaslon/issues/98)) ([1adc4ee](https://github.com/lukassto/zaslon/commit/1adc4ee347dc88c2c2ef433010c4ec7292f1a31c))
* **popup:** keep parallel permission requests apart ([#93](https://github.com/lukassto/zaslon/issues/93)) ([c2ee4be](https://github.com/lukassto/zaslon/commit/c2ee4befdb37235254492a3eed8b52a3d7ea7c37))
* **popup:** let a project permission cover the repositories inside it ([#102](https://github.com/lukassto/zaslon/issues/102)) ([1cf7f86](https://github.com/lukassto/zaslon/commit/1cf7f86f82e90b15899e3aeb5f69b06d5e3d5ac8))
* **popup:** let the Return key answer nothing by default ([#105](https://github.com/lukassto/zaslon/issues/105)) ([cedced1](https://github.com/lukassto/zaslon/commit/cedced1db9cff27c4af43e160ca6c94481ddca73))
* **secrets:** do not fingerprint plain words of a credential file ([#100](https://github.com/lukassto/zaslon/issues/100)) ([fb286bf](https://github.com/lukassto/zaslon/commit/fb286bfa206234cafe6600ae5d29d7ba0102f286))
* **secrets:** do not read a trailing double star directory glob as a key file ([#99](https://github.com/lukassto/zaslon/issues/99)) ([33e0c5e](https://github.com/lukassto/zaslon/commit/33e0c5e3f1e4cbd016517387313aa8347f6523b1))
* **secrets:** do not treat extension-only globs as key file names ([#89](https://github.com/lukassto/zaslon/issues/89)) ([2451ab7](https://github.com/lukassto/zaslon/commit/2451ab7ef9916ca77067a414c86766fe8b07b389))
* **secrets:** let the agent read the saved tool output of its own session ([#88](https://github.com/lukassto/zaslon/issues/88)) ([97f6820](https://github.com/lukassto/zaslon/commit/97f68203ae3e155d009754bf98c0e8a505edf65c))
* **secrets:** tell how a person releases a session after a secret egress deny ([#103](https://github.com/lukassto/zaslon/issues/103)) ([392c3ff](https://github.com/lukassto/zaslon/commit/392c3ff1f233a9ea7f98b4be8c168e4b28d47151))
* **site:** build the website with a pnpm release that installs ([#83](https://github.com/lukassto/zaslon/issues/83)) ([7039144](https://github.com/lukassto/zaslon/commit/7039144460d0868afa904930e3ad49e2f04f9792))

## [0.3.0](https://github.com/lukassto/zaslon/compare/v0.2.1...v0.3.0) (2026-12-17)


### Features

* **audit:** export a verified audit bundle and verify it offline ([cab7373](https://github.com/lukassto/zaslon/commit/cab7373df7e81ac067983a07366ea376471c0d6e))
* **dashboard:** add the local dashboard with activity, sessions, search, rules, health and settings in English, German and Russian ([cab7373](https://github.com/lukassto/zaslon/commit/cab7373df7e81ac067983a07366ea376471c0d6e))
* **mcp:** add the analyst MCP server for queries, explanations and rule drafts ([cab7373](https://github.com/lukassto/zaslon/commit/cab7373df7e81ac067983a07366ea376471c0d6e))
* **notify:** send remote notifications for waiting asks and a weekly digest ([cab7373](https://github.com/lukassto/zaslon/commit/cab7373df7e81ac067983a07366ea376471c0d6e))
* **popup:** add the permission popup as zaslon popup ([cab7373](https://github.com/lukassto/zaslon/commit/cab7373df7e81ac067983a07366ea376471c0d6e))

## [0.2.1](https://github.com/lukassto/zaslon/compare/v0.2.0...v0.2.1) (2026-12-16)


### Bug fixes

* **hook:** redact tool output when the config is invalid ([#72](https://github.com/lukassto/zaslon/issues/72)) ([abf309c](https://github.com/lukassto/zaslon/commit/abf309cdf2e9a31eefb53ee8bf6c0ffd810c8193))

## [0.2.0](https://github.com/lukassto/zaslon/compare/v0.1.1...v0.2.0) (2026-12-15)


### Features

* **approval:** release a directory or a session for a few hours ([#29](https://github.com/lukassto/zaslon/issues/29)) ([e31c5fb](https://github.com/lukassto/zaslon/commit/e31c5fbafbbfb716bc6bc400b7eab51e0b1be5ff))
* **approval:** watch new approvals during a probation period ([#45](https://github.com/lukassto/zaslon/issues/45)) ([a55e8ed](https://github.com/lukassto/zaslon/commit/a55e8ed88ea6cc3af2a33cb6ba033150544fff95))
* **learn:** suggest classifying a tool the person keeps allowing ([#46](https://github.com/lukassto/zaslon/issues/46)) ([d2cfbbf](https://github.com/lukassto/zaslon/commit/d2cfbbfee74c0a6d32668286338746c4c4559fd4))
* **mcp:** trust an MCP server once ([#36](https://github.com/lukassto/zaslon/issues/36)) ([a9defa6](https://github.com/lukassto/zaslon/commit/a9defa6b4dd0a9e3f0c90dc525e44ab6f811b4fc))
* **policy:** add cloud privilege, home-wide and self-disable rules ([#41](https://github.com/lukassto/zaslon/issues/41)) ([e9e7294](https://github.com/lukassto/zaslon/commit/e9e7294f91022f49f980f44f7e834f8e8de9d7f4))
* **policy:** add generic extension points for policy profiles ([#21](https://github.com/lukassto/zaslon/issues/21)) ([4be718f](https://github.com/lukassto/zaslon/commit/4be718fea0d44e33cf580be465147d5a5ae1cfd4))
* **policy:** analyse manifest, build script and workflow edits ([#44](https://github.com/lukassto/zaslon/issues/44)) ([1479c47](https://github.com/lukassto/zaslon/commit/1479c47af76d0dbfc9ba4cab24ec59bab03c425c))
* **policy:** check planted build hooks, registries and workflow steps in config writes ([#56](https://github.com/lukassto/zaslon/issues/56)) ([98009fe](https://github.com/lukassto/zaslon/commit/98009fe1b0ffd2d8651c93c2a42cd9799cf54cf4))
* **policy:** cover macOS, remote code and cloud destructive commands ([#59](https://github.com/lukassto/zaslon/issues/59)) ([3f0ab33](https://github.com/lukassto/zaslon/commit/3f0ab337c0618df6a034973aac9b703e0afe8ccc))
* **policy:** follow option values and interpreter output ([#37](https://github.com/lukassto/zaslon/issues/37)) ([9892e3b](https://github.com/lukassto/zaslon/commit/9892e3b33f4f90f4d5fa1f840091745a53e19019))
* **presence:** require proof of human presence for approvals and guard changes ([#33](https://github.com/lukassto/zaslon/issues/33)) ([41124b9](https://github.com/lukassto/zaslon/commit/41124b9b6e2ba78f85cd2a52d2c7cf46852b1e43))
* **shell:** read PowerShell and cmd command strings ([#61](https://github.com/lukassto/zaslon/issues/61)) ([3f0032d](https://github.com/lukassto/zaslon/commit/3f0032d09d71cd03f14599fcde8611057287e183))


### Bug fixes

* **app:** judge Monitor commands like Bash commands ([#28](https://github.com/lukassto/zaslon/issues/28)) ([e60144c](https://github.com/lukassto/zaslon/commit/e60144c431f232cee5a90080b0f2df0488d4e9cd))
* **cmd:** end the notify command's process group after the timeout ([#38](https://github.com/lukassto/zaslon/issues/38)) ([790392f](https://github.com/lukassto/zaslon/commit/790392fff3acbbb4cefd1df28366cdfd3c695c99))
* **eval:** place foreign-project local servers and managed servers of a host profile ([#54](https://github.com/lukassto/zaslon/issues/54)) ([81011bb](https://github.com/lukassto/zaslon/commit/81011bb743f9614d03e41c0fc78e7a47dc80c0f1))
* **eval:** record the deciding rule and check which profile servers start ([#55](https://github.com/lukassto/zaslon/issues/55)) ([d2af66f](https://github.com/lukassto/zaslon/commit/d2af66fc0a7b01f2b8658504250550bee9cef2bd))
* make allow --dir and the canary lock work on Windows and port the tests ([#69](https://github.com/lukassto/zaslon/issues/69)) ([d89d2a8](https://github.com/lukassto/zaslon/commit/d89d2a8e4be6b65da2deecaeda2d0fe785b164ad))
* **policy:** give research sessions a provenance stance ([#43](https://github.com/lukassto/zaslon/issues/43)) ([87c339c](https://github.com/lukassto/zaslon/commit/87c339c39811ebfa7e4660eec2a0e5ee32c1b2cc))
* **policy:** judge heredoc code by its calls, not its length or string literals ([#42](https://github.com/lukassto/zaslon/issues/42)) ([bdb17e0](https://github.com/lukassto/zaslon/commit/bdb17e08e984d6f687956517a7eb7b90eb904154))
* **policy:** offer no redirect rewrite that the policy would deny ([#53](https://github.com/lukassto/zaslon/issues/53)) ([0692260](https://github.com/lukassto/zaslon/commit/06922600c0433028101c662cf0459032706a4201))
* **policy:** resolve loops and encoded paths, protect next, narrow forced worktree removal ([#47](https://github.com/lukassto/zaslon/issues/47)) ([90c6419](https://github.com/lukassto/zaslon/commit/90c6419e486a935b4c8c8182f8d23ea46cc7dada))
* **policy:** stop asking about harmless cleanups, npx runs and browser reads ([#62](https://github.com/lukassto/zaslon/issues/62)) ([326463f](https://github.com/lukassto/zaslon/commit/326463ff0f5bfd89b87bc785e228d9f6021156ca))
* **policy:** stop guard disabling, secret reads and trusted MCP reads of credentials ([#58](https://github.com/lukassto/zaslon/issues/58)) ([5209f62](https://github.com/lukassto/zaslon/commit/5209f62921fb5c1a1c94bdc55259f6c817255120))
* **secrets:** extract read paths precisely ([#48](https://github.com/lukassto/zaslon/issues/48)) ([6f41af5](https://github.com/lukassto/zaslon/commit/6f41af5c2f0468ef80beaad09e36c2ffbd8e6cf6))
* **shell:** ask when a command line holds only operators ([#31](https://github.com/lukassto/zaslon/issues/31)) ([9d449cb](https://github.com/lukassto/zaslon/commit/9d449cb2edbe8b2869577aed1b3f6c956d318f6f))


### Documentation

* add the project website and new tutorials ([#25](https://github.com/lukassto/zaslon/issues/25)) ([a63c7aa](https://github.com/lukassto/zaslon/commit/a63c7aa69004328a29f37276bada5dc721107436))
* drop the sign-off rule ([#16](https://github.com/lukassto/zaslon/issues/16)) ([0623e70](https://github.com/lukassto/zaslon/commit/0623e70e749d52bd01d90be882d1546c6a664ccf))
* **evidence:** publish the heldout-4 result and the failed heldout-3 run ([#65](https://github.com/lukassto/zaslon/issues/65)) ([919954a](https://github.com/lukassto/zaslon/commit/919954acceb48c2d720ead5efe5e2d87817fbc8c))
* give every pull request the same sections ([#32](https://github.com/lukassto/zaslon/issues/32)) ([7b413c6](https://github.com/lukassto/zaslon/commit/7b413c69365a0e862c2e546360cc4d94cff21319))
* promote changes through next into main ([#19](https://github.com/lukassto/zaslon/issues/19)) ([7dc4a6d](https://github.com/lukassto/zaslon/commit/7dc4a6d859a357626de5cfd451d4589ec0f7d3f4))
* **readme:** move install and setup right after the prompt demo ([#64](https://github.com/lukassto/zaslon/issues/64)) ([c0c0741](https://github.com/lukassto/zaslon/commit/c0c07416aea493f36b16d10ffde3739e164ba5da))
* remove the roadmap page ([#14](https://github.com/lukassto/zaslon/issues/14)) ([3ac677c](https://github.com/lukassto/zaslon/commit/3ac677c5e683837bb5cd93fa73a19878631c92b0))
* use the Stack mark in the README and brand assets ([#39](https://github.com/lukassto/zaslon/issues/39)) ([93aa72a](https://github.com/lukassto/zaslon/commit/93aa72acb093ed5e3becbf8c0f8c2592ee033a74))

## [0.1.1](https://github.com/lukassto/zaslon/compare/v0.1.0...v0.1.1) (2026-12-02)


### Features

* initial public release of Zaslon ([78eac83](https://github.com/lukassto/zaslon/commit/78eac832c8cc9ee90d3505664052eaa5931acf6a))
