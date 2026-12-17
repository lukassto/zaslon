# Changelog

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
