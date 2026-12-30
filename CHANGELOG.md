# Changelog

## [1.1.0](https://github.com/malarscouterna/scoutrustning/compare/v1.0.0...v1.1.0) (2026-12-30)


### Features

* add kit change history ([357b100](https://github.com/malarscouterna/scoutrustning/commit/357b10044ddecf589a1883fd3ece32357a270ad0))
* **api:** add cover image and tags to packages ([2040b91](https://github.com/malarscouterna/scoutrustning/commit/2040b91623f318a0f8ca3bd666521b925f5ef5b6))
* **api:** add equipment packages ([cdbfa2b](https://github.com/malarscouterna/scoutrustning/commit/cdbfa2b29ff3c84b7760bf7b2b2c1c1f8fb6a1d8))
* **api:** refuse past and distant booking dates ([b655d35](https://github.com/malarscouterna/scoutrustning/commit/b655d35f5dfe7fe5568f2ec7da5e8714e6ba2f30))
* **api:** report what a booking already holds when applying a kit ([6d8ae68](https://github.com/malarscouterna/scoutrustning/commit/6d8ae689c6012436e8a55d248eac311c250f423c))
* choose lines and quantities when adding a kit to a booking ([d583eab](https://github.com/malarscouterna/scoutrustning/commit/d583eabb519c6828070d74d6fe4431af2511815f))
* close bookings whose pickup was never recorded ([c20aa61](https://github.com/malarscouterna/scoutrustning/commit/c20aa61a9b287194bbb39b8f5abf1bfdc683b102))
* compare a booking with a kit ([a275caf](https://github.com/malarscouterna/scoutrustning/commit/a275caf41b251918a830b9fe646cecd67b0f1665))
* log all booking actions ([5150c53](https://github.com/malarscouterna/scoutrustning/commit/5150c5311d549ad5584db1d5b9eff99b3dac0c42))
* merge bookings ([119f797](https://github.com/malarscouterna/scoutrustning/commit/119f79794dc153c2fa8c6eb5df5b48473971d475))
* save a booking as a kit ([5e8937a](https://github.com/malarscouterna/scoutrustning/commit/5e8937ae50431b4361129c9107b72eaea689e0c4))
* **web:** add equipment to kits from the article page ([732a438](https://github.com/malarscouterna/scoutrustning/commit/732a438ef707ec04b3819a1efb955c6c404e9c33))
* **web:** add kits to bookings ([2038ff8](https://github.com/malarscouterna/scoutrustning/commit/2038ff8492c45cd71ee896bc85f391b3ed64a8f1))
* **web:** collapse long booking logs ([1263f01](https://github.com/malarscouterna/scoutrustning/commit/1263f0152a0bfa19a80d2f80c9f7ff04d6e2dee2))
* **web:** create and edit kits from the article page ([286e49a](https://github.com/malarscouterna/scoutrustning/commit/286e49a05bf4549ad2dde5a961fa5492fd60dc65))
* **web:** filter equipment by kit ([7fe7849](https://github.com/malarscouterna/scoutrustning/commit/7fe7849681a2369d7c949e3b2316b863f04ed502))
* **web:** manage equipment kits in settings ([aa09cd4](https://github.com/malarscouterna/scoutrustning/commit/aa09cd4622b54a26852e3a257327a87e659621df))


### Bug Fixes

* align notification settings with what is sent ([b0be336](https://github.com/malarscouterna/scoutrustning/commit/b0be336d755a96a56cc6e4a83c5441ef4d0a91e5))
* **api,web:** apply the archive rule to every reserving booking and path ([3f141bf](https://github.com/malarscouterna/scoutrustning/commit/3f141bf32f6b4d0331673e347136c45bf77c0a02))
* **api,web:** clearer booking notifications ([2256cf9](https://github.com/malarscouterna/scoutrustning/commit/2256cf9ff82035464c2a43b5c5cb727da40b3a25))
* **api,web:** send notifications to the right people ([95257d0](https://github.com/malarscouterna/scoutrustning/commit/95257d0fa968a0f2703c45efde88ae451065f9fa))
* **api:** block approval-required items on picked-up bookings ([d53b75a](https://github.com/malarscouterna/scoutrustning/commit/d53b75ad596599c0646dc252fc5265a461d684f7))
* **api:** change booking status and reclaim articles under the assignment lock ([02f7a3c](https://github.com/malarscouterna/scoutrustning/commit/02f7a3c80d30bca4805051ad5177d06aa3d837cb))
* **api:** include rejected bookings in delayed-return swap ([5482301](https://github.com/malarscouterna/scoutrustning/commit/54823010fee12d4808ce0384c9269fa75ea3d020))
* **api:** log removed booking items ([9d91172](https://github.com/malarscouterna/scoutrustning/commit/9d911724911f5eb7d9fbb3ccb24d2a2d143a1cac))
* **api:** name unnamed articles in notification item lists ([cecf09d](https://github.com/malarscouterna/scoutrustning/commit/cecf09def7ae0cf589f7bd52a75fb82d7e3df78f))
* **api:** name unnamed articles in the resubmit diff ([a4e1465](https://github.com/malarscouterna/scoutrustning/commit/a4e1465a302ba7d163ea29e685fb6dc20de83681))
* **api:** restart the draft deadline when a booking is reopened ([1b60d23](https://github.com/malarscouterna/scoutrustning/commit/1b60d232938e73a52d0c1c046ba95515dd3652f4))
* **api:** serialise article assignment ([783e509](https://github.com/malarscouterna/scoutrustning/commit/783e509a262367c3edcc73efb130ab75223b5e29))
* **api:** stop swapping overdue items back and forth ([ecd438a](https://github.com/malarscouterna/scoutrustning/commit/ecd438a1355eb7b6b8f78303f35bcd31be75bc62))
* **deps:** update Go modules, toolchain and API base images ([f88fb8a](https://github.com/malarscouterna/scoutrustning/commit/f88fb8ac1a0f6e0df10d4858e3e6da448a95e4d8))
* start a pickup with the first ticked item ([a68f6d1](https://github.com/malarscouterna/scoutrustning/commit/a68f6d197d5982b62b3e6bba13341c32b1563998))
* **web:** keep booking edits and show form errors where they happen ([29e8c62](https://github.com/malarscouterna/scoutrustning/commit/29e8c62aa6011ae29bb6287d4d4c64cbf9b79908))
* **web:** rename "add a kit" to "add from a kit" ([eee81d8](https://github.com/malarscouterna/scoutrustning/commit/eee81d880dc927d1fd721e375d6c8a6f31e9cfc2))
* **web:** rename "add from a kit" to "add from kit" ([547d068](https://github.com/malarscouterna/scoutrustning/commit/547d068e661454d36af3ba5efb27c987d5a65893))
* **web:** restore following the team as the default notification choice ([9fb7e03](https://github.com/malarscouterna/scoutrustning/commit/9fb7e03c732ef7b9d200263f7a3be7f4e9162095))
* **web:** show articles without a product name under their own name ([180858e](https://github.com/malarscouterna/scoutrustning/commit/180858ee2edbf690cf5985bd99e60f6aedfeaa91))
* **web:** show kit covers in their own proportions ([9153ad8](https://github.com/malarscouterna/scoutrustning/commit/9153ad8e7e45418d66615faef977df8be76e625e))
* **web:** show what the booking already holds while editing it ([1b9a19c](https://github.com/malarscouterna/scoutrustning/commit/1b9a19ca2167b4296befd2f90ff4c330aa4f4081))
* **web:** use the same confirm button for every item at pickup ([fa0425d](https://github.com/malarscouterna/scoutrustning/commit/fa0425d582eb72c4f0665bfad839cfbf88ed6394))


### Refactoring

* **api:** share repeated booking and package handler code ([85eb019](https://github.com/malarscouterna/scoutrustning/commit/85eb019b2fb5b22c0ce56d3df204e57e133e7d21))
* **web:** share kit tag chips and line updates ([f69aa54](https://github.com/malarscouterna/scoutrustning/commit/f69aa5477403f3615bf98912c4b2332c701f9e4f))


### Miscellaneous

* add example packages to the dev seed ([879b520](https://github.com/malarscouterna/scoutrustning/commit/879b5200551c10704cbdc62e4f559c2251bdfe3d))
* **docs:** note the @auth/sveltekit deprecation warnings ([238b41a](https://github.com/malarscouterna/scoutrustning/commit/238b41a805ebf50e21d504b5f3b21b3612891d00))
* **docs:** record the dependency update and what was held back ([ee6fedf](https://github.com/malarscouterna/scoutrustning/commit/ee6fedf6e37ef68e47eed1dd10d29ea9b775c3c9))
* **web:** update npm dependencies, pnpm and the node image ([9ff443a](https://github.com/malarscouterna/scoutrustning/commit/9ff443a47c670306c88816cdc987940f08ffdb24))


### Documentation

* **backlog:** record follow-ups from the equipment kit cleanup ([65514db](https://github.com/malarscouterna/scoutrustning/commit/65514db790b1c21d31943e2b1bc2aa23cc8cc5e3))
* describe equipment kits ([ddba88a](https://github.com/malarscouterna/scoutrustning/commit/ddba88a1e65889f1a796c45d7bababa5fc13d488))
* design guided tours ([9a5fcda](https://github.com/malarscouterna/scoutrustning/commit/9a5fcdabb6f6d8d0a41255173cacc217dd87ea85))

## [1.0.0](https://github.com/malarscouterna/scoutrustning/compare/v0.18.0...v1.0.0) (2026-12-04)


### Miscellaneous

* prepare the v1.0.0 release ([a896d83](https://github.com/malarscouterna/scoutrustning/commit/a896d83ce49ca9da12187629c4bed12de1ed298a))

## [0.18.0](https://github.com/malarscouterna/scoutrustning/compare/v0.17.0...v0.18.0) (2026-12-04)


### ⚠ BREAKING CHANGES

* **api,web:** PUT /group-settings ignores SMTP fields and POST /me/test-email is removed.
* **api,web:** the booking participants API is replaced by booking shares (/bookings/{id}/shares, permission edit/view).
* the API base path is now /api/v1; /api/v0 no longer exists.

### Features

* **api,web:** add per-group custom notification domains ([d4c00be](https://github.com/malarscouterna/scoutrustning/commit/d4c00be26ad5f5ef940431bff4426ae0eed7fb84))
* **api,web:** group contacts, trace shares, and speed up settings ([708b837](https://github.com/malarscouterna/scoutrustning/commit/708b837c5b1b0e101756c652d1df27391ddf7a02))
* **api:** collaborative bookings - participants and scoped access ([523321c](https://github.com/malarscouterna/scoutrustning/commit/523321c2ed42df81c29dc03e7bc32dee17cf1621))
* **api:** CSV round-trip export and guided import ([73bacd3](https://github.com/malarscouterna/scoutrustning/commit/73bacd3bc35bd32f9932e75a57e671a145b2e7fe))
* **api:** group manager contacts and admin-email scoping ([0f1bc8c](https://github.com/malarscouterna/scoutrustning/commit/0f1bc8c5c1f37afac8b92dcbbc793436d6657f06))
* move the API from /api/v0 to /api/v1 ([dd547b0](https://github.com/malarscouterna/scoutrustning/commit/dd547b06fb67bb67f7a38e217926750c714dba06))
* **web:** collaborative booking participants UI ([7969702](https://github.com/malarscouterna/scoutrustning/commit/796970289f0f0146205ac11a0065509a84f0edbc))
* **web:** contact equipment managers and system admin surfaces ([dc7c7bb](https://github.com/malarscouterna/scoutrustning/commit/dc7c7bba4c74260033e394615b74eb9a00c24ab2))
* **web:** CSV export and guided import in settings ([7257c58](https://github.com/malarscouterna/scoutrustning/commit/7257c58ba7fcd5bd79485ad8bd98a1102bb6396b))
* **web:** logged-out language switcher on public pages ([468aad4](https://github.com/malarscouterna/scoutrustning/commit/468aad451c0c7cb047b83e119b5cbc8ce428aa59))
* **web:** print-friendly booking pickup list ([9300645](https://github.com/malarscouterna/scoutrustning/commit/93006455802984d6868b9ac0db29a687ac62a4f1))


### Bug Fixes

* **api,web:** address pre-release access and round-trip review ([08e1be1](https://github.com/malarscouterna/scoutrustning/commit/08e1be1495410b8be897a77d6fa40721f221460f))
* **api,web:** close remaining pre-release review gaps ([b503e69](https://github.com/malarscouterna/scoutrustning/commit/b503e69d0540cd88da7d7a47010390f0419c5073))
* **api,web:** stop reusing SMTP password for changed host and trim notification settings ([9b4e09a](https://github.com/malarscouterna/scoutrustning/commit/9b4e09aa651f3c86158c507722426e25d379228e))
* **api,web:** support IP-authenticated SMTP relays and sender names ([f845f80](https://github.com/malarscouterna/scoutrustning/commit/f845f8030743a0a2210fb5aa6cfec6e944ad960a))
* **api:** hold rejected booking items against availability ([5499544](https://github.com/malarscouterna/scoutrustning/commit/5499544d69c079f968306c34fea4e513fe0e9de9))
* **web:** guide anchors, issue profile badges and event labels ([139f980](https://github.com/malarscouterna/scoutrustning/commit/139f9808307f6e9c316b06269f36530c75f901e1))
* **web:** move manage mode into the view toggle and show-archived into filters ([5a4a0f4](https://github.com/malarscouterna/scoutrustning/commit/5a4a0f4af4606450b8357c30ec453e4a0680e8a7))


### Refactoring

* **api,web:** reframe booking participants as booking shares ([9e1cd2c](https://github.com/malarscouterna/scoutrustning/commit/9e1cd2c15b78ad5e24cc94555cf7e54df229db3d))
* **api:** remove legacy one-shot CSV import ([004da41](https://github.com/malarscouterna/scoutrustning/commit/004da41f627727097940fd4e73b1e7f4359157d8))


### Documentation

* add individually_tracked to the CSV example ([94a9eaf](https://github.com/malarscouterna/scoutrustning/commit/94a9eaf582968efa77b91d9e9118a6ce286eef17))
* align access docs with the review fixes ([7868819](https://github.com/malarscouterna/scoutrustning/commit/78688199f0338f24f1aa9890b0d3746329037928))
* bring the user guide up to date ([01cb988](https://github.com/malarscouterna/scoutrustning/commit/01cb988431848abacec3406aea209a97fc790ad3))
* close out the pre-release checklist ([3ab3029](https://github.com/malarscouterna/scoutrustning/commit/3ab302960aac755b7ffb5e06e652c5a6d1e3ec91))
* reconcile post-review documentation drift ([d0edcb5](https://github.com/malarscouterna/scoutrustning/commit/d0edcb5b9e035e35ab3ded5e9f00fd9319cd001d))
* reconcile pre-release checklist and backlog with shipped work ([0b5524e](https://github.com/malarscouterna/scoutrustning/commit/0b5524e2ae89e6b28b48af5d212547290a20aaac))
* record the clean-stack release verification ([f2310f0](https://github.com/malarscouterna/scoutrustning/commit/f2310f086c04ca2bad8665d493b53981651d2d31))

## [0.17.0](https://github.com/malarscouterna/scoutrustning/compare/v0.16.0...v0.17.0) (2026-12-01)


### Features

* **web,api:** add equipment filters, availability dates and square cards ([19a458f](https://github.com/malarscouterna/scoutrustning/commit/19a458f09d37148db17c50268c187a00d4329bc2))


### Bug Fixes

* **web:** populate booking edit form when switching from create mode ([d826b16](https://github.com/malarscouterna/scoutrustning/commit/d826b168095d1d34df22ff52047194e6049f0c4b))

## [0.16.0](https://github.com/malarscouterna/scoutrustning/compare/v0.15.1...v0.16.0) (2026-11-27)


### Features

* **web,api:** add compact printable issue list ([c5401ed](https://github.com/malarscouterna/scoutrustning/commit/c5401edf339b1b945af2058079cef393887b477a))
* **web,api:** add issue export options and polish print view ([1b48ca8](https://github.com/malarscouterna/scoutrustning/commit/1b48ca8b822b36b45fdf66d2bc3ddeea3adfd333))
* **web,api:** add issue search and compact field options ([3be91c0](https://github.com/malarscouterna/scoutrustning/commit/3be91c0470694e60a646b2a4d8e00e3f0e117aeb))
* **web:** consolidate issue filters and compact view controls ([c9eb7a3](https://github.com/malarscouterna/scoutrustning/commit/c9eb7a33f2f95c8d73d7b8f116edf6c07a5e385e))


### Bug Fixes

* **web,api:** harden shallow issue navigation and is_mine coverage ([e6f5b7f](https://github.com/malarscouterna/scoutrustning/commit/e6f5b7fe9afa155ad591dbf4b96a112b54533910))


### Performance

* **web,api:** reduce issue list reloads and clarify empty states ([ca079e8](https://github.com/malarscouterna/scoutrustning/commit/ca079e8e001b1fd3220d947dd1716915410ffa96))

## [0.15.1](https://github.com/malarscouterna/scoutrustning/compare/v0.15.0...v0.15.1) (2026-11-25)


### Bug Fixes

* dependency updates ([#109](https://github.com/malarscouterna/scoutrustning/issues/109)) ([6a3d4e8](https://github.com/malarscouterna/scoutrustning/commit/6a3d4e847268c33d440de5a1ae8d578ef7bd50f4))

## [0.15.0](https://github.com/malarscouterna/scoutrustning/compare/v0.14.0...v0.15.0) (2026-11-24)


### Features

* add article links with health checking ([#108](https://github.com/malarscouterna/scoutrustning/issues/108)) ([e3401e2](https://github.com/malarscouterna/scoutrustning/commit/e3401e2e846c4e1366ba70392f50b93b616910f5))


### Bug Fixes

* **web:** raise upload body limit and return 413 for oversized files ([8c02dda](https://github.com/malarscouterna/scoutrustning/commit/8c02dda1cee7ccf60f7522c27b853fae9787f1c0))

## [0.14.0](https://github.com/malarscouterna/scoutrustning/compare/v0.13.0...v0.14.0) (2026-11-24)


### Features

* support districts and other organisation types ([da7e68a](https://github.com/malarscouterna/scoutrustning/commit/da7e68a51c3edc2c3b17ddbd7e917cab3ef983fe))


### Bug Fixes

* **web:** use the app logo for the tab icon and name tabs per environment ([1ca2433](https://github.com/malarscouterna/scoutrustning/commit/1ca2433716e90c6e5d13d6cc2363792d0926a785))


### Miscellaneous

* update dependencies ([e7dfe28](https://github.com/malarscouterna/scoutrustning/commit/e7dfe2866ba1984327b8d2487bc5082816c45d62))

## [0.13.0](https://github.com/malarscouterna/scoutrustning/compare/v0.12.3...v0.13.0) (2026-11-22)


### Features

* **bookings:** editing a pre-checkout booking returns it to draft ([f2e2001](https://github.com/malarscouterna/scoutrustning/commit/f2e200161f11d8721dc874f4eeed851b1eb8a726))
* **bookings:** finish partial pickup and release uncollected items ([d1e5195](https://github.com/malarscouterna/scoutrustning/commit/d1e5195a3095eaf88d8b38691519425a3acc7b25))
* edit issue description and severity ([#94](https://github.com/malarscouterna/scoutrustning/issues/94)) ([67ab5fa](https://github.com/malarscouterna/scoutrustning/commit/67ab5fa9a26a38e007bdc9f1e819395de0c77352))
* **notifications:** send item diff when a booking is resubmitted ([11117fa](https://github.com/malarscouterna/scoutrustning/commit/11117fa2df529aa18e10fc671d8ef8909cc35c2a))
* **web:** show pickup in progress instead of fully picked up ([de1b2d7](https://github.com/malarscouterna/scoutrustning/commit/de1b2d72f295714ef056f5e0cca788323a48704c))


### Bug Fixes

* **web:** serve ScoutID logo locally ([2479145](https://github.com/malarscouterna/scoutrustning/commit/24791452287da8f7f8f8489259cd9a176de0a0f2))

## [0.12.3](https://github.com/malarscouterna/scoutrustning/compare/v0.12.2...v0.12.3) (2026-10-27)


### Bug Fixes

* **web:** auto-assign default persona in demo mode for unmapped OIDC users ([a7c788a](https://github.com/malarscouterna/scoutrustning/commit/a7c788a5ab8f2391c7d945cb1e29cab7b5692ab4))

## [0.12.2](https://github.com/malarscouterna/scoutrustning/compare/v0.12.1...v0.12.2) (2026-10-27)


### Bug Fixes

* **web:** fix stuck state for unmapped users in demo mode ([ca47e7c](https://github.com/malarscouterna/scoutrustning/commit/ca47e7c7a128f83f01dd6b5b3f6a638fbc252767))


### Miscellaneous

* update dependencies to latest minor and patch versions ([f516978](https://github.com/malarscouterna/scoutrustning/commit/f5169781d6eedb065df7fe5fe82c81ac66b56d17))

## [0.12.1](https://github.com/malarscouterna/scoutrustning/compare/v0.12.0...v0.12.1) (2026-10-27)


### Bug Fixes

* **web:** fix stuck state for unmapped users in demo mode ([e21c644](https://github.com/malarscouterna/scoutrustning/commit/e21c6443652776854daca9f113d6e27dc21b2acf))

## [0.12.0](https://github.com/malarscouterna/scoutrustning/compare/v0.11.0...v0.12.0) (2026-10-01)


### Features

* add convert-tracking endpoint and add-another shortcut ([4f77555](https://github.com/malarscouterna/scoutrustning/commit/4f77555b18b04eaa5c51ceb9a42cc300f532b087))


### Bug Fixes

* **api,web:** CSV import - fix hardcoded location override, add inline help docs ([dd2240e](https://github.com/malarscouterna/scoutrustning/commit/dd2240ec24ce6efd17a122b68a08f33eeeeddfa0))
* **web:** improve /join signup form usability ([e69379a](https://github.com/malarscouterna/scoutrustning/commit/e69379aa0a676f43142b2f1e9273f367cd08c4b7))
* **web:** stop layout fallback from intercepting /welcome and /join for unmapped users ([b9757c3](https://github.com/malarscouterna/scoutrustning/commit/b9757c3b5157f9f8ea03c29e79b64fcce7405c1f))


### Documentation

* **spec:** design equipment packages feature ([fed0838](https://github.com/malarscouterna/scoutrustning/commit/fed083810b54132ce639dc204b016a0e3d4546cf))

## [0.11.0](https://github.com/malarscouterna/scoutrustning/compare/v0.10.5...v0.11.0) (2026-07-10)


### Features

* **api,web:** active-group cookie for multi-group members ([fd25288](https://github.com/malarscouterna/scoutrustning/commit/fd252882ad4d690f333e1cdaf16165e5f6fe9e86))
* **api,web:** booking auto-archive setting ([e3dc99d](https://github.com/malarscouterna/scoutrustning/commit/e3dc99d018828dbca00fa54f8df9c5bfd8d28600))
* **api,web:** booking comment thread and approval flow redesign ([c9aaa80](https://github.com/malarscouterna/scoutrustning/commit/c9aaa807ceada7524e671a5288aa18015735f8b1))
* **api,web:** group logo display, compact variant, dashboard CTA layout ([6138dde](https://github.com/malarscouterna/scoutrustning/commit/6138dde600d98fe31e0a74da1b4c50289e9313be))
* **api,web:** group signup page (/join) ([59a2e2c](https://github.com/malarscouterna/scoutrustning/commit/59a2e2c5f5ed51b31eef341af03bfaf2a9be62b2))
* **api,web:** personal bookings - group access switch + server-side approval enforcement ([31f4a68](https://github.com/malarscouterna/scoutrustning/commit/31f4a681da637dc88b895002c2658f9b4ef26eb8))
* **api,web:** self-service account removal (global across all groups) ([f81ba7c](https://github.com/malarscouterna/scoutrustning/commit/f81ba7c07f9d7993fec260ca50367d0d45c018a0))
* **api,web:** show who's blocking a booking and preview it before marking delayed ([eb71ceb](https://github.com/malarscouterna/scoutrustning/commit/eb71ceb28263c088d4107818fe3dd0f868e3d92f))
* **api,web:** user info card component - full card and compact view ([95a5080](https://github.com/malarscouterna/scoutrustning/commit/95a508021f0e619625ae8612b6e3babb4b651011))
* **api:** auto-swap delayed/overdue booking items to a free equivalent unit ([c488ba8](https://github.com/malarscouterna/scoutrustning/commit/c488ba8f04e65c082991f5e04350fc861daf1c16))
* **api:** composite users PK for multi-group profiles ([f020545](https://github.com/malarscouterna/scoutrustning/commit/f020545912577ba853d767110b48de6643bf9419))
* **api:** give overdue items a grace period before auto-swapping ([d97e8ca](https://github.com/malarscouterna/scoutrustning/commit/d97e8caf6049da3ac1fde886f941984b66c43032))
* **api:** multi-group dev persona + active-group integration test ([6adb43e](https://github.com/malarscouterna/scoutrustning/commit/6adb43e324fbf16de442aef243cf273d2843a414))
* **api:** notify a booking when its item can't be swapped to a replacement ([660a3df](https://github.com/malarscouterna/scoutrustning/commit/660a3df318ec9c0401d57d04b1236fee7f3323fa))
* **api:** swap equipment when a return comes back damaged, broken, or missing ([2db3914](https://github.com/malarscouterna/scoutrustning/commit/2db39140c26519a8d6e2c50f62afd7be26498515))
* **api:** swap to an equivalent unit before rejecting a booking date change ([16820be](https://github.com/malarscouterna/scoutrustning/commit/16820be9f0485a696c2130b95e3792000ffbd095))
* countdown to reset ([61f979d](https://github.com/malarscouterna/scoutrustning/commit/61f979db50da6cf435e8564d631dc38613d9b4c0))
* **web:** add GDPR information page ([c8ec55a](https://github.com/malarscouterna/scoutrustning/commit/c8ec55ab404bc041c731dafc5b2cf11061843e1a))
* **web:** copy booking UI ([3aee38f](https://github.com/malarscouterna/scoutrustning/commit/3aee38f9609f5a0124d999b571363c40bdbeecca))
* **web:** group switcher, settings link, sign-out in UserInfoCard ([7fae9ae](https://github.com/malarscouterna/scoutrustning/commit/7fae9ae64e42739dc4dbccbeac58b06f51f87bbc))
* **web:** migrate to paraglide-js v2, drop deprecated sveltekit adapter ([baf4033](https://github.com/malarscouterna/scoutrustning/commit/baf4033492c86075c0aa9cb3719d538cede30fcd))
* **web:** own-profile avatar popup and /welcome discoverability ([f868274](https://github.com/malarscouterna/scoutrustning/commit/f868274e50bd157f0f60c6069593bfaad1382984))
* **web:** replace /login with public /welcome landing page ([baa719e](https://github.com/malarscouterna/scoutrustning/commit/baa719e33f8387691ab171cc3e6cf3e29a307206))


### Bug Fixes

* **api,web:** rename booking notes to title, require non-empty, fix self-conflict regressions ([2fc9f30](https://github.com/malarscouterna/scoutrustning/commit/2fc9f30f1699f55fae6f4da54bbb8e1bb950e140))
* **api,web:** swap-locking, group-switch cookie hygiene, and review follow-ups ([af5a3ef](https://github.com/malarscouterna/scoutrustning/commit/af5a3ef47cf4374336dec9fa03bcfea0be560d96))
* **api,web:** tie persona-switcher gates to DEV_MODE OR DEMO_MODE ([1f93f8c](https://github.com/malarscouterna/scoutrustning/commit/1f93f8c47dbf3cf81d38086c451e6eb613cdffa5))
* **api:** apply ExcludingBooking consistently on booking date change ([841ca65](https://github.com/malarscouterna/scoutrustning/commit/841ca65f8e4f4b5c766fbce2ce5edf212ec08fd3))
* **api:** coalesce item-change events and fix rejected/submit wording ([77c0b59](https://github.com/malarscouterna/scoutrustning/commit/77c0b59ab673ac760fd0f23075269934d1f53782))
* **dev:** seed data for the delayed-return-swap blocked-item scenario ([e3451eb](https://github.com/malarscouterna/scoutrustning/commit/e3451eb2f1d9d7e8138a2255d13d9ac7d64ddd18))
* **web,api:** cancel button - correct cancellable status allowlist ([e0b68c6](https://github.com/malarscouterna/scoutrustning/commit/e0b68c6e70021c921b3478362da346e70d7e65ea))
* **web:** consistent avdelning/roll phrasing, sort troops before roles ([94632c6](https://github.com/malarscouterna/scoutrustning/commit/94632c615a0daba92615a2a41b3aaa2f98092155))
* **web:** reposition group switcher, add it to /profile and dashboard ([e349784](https://github.com/malarscouterna/scoutrustning/commit/e349784588fc867e094238b711e2bfad44f5164c))
* **web:** unmapped-user welcome state, join demo gate, direct signin CTA ([f2db8c0](https://github.com/malarscouterna/scoutrustning/commit/f2db8c0839253521585c004db480f0220e08fe8c))
* **web:** validate booking dates/title client-side, add page title ([b0a88a3](https://github.com/malarscouterna/scoutrustning/commit/b0a88a33d2017018b7514f35e36b851c1c5e0a58))
* **web:** white email header background so transparent logos render legibly ([eb22755](https://github.com/malarscouterna/scoutrustning/commit/eb22755e1c7b527cf1231cd0835982e380d903fb))


### Refactoring

* **web:** rename /profile to /settings, reorganize dashboard CTAs ([907ceb4](https://github.com/malarscouterna/scoutrustning/commit/907ceb4a57bd10b4ab0d29078fe21591ebf519aa))


### Miscellaneous

* **api:** bump testcontainers-go and go-mail (minor) ([b7442db](https://github.com/malarscouterna/scoutrustning/commit/b7442dbb66c1c2a1bcb31507bc6f0f3015db126c))
* bump postgres 17.9 -&gt; 17.10 ([e5a45b9](https://github.com/malarscouterna/scoutrustning/commit/e5a45b9033707839839ff5834cc018b8658f866f))
* dependency freshness audit ([15792a9](https://github.com/malarscouterna/scoutrustning/commit/15792a9191e15f4b99b17ea5367cf5409193a849))
* **web:** bump marked 17-&gt;18 and @types/node 25-&gt;26 ([3954d7c](https://github.com/malarscouterna/scoutrustning/commit/3954d7cd14e2cef52f69954dd517f3139d6c90e3))


### Documentation

* add multi-group support plan (landing page, group signup, ([baa719e](https://github.com/malarscouterna/scoutrustning/commit/baa719e33f8387691ab171cc3e6cf3e29a307206))
* fill in completion notes for commits 3-5 in pre-release plan ([9dc9dbf](https://github.com/malarscouterna/scoutrustning/commit/9dc9dbf9c71226d9b3c887e477fee1dcc281ba94))
* pre-release plan for booking UX and v1 feature work ([9d37615](https://github.com/malarscouterna/scoutrustning/commit/9d376153273b654f54b6fb3897d7dc49554b5b13))
* separate internal planning docs from user-facing docs ([e01570a](https://github.com/malarscouterna/scoutrustning/commit/e01570af014cb78008bf8d7b098f717514b4a431))

## [0.10.5](https://github.com/malarscouterna/scoutrustning/compare/v0.10.4...v0.10.5) (2026-06-28)


### Bug Fixes

* **web:** fix infinite redirect loop on refresh token expiry ([6b47a7f](https://github.com/malarscouterna/scoutrustning/commit/6b47a7f53ba8020342528596b6f8b78ab7dd2e31))

## [0.10.4](https://github.com/malarscouterna/scoutrustning/compare/v0.10.3...v0.10.4) (2026-06-28)


### Bug Fixes

* **web:** reliably clear chunked Auth.js session cookies on token expiry ([4bc458f](https://github.com/malarscouterna/scoutrustning/commit/4bc458fbe7b36d3fed3ec30c40bfb54eabf0d819))

## [0.10.3](https://github.com/malarscouterna/scoutrustning/compare/v0.10.2...v0.10.3) (2026-06-10)


### Bug Fixes

* **web:** refresh token error handling ([6aaadcf](https://github.com/malarscouterna/scoutrustning/commit/6aaadcf03734434cb76b670e991c59b85e38da59))

## [0.10.2](https://github.com/malarscouterna/scoutrustning/compare/v0.10.1...v0.10.2) (2026-06-10)


### Bug Fixes

* **web:** implement Auth.js token refresh to prevent session expiry ([5a1d724](https://github.com/malarscouterna/scoutrustning/commit/5a1d72498421e26314fb1240f043824057a75040))

## [0.10.1](https://github.com/malarscouterna/scoutrustning/compare/v0.10.0...v0.10.1) (2026-06-10)


### Bug Fixes

* convert base64url to standard base64 before decoding. ([2f2d06f](https://github.com/malarscouterna/scoutrustning/commit/2f2d06f8afa1858fa35a69221dd11bdc875805a0))
* **web:** fix base64url decode in isTokenExpired causing redirect loop ([2f2d06f](https://github.com/malarscouterna/scoutrustning/commit/2f2d06f8afa1858fa35a69221dd11bdc875805a0))

## [0.10.0](https://github.com/malarscouterna/scoutrustning/compare/v0.9.5...v0.10.0) (2026-06-09)


### Features

* **auth:** adapt to structured memberships claim; improve init-group CLI ([d990a7f](https://github.com/malarscouterna/scoutrustning/commit/d990a7f65648e7965312e53b993f6c7f19adf8dc))
* **auth:** parse structured memberships claim from OIDC token ([4ee1ab0](https://github.com/malarscouterna/scoutrustning/commit/4ee1ab0fad5fd5a077ffb06d57a9c86ca6bd06a4))


### Bug Fixes

* dev-seed fixes for new scoutid format ([374840e](https://github.com/malarscouterna/scoutrustning/commit/374840e8a48f0c1658eba8addc0e9ec5833a7820))

## [0.9.5](https://github.com/malarscouterna/scoutrustning/compare/v0.9.4...v0.9.5) (2026-05-24)


### Bug Fixes

* **web:** show persona switcher for unregistered demo users, fix 500 on / ([b52bc96](https://github.com/malarscouterna/scoutrustning/commit/b52bc969c60cb2ef385a8637f0ee9fc756b716d8))

## [0.9.4](https://github.com/malarscouterna/scoutrustning/compare/v0.9.3...v0.9.4) (2026-05-24)


### Bug Fixes

* **web:** show persona switcher for unregistered demo users, fix login links ([6eb2073](https://github.com/malarscouterna/scoutrustning/commit/6eb20738806d5aaae9cf4e2f664192411deecf4e))

## [0.9.3](https://github.com/malarscouterna/scoutrustning/compare/v0.9.2...v0.9.3) (2026-05-24)


### Bug Fixes

* support multiple domains for OIDC auth, fix login page links ([421c3f3](https://github.com/malarscouterna/scoutrustning/commit/421c3f3daa1b96c7bfa137389f412a4a4c1d8fc2))

## [0.9.2](https://github.com/malarscouterna/scoutrustning/compare/v0.9.1...v0.9.2) (2026-05-24)


### Bug Fixes

* support alternate domains without CSRF errors, fix gen-env bare rerun ([1fdc53c](https://github.com/malarscouterna/scoutrustning/commit/1fdc53c8df6b5cc8066bbc70eb975fb3b75edbd4))


### Miscellaneous

* overhaul gen-env.sh value preservation and mode-switch guard ([27d8a1d](https://github.com/malarscouterna/scoutrustning/commit/27d8a1d94cb97be9d8292002a71a43c4c35e9fc8))


### Documentation

* **web:** enrich login page with description, links, and open /guide publicly ([92d9429](https://github.com/malarscouterna/scoutrustning/commit/92d94299a799e51a61b161f335b529bedaf6b727))

## [0.9.1](https://github.com/malarscouterna/scoutrustning/compare/v0.9.0...v0.9.1) (2026-05-24)


### Miscellaneous

* add dependabot + update all dependencies ([2145820](https://github.com/malarscouterna/scoutrustning/commit/2145820c0fc409ccd648df26dddd63d928dab927))
* **deps-dev:** bump @sveltejs/kit from 2.55.0 to 2.60.1 in /web ([5b9c435](https://github.com/malarscouterna/scoutrustning/commit/5b9c435541ffd812a01026caf592d9e5e60b9b3f))
* **deps:** batch dependabot + apply safe updates ([7ce602b](https://github.com/malarscouterna/scoutrustning/commit/7ce602b648cfdd12a772e1816069e681f7e7194e))
* expand release-please changelog sections ([7d4774f](https://github.com/malarscouterna/scoutrustning/commit/7d4774f656a6a0b6893bf4cb5b832ee49608dd9e))
* rename project to scoutrustning ([8d1c93c](https://github.com/malarscouterna/scoutrustning/commit/8d1c93c5e0c1b46b5bef40a4a56214dde9d415a8))


### Documentation

* move AI assistant setup into Contributing section ([c245419](https://github.com/malarscouterna/scoutrustning/commit/c24541959e8b1834d389d8c25325b2961b2f643f))
* relicense from AGPL-3.0 to MIT ([bdd0bcd](https://github.com/malarscouterna/scoutrustning/commit/bdd0bcd2de455fcba662fab3876094a2797c3cb7))
* update project name to scoutrustning across README and docs ([5837d76](https://github.com/malarscouterna/scoutrustning/commit/5837d76d59faf96e44bf8a623b6571e42d5e7ce8))

## [0.9.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.8.1...v0.9.0) (2026-05-24)


### Features

* **api:** notifications step 1-3 — migration, group members API, issue assignees ([242db0c](https://github.com/malarscouterna/ms-utrustning/commit/242db0c010e74a7d4fea695abe5575871a9dd279))
* **api:** notifications step 4.5–5 — demo mode protection, MeHandler, notification prefs API ([4643d77](https://github.com/malarscouterna/ms-utrustning/commit/4643d7783cbe8626ae9c84f3248ebfa0a13c7129))
* **api:** notifications step 4.5–5 — demo mode protection, MeHandler, notification prefs API ([e52b8ec](https://github.com/malarscouterna/ms-utrustning/commit/e52b8ec11569dce476aa7c65273b5b8036f63c78))
* notification preferences UI ([c01ede7](https://github.com/malarscouterna/ms-utrustning/commit/c01ede77ec024ead81109b39dec4abe9e0db441c))
* **notifications:** GChat team mapper UI + member space linking ([6555d9f](https://github.com/malarscouterna/ms-utrustning/commit/6555d9fd2f38c45ab66846b0e12f60dad66214b0))
* **notifications:** personal notif email override + UX & terminology polish ([4da5ba2](https://github.com/malarscouterna/ms-utrustning/commit/4da5ba2b4b1d67681c0d2d0374531308aee94bf6))
* **notifications:** phase 3.5a backend — three-tier prefs, threading, broadcast, team settings ([6efe9bb](https://github.com/malarscouterna/ms-utrustning/commit/6efe9bb9d5866ec4c4431fc8215772d236b437e9))
* **notifications:** phase 3.5a UI — team settings, team_default label, force defaults ([7d767d3](https://github.com/malarscouterna/ms-utrustning/commit/7d767d3a37f1e38253656a1ca05af0bd27a24608))
* **notifications:** phase 3.5b — GChat bot, team settings UI, group defaults, notification UX fixes ([3b39ecc](https://github.com/malarscouterna/ms-utrustning/commit/3b39ecc8e2509a7853bd2cf794f8e068321450bb))
* **notifications:** phase 3.6 — Gruppkanal, personal email policy, nullable team channel selection ([36d4134](https://github.com/malarscouterna/ms-utrustning/commit/36d4134fc87ade8a637528cf40db2b0ce1aad722))
* **notifications:** Phase 3.7 — issue broadcast parity + GChat two-message threading ([15c830d](https://github.com/malarscouterna/ms-utrustning/commit/15c830dc1fd8f6be062d40530d3c7974a48fe6e2))
* **notifications:** SMTP settings, group defaults by role, dev email infra ([54baa60](https://github.com/malarscouterna/ms-utrustning/commit/54baa604d85ca2819b679f74006aca81046ec8f6))
* **notifications:** step 10 - email body templates (in progress) ([efacd1d](https://github.com/malarscouterna/ms-utrustning/commit/efacd1d44f56b287ccab5e33f23f1981dc3dadbc))
* **notifications:** step 10 - email template polish and bug fixes ([d40c970](https://github.com/malarscouterna/ms-utrustning/commit/d40c97019f785aac9d239ae37b6723f7662792db))
* **notifications:** step 6.5 + 7 — team_ids, SMTP notifier, event-triggered sends ([4c595d7](https://github.com/malarscouterna/ms-utrustning/commit/4c595d759cd62f4fa21aba7c5e13837d4485c166))
* **notifications:** steps 7.5 + 9 — test email, SMTP UI, group defaults UI ([68cee00](https://github.com/malarscouterna/ms-utrustning/commit/68cee00a7d3f646612d14574dbb927deb0c8027b))
* **notifications:** steps 8 + 11 — scheduler and group logo ([c13dfae](https://github.com/malarscouterna/ms-utrustning/commit/c13dfaeb5c7f0bf1fc32ef591cbf6f12cdce8487))
* **notifications:** team email edit for members + demo mode guards ([6602ce9](https://github.com/malarscouterna/ms-utrustning/commit/6602ce90c8b02baa640e191db173b3fce3ee4a0d))
* **web:** issue assignee picker UI (step 4) ([82272b9](https://github.com/malarscouterna/ms-utrustning/commit/82272b97e7dd66631ebae928dedfe87e09abf48b))


### Bug Fixes

* add structured API errors with i18n translations on the frontend ([e5ca6b8](https://github.com/malarscouterna/ms-utrustning/commit/e5ca6b85247b2898212105cc6e7738eee9b53853))
* **frontend:** resolve svelte-check errors in profile/+page.svelte ([d938471](https://github.com/malarscouterna/ms-utrustning/commit/d938471cf3dcc1cb563d5b7201a89daec4cb8824))
* **notifications:** align prefs API with phase 3.6 shape; document GChat gaps ([ceac8b3](https://github.com/malarscouterna/ms-utrustning/commit/ceac8b3c032feb7b052e77efcb7fbbb3dc6d944f))
* **notifications:** harden demo mode + add dev GChat seed support ([0843c22](https://github.com/malarscouterna/ms-utrustning/commit/0843c226ab4df08dbd61ec6dfbd8eb7330206edf))
* **notifications:** issue dispatch, GChat threading + link formatting ([8bd8f11](https://github.com/malarscouterna/ms-utrustning/commit/8bd8f115c06e840e9d32d4f7f7780b164ec822bb))
* **notifications:** render test email with branded template ([c9d4fdd](https://github.com/malarscouterna/ms-utrustning/commit/c9d4fdd8758b2c2527ae7f3c7e5229f8b7f44be7))
* **notifications:** simplify team notif UI, fix gruppkanal empty-array bug ([30c74a2](https://github.com/malarscouterna/ms-utrustning/commit/30c74a20d916c0bf991d36fc1814eef72820b7bd))

## [0.8.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.8.0...v0.8.1) (2026-04-22)


### Bug Fixes

* **web:** fix Docker production build - copy i18n messages into build context ([7a8fa39](https://github.com/malarscouterna/ms-utrustning/commit/7a8fa390be4783738cb581434584ab19e8dea983))

## [0.8.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.7.0...v0.8.0) (2026-04-22)


### Features

* i18n foundation and backend string localisation ([ecc2b51](https://github.com/malarscouterna/ms-utrustning/commit/ecc2b51810d033251c1e4c55045b42ff679f58eb))
* **i18n:** Phase 4 partial + Phase 5 + language switching fixes ([606b2c8](https://github.com/malarscouterna/ms-utrustning/commit/606b2c84c02cd740187a32d1b7dca648474da574))
* **i18n:** Phase 4 shared components + air json watch ([aa606b7](https://github.com/malarscouterna/ms-utrustning/commit/aa606b7315f447b41e99e49bed862adfcb6025e0))
* **web:** complete i18n phase 4 - migrate all route and component strings to Paraglide ([6e77a6a](https://github.com/malarscouterna/ms-utrustning/commit/6e77a6ab92c9f0255d7ad849bf5c756b35ecb626))
* **web:** Phase 3 i18n - replace labels.ts with Paraglide ([64477a7](https://github.com/malarscouterna/ms-utrustning/commit/64477a7b404697aed3b426b5eb7f601f86b3d95e))

## [0.7.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.6...v0.7.0) (2026-04-21)


### ⚠ BREAKING CHANGES

* **web:** pickup/return flow revamp - UX fixes and state bugs
* **web:** issues revamp - first-class issue entities (frontend)
* **api:** see above

### Features

* **api:** promote issues to first-class entities (backend) ([a55a78b](https://github.com/malarscouterna/ms-utrustning/commit/a55a78b02c2af6d5e63ae5fa763df69346b113e0))
* **web:** issues revamp - first-class issue entities (frontend) ([64edbee](https://github.com/malarscouterna/ms-utrustning/commit/64edbee7553fdae99897cdbde08613da8e26d6cb))
* **web:** pickup/return flow revamp - UX fixes and state bugs ([579a76c](https://github.com/malarscouterna/ms-utrustning/commit/579a76cb122478b3720cef39d9d7072b87d92236))


### Bug Fixes

* test, type-check, and docs sign-off for pickup/return revamp ([9909dc4](https://github.com/malarscouterna/ms-utrustning/commit/9909dc4ad0f3f5931cd3aa727f79eccb34f36bd9))
* **web:** align pickup/return issue reporting to ReportIssueSheet pattern ([c27f308](https://github.com/malarscouterna/ms-utrustning/commit/c27f3084292f77c41b0e389053b2ca3ed90c72da))
* **web:** improve pickup checklist swap UX and status awareness ([9049cc4](https://github.com/malarscouterna/ms-utrustning/commit/9049cc4c934bc600794e9fa216a8721f4693586e))

## [0.6.6](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.5...v0.6.6) (2026-04-17)


### Bug Fixes

* **web:** clear stale Auth.js cookies on login redirect to break redirect loop ([9c06dc4](https://github.com/malarscouterna/ms-utrustning/commit/9c06dc4017635872deed0f651b4f22e0319f0150))

## [0.6.5](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.4...v0.6.5) (2026-04-17)


### Bug Fixes

* **web:** add Secure attribute when deleting __Secure- prefixed Auth.js cookies ([3b36547](https://github.com/malarscouterna/ms-utrustning/commit/3b365472baa183d3aec2d71210e5c247524e19c3))

## [0.6.4](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.3...v0.6.4) (2026-04-17)


### Bug Fixes

* **web:** clear stale Auth.js cookies before login redirect to break redirect loop ([f08d6cd](https://github.com/malarscouterna/ms-utrustning/commit/f08d6cd45df286b171a13cf3045f129afdb81134))
* **web:** fix dashboard card overflow on narrow screens, remove footer ([fc31e31](https://github.com/malarscouterna/ms-utrustning/commit/fc31e319e90236b0c29cdc1eb34b06ad5ea0667e))

## [0.6.3](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.2...v0.6.3) (2026-04-15)


### Bug Fixes

* **web:** browse UX polish, sticky layout, camping cart icon ([65f0866](https://github.com/malarscouterna/ms-utrustning/commit/65f08667ee951a24cdb1ac3797e70e8a9f713a39))

## [0.6.2](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.1...v0.6.2) (2026-04-15)


### Bug Fixes

* **web:** context-aware nav breadcrumb, approval badges, and availability fix ([fdd236f](https://github.com/malarscouterna/ms-utrustning/commit/fdd236fd96ff917111730a6c8687d6f85b6864b2))

## [0.6.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.6.0...v0.6.1) (2026-04-15)


### Bug Fixes

* **web:** load scout web components from static instead of bundled import ([a49ce3c](https://github.com/malarscouterna/ms-utrustning/commit/a49ce3cca786a99f87a51637c7f7cdd954d2cb86))

## [0.6.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.5.1...v0.6.0) (2026-04-15)


### Features

* **web:** ux revamp - dashboard, floating cart, and real-time item management ([72178bc](https://github.com/malarscouterna/ms-utrustning/commit/72178bc791899ec9b68c01820348968b77962ad5))


### Bug Fixes

* **web:** decode jwt token payload as utf-8 instead of latin-1 ([cce71c0](https://github.com/malarscouterna/ms-utrustning/commit/cce71c05379347b9ee3670d891e0f02f09df54ff))

## [0.5.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.5.0...v0.5.1) (2026-04-13)


### Bug Fixes

* add images package to git (was excluded by overly broad .gitignore) ([6884ce0](https://github.com/malarscouterna/ms-utrustning/commit/6884ce001c0f80a1851fc90ec6e5afd78e65a03c))

## [0.5.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.4.1...v0.5.0) (2026-04-13)


### ⚠ BREAKING CHANGES

* units table renamed to teams, role-mapping.json replaced by DB-driven team_claim_mappings, API route /units → /teams, used_by_unit_id → used_by_team_id.

### Features

* **api:** image upload, processing, and serving infrastructure ([b98ddad](https://github.com/malarscouterna/ms-utrustning/commit/b98ddad3c634466201c066d6cec4138a26beadf4))
* image attachment on article events ([e0391ea](https://github.com/malarscouterna/ms-utrustning/commit/e0391ea1761adafb0951a646a7e2b5103bffa264))
* manager settings UI, configurable permissions, auto-create teams from OIDC ([34cfe15](https://github.com/malarscouterna/ms-utrustning/commit/34cfe159013ef8ec825e63e4ee195105d04b06d1))
* multi-image support with upload UI and PhotoSwipe gallery ([c5bb17e](https://github.com/malarscouterna/ms-utrustning/commit/c5bb17e64fe20f768f416d115415aa9783034377))
* product_images table, crop UI, attribution, upload permissions ([a78d610](https://github.com/malarscouterna/ms-utrustning/commit/a78d61090cc398c4b75a408fdfb04bcdd43084ba))
* replace role-based access with per-team access levels ([7de78ef](https://github.com/malarscouterna/ms-utrustning/commit/7de78efb562bf259259d38a016fa0f67cb138a62))
* **web:** display product images in browse and article detail ([5ce9162](https://github.com/malarscouterna/ms-utrustning/commit/5ce9162f08136b363c9a7295075654bb271ab268))
* **web:** shared image browser, metadata editing, and display improvements ([022c692](https://github.com/malarscouterna/ms-utrustning/commit/022c692c3127c076afe6837e9a74b83895d2301f))
* **web:** show images and descriptions across all booking views ([1b2d84b](https://github.com/malarscouterna/ms-utrustning/commit/1b2d84ba51e95316b40cee00c3f52ef52b916818))


### Bug Fixes

* **images:** deduplicate shared images, fix article links, improve UX ([54d9b7a](https://github.com/malarscouterna/ms-utrustning/commit/54d9b7a1e9b151fbced038444c57e2b4ec95e29e))


### Performance Improvements

* **api:** increase image quality and resolution ([a507ced](https://github.com/malarscouterna/ms-utrustning/commit/a507ced41b63cf4d19b99b037fede90af45a7ead))

## [0.4.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.4.0...v0.4.1) (2026-04-10)


### Bug Fixes

* **web:** add @types/node to fix 22 svelte-check type errors ([18691a6](https://github.com/malarscouterna/ms-utrustning/commit/18691a64af9200b7b1fde9b6a00decedc8ed40f1))
* **web:** fix SSR crash on booking detail page ([b59eb70](https://github.com/malarscouterna/ms-utrustning/commit/b59eb701378fbdedc3c0d5d7b58e1be79d526f6e))

## [0.4.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.3.1...v0.4.0) (2026-04-10)


### Features

* **web,api:** browse info toggle, inline count, article comments, per-item list ([77ee4d4](https://github.com/malarscouterna/ms-utrustning/commit/77ee4d405421d4f1422632946131162e536e80ec))
* **web,api:** bulk actions toolbar with one-action-at-a-time UX ([5b3bb1a](https://github.com/malarscouterna/ms-utrustning/commit/5b3bb1aa2fa37f24bb5dea3662aa42bacc20953c))


### Bug Fixes

* **web:** quantity tracked count change from edit page, cleanup duplicated labels ([48d2c52](https://github.com/malarscouterna/ms-utrustning/commit/48d2c526cd7325eec558386ffa6b59bc0a449f0c))

## [0.3.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.3.0...v0.3.1) (2026-04-09)


### Bug Fixes

* add missing files from prior commit ([bd019a9](https://github.com/malarscouterna/ms-utrustning/commit/bd019a99336f599ba46fc908e2ccae01fcafe88c))

## [0.3.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.2.2...v0.3.0) (2026-04-09)


### Features

* inventory management foundation — settings, article forms, detail page ([794d252](https://github.com/malarscouterna/ms-utrustning/commit/794d25211cf23e975d44710d83a140bc51b94a4f))
* **web,api:** browse page article links, edit forms with shared/per-item fields, bulk API ([f16783c](https://github.com/malarscouterna/ms-utrustning/commit/f16783cd6e0f4852bb7ae12f1bc3cb647074af25))


### Bug Fixes

* **web:** resolve pre-existing Svelte 5 reactivity warnings and type errors ([cd1401b](https://github.com/malarscouterna/ms-utrustning/commit/cd1401bdebe035a89761d36b24656599174541f3))

## [0.2.2](https://github.com/malarscouterna/ms-utrustning/compare/v0.2.1...v0.2.2) (2026-04-07)


### Bug Fixes

* return 403 instead of 500 for users from unconfigured groups ([adea258](https://github.com/malarscouterna/ms-utrustning/commit/adea258da55c0517d769895a3d71534608d85bea))
* **web:** mobile responsiveness overhaul ([d47a236](https://github.com/malarscouterna/ms-utrustning/commit/d47a23615b2ec17f28d208dbc9d4cda875bf28f9))

## [0.2.1](https://github.com/malarscouterna/ms-utrustning/compare/v0.2.0...v0.2.1) (2026-04-06)


### Bug Fixes

* improve mobile layout with bottom navigation bar ([29d9baa](https://github.com/malarscouterna/ms-utrustning/commit/29d9baa2e9b65a704efe694cba2ebe533f4c75fa))

## [0.2.0](https://github.com/malarscouterna/ms-utrustning/compare/v0.1.0...v0.2.0) (2026-04-06)


### Features

* add Swedish usage guide at /guide ([b424fab](https://github.com/malarscouterna/ms-utrustning/commit/b424fabd53501d5b674e716ab1a52df540f2fb53))
* browse page availability display and booking flow improvements ([61d3552](https://github.com/malarscouterna/ms-utrustning/commit/61d3552823a1d5937b8736526b0c42e14d5c8aa4))
* CSV import count column, browse page tracking mode differentiation ([bd10177](https://github.com/malarscouterna/ms-utrustning/commit/bd10177a3ef89b297d1d707f5f8b5b230d88150d))
* demo mode, env generator, and deployment hardening ([69fd31d](https://github.com/malarscouterna/ms-utrustning/commit/69fd31d4161774ed254d34b3b031e37a8f8ba183))
* **dev:** add hot reload for Go API and SvelteKit in Docker ([91d9d55](https://github.com/malarscouterna/ms-utrustning/commit/91d9d55b0fed74169d33ac0248e527f4eea9bd62))
* event history limit, draft cleanup, pickup revert ([2ad7853](https://github.com/malarscouterna/ms-utrustning/commit/2ad7853d90984e6f11426537177b384ae74662ad))
* refactor article status to separate condition from booking state ([fc4943b](https://github.com/malarscouterna/ms-utrustning/commit/fc4943b8504c8e465637a5118443f1aa3b7d0ee1))
* three-level approval flow with booking event history ([e1badaa](https://github.com/malarscouterna/ms-utrustning/commit/e1badaa808c43d497e72ecb797042622716da3eb))


### Bug Fixes

* dev persona cleanup, issues page scoping, seed script ([5d01202](https://github.com/malarscouterna/ms-utrustning/commit/5d01202d5965b8e62a9e5a3f2622903dc26df4ed))


### Performance Improvements

* **api:** share single Postgres container across all integration tests ([9d95d2d](https://github.com/malarscouterna/ms-utrustning/commit/9d95d2d31f230dba8c2882c1b57282676eea4801))

## 0.1.0 (2026-04-04)


### Features

* access control, dev persona switcher, and unit/project model ([ffa5624](https://github.com/malarscouterna/ms-utrustning/commit/ffa5624dcff6370a98e6c46da6b96f6476c3ecf8))
* API foundation — auth middleware, sqlc, test harness ([dd1b4bc](https://github.com/malarscouterna/ms-utrustning/commit/dd1b4bcfd2336b60ce90622114d6a361b0670a06))
* article browsing, API filtering, v0 versioning ([5b8a403](https://github.com/malarscouterna/ms-utrustning/commit/5b8a403cf56c2705aacb28f53bb6edee42ecccbe))
* article CRUD, CSV import, location/category management ([36ea3d7](https://github.com/malarscouterna/ms-utrustning/commit/36ea3d798e82d3b0a9c165d71ee349a541b22fbe))
* booking create, submit, update with availability and access control ([72692a8](https://github.com/malarscouterna/ms-utrustning/commit/72692a80c8d203f3192937f12dfd7894a0befaa5))
* booking pickup checklist with per-item status, swap, and quantity-tracked support ([146f041](https://github.com/malarscouterna/ms-utrustning/commit/146f041c60ff41ba1681a992ebbb3b9a5c432fb2))
* booking UI, copy, cancel, location-scoped availability ([0592f88](https://github.com/malarscouterna/ms-utrustning/commit/0592f886751bd0fb1e8d010a8aaac24ed5edca2c))
* initial project scaffold ([6c4828b](https://github.com/malarscouterna/ms-utrustning/commit/6c4828ba8e3b78981aacbfaa5abcb0bf658828e4))
* issue reporting via article events and unified status endpoint ([f1d734c](https://github.com/malarscouterna/ms-utrustning/commit/f1d734c3727daa5f674be3e4b287a9eb4406464c))
* OIDC authentication with ScoutID (Phase 3 Step 1) ([e69108d](https://github.com/malarscouterna/ms-utrustning/commit/e69108d666c30c78b4a8948be81527027c189918))
* pickup checklist and return flow with quantity-tracked support ([4cb8223](https://github.com/malarscouterna/ms-utrustning/commit/4cb8223b7b679484823297aab5011f96b42d4e45))
* Step 4 polish — approval badges, shared components, booking UX ([70b09a3](https://github.com/malarscouterna/ms-utrustning/commit/70b09a3599e32488f671085e6fffb9f4dc181475))
