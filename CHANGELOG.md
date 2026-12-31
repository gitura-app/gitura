# Changelog

## [2.16.0](https://github.com/gitura-app/gitura/compare/v2.15.1...v2.16.0) (2026-12-31)


### Features

* **grill:** let grills settle any topic, not just designs ([9329138](https://github.com/gitura-app/gitura/commit/9329138f2b76fbb51be6f461099cd7818e7aa689))
* **grill:** let grills settle any topic, not just designs ([#255](https://github.com/gitura-app/gitura/issues/255)) ([49aef5d](https://github.com/gitura-app/gitura/commit/49aef5de11d6bca86adc085f94d6ca2cfb5e858e))
* **guide:** keep guided review stops short enough to decide on ([b29ef53](https://github.com/gitura-app/gitura/commit/b29ef5359fd5eb9a8fdae3716eb430e604d76aac))
* **guide:** make guided reviews of large changes light enough to finish ([#257](https://github.com/gitura-app/gitura/issues/257)) ([0a12229](https://github.com/gitura-app/gitura/commit/0a12229f7d78d91862a3540604c47c98d262eb00))

## [2.15.1](https://github.com/gitura-app/gitura/compare/v2.15.0...v2.15.1) (2026-12-30)


### Bug Fixes

* **server:** count sign-in requests per IPv6 network ([c34e839](https://github.com/gitura-app/gitura/commit/c34e8396e7f3cccbc37559312649f53c9a968e5e))
* **server:** keep other browsers signed in when signing out of one ([dae25a4](https://github.com/gitura-app/gitura/commit/dae25a4d45d42b063055bb4aa1a5c8a60a9136ad))

## [2.15.0](https://github.com/gitura-app/gitura/compare/v2.14.0...v2.15.0) (2026-12-30)


### Features

* **inbox:** keep the whole conversation when an agent answers your reply ([#246](https://github.com/gitura-app/gitura/issues/246)) ([63b687f](https://github.com/gitura-app/gitura/commit/63b687f05a4053f5eb50d244d625621a609e6ba1))
* **inbox:** let agents reply in an item instead of replacing it ([7b7023e](https://github.com/gitura-app/gitura/commit/7b7023e21953db64c5b9d2baf63972eff0016b7d))
* **inbox:** show an item's responses and replies as a conversation ([30fdd7d](https://github.com/gitura-app/gitura/commit/30fdd7dd7c4b63224662587b64f9dd39ca20438f))
* **pr:** show a pull request's stack from the title strip ([84e342a](https://github.com/gitura-app/gitura/commit/84e342ad093be0e85c0baea77674dfb1fdcb395e))


### Bug Fixes

* **comments:** find code blocks the way the comment renders them ([a43da14](https://github.com/gitura-app/gitura/commit/a43da148dde39a81f3ef1e7e574ab8bec0176a2d))
* **comments:** keep link definitions in place and tilde tags out of the fence ([871ea87](https://github.com/gitura-app/gitura/commit/871ea870c8f54989204d15699f5d96b0888c39a1))
* **inbox:** open re-posted items on their new text, and tighten replies ([03d6844](https://github.com/gitura-app/gitura/commit/03d6844bd88d2f78a3ec7ea44dc738c1c818c865))
* **inbox:** stop an agent from replying endlessly without a response ([ff46314](https://github.com/gitura-app/gitura/commit/ff46314c87631b890e4c3f5ff5dfe497789a876e))
* **pr:** merge a stack only as the user saw it ([e6ae5a8](https://github.com/gitura-app/gitura/commit/e6ae5a838261f0e48402622889a84b68ee49a200))
* **pr:** merge pull requests that are in a GitHub stack ([8d83779](https://github.com/gitura-app/gitura/commit/8d8377943e5c815d6fb2dca303b7821cc3ff2633))
* **pr:** merge pull requests that are in a GitHub stack, and show the stack ([#247](https://github.com/gitura-app/gitura/issues/247)) ([43f4911](https://github.com/gitura-app/gitura/commit/43f491196a4cbdc8d54a2b046c6201c0b7b0f1ba))
* **pr:** open the checks beside their icon, as the stack does ([f2bfe39](https://github.com/gitura-app/gitura/commit/f2bfe3952e5082fd4f1c29f9bca81432d6cfda0e))
* **pr:** open the checks beside their icon, as the stack does ([#248](https://github.com/gitura-app/gitura/issues/248)) ([fc39fec](https://github.com/gitura-app/gitura/commit/fc39fece0ad6c992e41cdba7b82fadc090afee6d))
* **pr:** say how long to wait after a search rate limit ([4c3cea2](https://github.com/gitura-app/gitura/commit/4c3cea2e2fae04adbd05cd24cd923d1a0da080b2))
* **ui:** ask before losing work and give each surface one look ([2f89115](https://github.com/gitura-app/gitura/commit/2f89115e528ac90bc718fc94787a5f99ad1bb213))
* **ui:** ask before losing work, and make errors, dialogs and review states consistent ([#251](https://github.com/gitura-app/gitura/issues/251)) ([c4cf781](https://github.com/gitura-app/gitura/commit/c4cf781cc9efcc450c2af655eb49fafe952aaaea))
* **ui:** bring back the send-off of a submitted review ([bfcee4a](https://github.com/gitura-app/gitura/commit/bfcee4a17ac5d0a747f38c41c098bc3b93de9fff))
* **ui:** keep a review open when its pull request is reopened in another spelling ([2738f07](https://github.com/gitura-app/gitura/commit/2738f0798fb066d949ad7f81bda996f72a47b916))
* **ui:** strip the settings, io and not_found codes from errors ([b6a67ce](https://github.com/gitura-app/gitura/commit/b6a67ceaa8ab84ede138e956e71de859c9ea68ed))

## [2.14.0](https://github.com/gitura-app/gitura/compare/v2.13.0...v2.14.0) (2026-12-28)


### Features

* **desktop:** keep gitura running in the tray when its window closes ([d7b5ae9](https://github.com/gitura-app/gitura/commit/d7b5ae9db2bb0219997d4df9060b970126072517))
* **desktop:** see open inbox items in the tray, and keep gitura there when its window closes ([#244](https://github.com/gitura-app/gitura/issues/244)) ([768bbd2](https://github.com/gitura-app/gitura/commit/768bbd26cfcac118dc7123295dd7b6bc0228a8d3))
* **desktop:** show how many inbox items are open in the tray ([8f2987d](https://github.com/gitura-app/gitura/commit/8f2987df5bfaf7a0b2db1dd60fac041476a47628))
* **server:** attach a Linux server binary to each release ([e513f03](https://github.com/gitura-app/gitura/commit/e513f03cba81ca2180c3f7be4e322fcc583e8081))
* **server:** count visitors apart behind your own reverse proxy ([11b9c92](https://github.com/gitura-app/gitura/commit/11b9c92d83a1da710becc4865de1eb497732379e))
* **server:** make gitura practical to host behind your own proxy ([#241](https://github.com/gitura-app/gitura/issues/241)) ([8e3d7b7](https://github.com/gitura-app/gitura/commit/8e3d7b70384b112e4ddf73255cfa216e6f8320ec))
* **server:** sign in from a remote terminal with a pasted code ([c3bed08](https://github.com/gitura-app/gitura/commit/c3bed08f660ca407dd712b9d6e21e9d166b01d7f))
* **server:** sign in from a remote terminal without forwarding a port ([#243](https://github.com/gitura-app/gitura/issues/243)) ([9d5cf53](https://github.com/gitura-app/gitura/commit/9d5cf53fc43d0a66d22cdc8b25af22a3c4b64e9b))


### Bug Fixes

* **desktop:** recount the tray after a failed count ([370654d](https://github.com/gitura-app/gitura/commit/370654df137190a52856f06639c6dce3226fc9df))

## [2.13.0](https://github.com/gitura-app/gitura/compare/v2.12.0...v2.13.0) (2026-12-24)


### Features

* bind any shortcut to any keys, and repeat a move with a count ([0ac66ba](https://github.com/gitura-app/gitura/commit/0ac66ba53fc71e0eca7caab174ed7422036951f1))
* drive a review from the keyboard with any keys you like ([#239](https://github.com/gitura-app/gitura/issues/239)) ([19ad537](https://github.com/gitura-app/gitura/commit/19ad537a598aa9dfd96c5bcfec7e89bc38d9290e))
* refresh the page you're on with Ctrl+R ([9c6e27e](https://github.com/gitura-app/gitura/commit/9c6e27e3bb5d326fb70f1d0028d0480fc018daa9))
* reply to and resolve a review thread from the keyboard ([9698fd9](https://github.com/gitura-app/gitura/commit/9698fd9dbb8249a5bd31aec6292dd4dc658a428e))


### Bug Fixes

* keep counts, sequences and shortcut clashes to the view they belong to ([7731913](https://github.com/gitura-app/gitura/commit/773191355c295bce347e6f1928b89849a87ad2a0))
* reach Save with Tab and ignore a held key while recording a shortcut ([f0607ee](https://github.com/gitura-app/gitura/commit/f0607eec18c0d6ee0c212bd97f7248aa1182eb4d))

## [2.12.0](https://github.com/gitura-app/gitura/compare/v2.11.0...v2.12.0) (2026-12-23)


### Features

* list every check of a pull request in Overview and from the title strip ([0e2036b](https://github.com/gitura-app/gitura/commit/0e2036bd065e2498cb10e3d3c9602a7e99496cb8))
* see which checks ran, failed or are still running without leaving gitura ([#238](https://github.com/gitura-app/gitura/issues/238)) ([e96a30f](https://github.com/gitura-app/gitura/commit/e96a30f437069c4692891c656c5810fabe94c5f4))


### Bug Fixes

* **frontend:** keep a pull request row's icons apart on hover ([7422426](https://github.com/gitura-app/gitura/commit/74224268ec19f3e1f596d4cc14b04937b35048fb))
* **frontend:** return to the list when tapping Files or Conversation again on a phone ([#236](https://github.com/gitura-app/gitura/issues/236)) ([a3769de](https://github.com/gitura-app/gitura/commit/a3769de30a0eb0a4b7b44528ae3f01ad52c08df4))
* **frontend:** return to the list when the open view's bottom-bar button is tapped ([f385a2f](https://github.com/gitura-app/gitura/commit/f385a2f970a696e7a1952f19b6dd1a4bbc4cc89c))
* **ghapi:** link checks only to web addresses ([fd29f15](https://github.com/gitura-app/gitura/commit/fd29f152f0bf6a57719f94f9f12808bde21df24e))
* refresh a check's link when a re-run ends in the same state ([c572de7](https://github.com/gitura-app/gitura/commit/c572de7900b6a3cb6e7e6265d6c6a7d95465c4cc))

## [2.11.0](https://github.com/gitura-app/gitura/compare/v2.10.1...v2.11.0) (2026-12-22)


### Features

* **embed:** serve the UI and JSON routes to another program on this machine ([fc87555](https://github.com/gitura-app/gitura/commit/fc87555c8f81cf7d6eb72090c5840c52c862148c))
* **inbox:** say which repository and session an item came from ([0c2bdba](https://github.com/gitura-app/gitura/commit/0c2bdba263d1ff8c2ddb75425317b08d55bdc431))
* **proposals:** store the replies agents propose to review threads ([359cba3](https://github.com/gitura-app/gitura/commit/359cba37627bbe2a3b29695c86290ff26f6e0eb2))
* **review:** act only on the PR you're looking at, keep it live, and let agents propose replies ([#235](https://github.com/gitura-app/gitura/issues/235)) ([cec4ea6](https://github.com/gitura-app/gitura/commit/cec4ea6e5f17286ae628e1fd8b6c25fc8555a5e1))
* **review:** keep every review action on its own PR, live, with replies agents propose ([fae7773](https://github.com/gitura-app/gitura/commit/fae7773fee3b11feea4cd11204b08b295093f2fc))


### Bug Fixes

* **auth:** keep unsent reviews through a sign-in as the same account ([7d55e08](https://github.com/gitura-app/gitura/commit/7d55e08e6fc1b9df7366fbf96761fd637e1bfc90))
* **diff:** highlight what changed, not the re-indentation around it ([#232](https://github.com/gitura-app/gitura/issues/232)) ([a55ab37](https://github.com/gitura-app/gitura/commit/a55ab37820b5727e356c5f0193d96f30a2975c4f))
* **diff:** pair each changed line with its closest match, not the first ([e1b1650](https://github.com/gitura-app/gitura/commit/e1b165087c1036b25e08409888f70fcce83b99eb))
* **diff:** stop highlighting re-indentation next to a real word change ([0055c2b](https://github.com/gitura-app/gitura/commit/0055c2b2d8ef9f16fa589c4e280f9429da378856))
* **embed:** stay open while a review is unsent or a request runs ([f7587d3](https://github.com/gitura-app/gitura/commit/f7587d334167939df2b0e2d6249c3c60475c0641))
* **frontend:** act on what is on screen when a suggestion, merge or run is confirmed ([c5110b4](https://github.com/gitura-app/gitura/commit/c5110b4ee4de83a85424b8bb890fc154fd67459a))
* **frontend:** drop unsent replies when another account signs in ([cc5999c](https://github.com/gitura-app/gitura/commit/cc5999cf2e04b864be7d9ae9db625b3cccd7fa24))
* **ghapi:** read every comment of a long thread when loading a pending review ([11e1e8f](https://github.com/gitura-app/gitura/commit/11e1e8f7d7b38ea14c960fb97322edfa6c1c7311))
* **press:** close the stand-in inbox item with a note that matches the chosen action ([931c57d](https://github.com/gitura-app/gitura/commit/931c57d05c7b6ae4fe24a634ff59eb206db9860d))
* **press:** keep portrait clip sides even for the encoder ([9f4d33f](https://github.com/gitura-app/gitura/commit/9f4d33f51424e8d60954ae95512ac17a1c1c2369))
* **press:** keep portrait clips at their own size when building ([dbbe061](https://github.com/gitura-app/gitura/commit/dbbe0617eeb8d0a874308d7c05c65dfb0a0dd65f))
* **proposals:** keep proposals, attempts and embed on the GitHub account signed in ([7f90c8f](https://github.com/gitura-app/gitura/commit/7f90c8f26d871d7efb291f93fd3317dc784d3a4d))
* **proposals:** never post a reply twice or overwrite an earlier one ([bd8185e](https://github.com/gitura-app/gitura/commit/bd8185e5405f27f6631e2786ac8a5e36559871b2))
* **proposals:** work on one account throughout a post and notify only what is new ([6523014](https://github.com/gitura-app/gitura/commit/6523014018614d1d89150f6b9902f0d4c24004dc))
* **review:** bring in edited comments and keep the description being read ([6cef5ea](https://github.com/gitura-app/gitura/commit/6cef5ea51e1ee6ad635d4dd1d240628fb9cf8555))
* **review:** edit a pending review loaded from GitHub in place on submit ([80b9b37](https://github.com/gitura-app/gitura/commit/80b9b3759033ec3d534682a99a576ac86cc76591))
* **review:** keep a loaded review synced through failed discards and foreign submits ([c1a4880](https://github.com/gitura-app/gitura/commit/c1a48805d4229ee15a267e2065dfa3dd41c0b14f))
* **review:** keep restored replies visible and editable in every case ([27176c6](https://github.com/gitura-app/gitura/commit/27176c61331bd9a14db67426b97c5f91f4724c8d))
* **review:** load pending reviews that reply to existing threads ([934b1c0](https://github.com/gitura-app/gitura/commit/934b1c0e6076e57e75f3d924fd13ff3ff34f2876))
* **review:** load pending reviews with replies and edit them in place on submit ([#234](https://github.com/gitura-app/gitura/issues/234)) ([f63d3a3](https://github.com/gitura-app/gitura/commit/f63d3a383abaaaf346ef0c5bc62482da537da3fe))
* **review:** target draft edits by the backend's draft ID ([2a770d8](https://github.com/gitura-app/gitura/commit/2a770d87133da0fa41d7599e7405a2a0026f5c0b))

## [2.10.1](https://github.com/gitura-app/gitura/compare/v2.10.0...v2.10.1) (2026-12-21)


### Bug Fixes

* **press:** close a card's frame span at its part's end when the cut drops its hide ([08ab2be](https://github.com/gitura-app/gitura/commit/08ab2be5ef97de30ca79787dce1679deb0da3ae9))
* **press:** keep the demo sync flash visible over a pre-shown card ([#230](https://github.com/gitura-app/gitura/issues/230)) ([994197d](https://github.com/gitura-app/gitura/commit/994197d56419ba220038dffb9f84546203acdca1))
* **press:** keep the sync flash above a pre-shown card ([cac52bb](https://github.com/gitura-app/gitura/commit/cac52bb2de327ab0537c159f855e3d14ba3ddf98))
* **press:** reset the demo camera when a scene fails or the overlay is re-injected ([8fdd651](https://github.com/gitura-app/gitura/commit/8fdd6511190691aec71763dff12b169c28bc2ffd))

## [2.10.0](https://github.com/gitura-app/gitura/compare/v2.9.0...v2.10.0) (2026-12-21)


### Features

* **grill:** ask every independent question in a round, not up to three ([4cb05da](https://github.com/gitura-app/gitura/commit/4cb05dae2ddf8f964fa1372e41eff2093c8d8f50))
* **grill:** let the agent choose between another round and finishing the grill ([#224](https://github.com/gitura-app/gitura/issues/224)) ([bad30db](https://github.com/gitura-app/gitura/commit/bad30dbd58b0c36db16327d880a422fe2ddb2660))
* **grill:** let the agent choose between another round and the design doc ([b3927f8](https://github.com/gitura-app/gitura/commit/b3927f85b2067a651aa808d65f3e34b29d6ca76e))


### Bug Fixes

* **frontend:** capitalize the app name in the PWA manifest and page title ([41311c2](https://github.com/gitura-app/gitura/commit/41311c2226f11d4a64554400c7fe79dd067c7ef5))
* **frontend:** capitalize the app name in the PWA manifest and page title ([#226](https://github.com/gitura-app/gitura/issues/226)) ([2796c28](https://github.com/gitura-app/gitura/commit/2796c2839cfa11acec4bbef0035b31ca4773ef64))
* **frontend:** drop the backLabel comment that restated the prop ([5a99030](https://github.com/gitura-app/gitura/commit/5a99030e8357608b73c6b0849adaf992b076033a))
* **frontend:** give grills and guided reviews a back arrow on desktop ([#225](https://github.com/gitura-app/gitura/issues/225)) ([6d7f519](https://github.com/gitura-app/gitura/commit/6d7f519d030041ac9c750cccbcb7e30aabd0ea61))
* **frontend:** keep the questions in view while the first visual is drawn ([#222](https://github.com/gitura-app/gitura/issues/222)) ([3e6754f](https://github.com/gitura-app/gitura/commit/3e6754f328fc4ff48c80fdd6465e1026fa71ad45))
* **frontend:** keep Visualize busy until the requested draw shows up ([244a427](https://github.com/gitura-app/gitura/commit/244a427de791fc818a6879c6a6cb25e6c05fffad))
* **frontend:** mark the grill as drawing as soon as the draw is asked for ([5fde491](https://github.com/gitura-app/gitura/commit/5fde491aedbd0c5eb049e0a2b9b40bf02b9662d3))
* **frontend:** open the visual pane when a failed first draw left a reason ([7e80f95](https://github.com/gitura-app/gitura/commit/7e80f95f65ad8ba011d6ce2b50c1099cc36bf760))
* **frontend:** show the back arrow on grills and guided reviews on desktop ([4499f59](https://github.com/gitura-app/gitura/commit/4499f59e659f50f86d4939f23960f2b3090e486d))
* **frontend:** stay on the questions while the first visual is drawn ([5fe8fb8](https://github.com/gitura-app/gitura/commit/5fe8fb8fb73225cccfa4d84d709cf2e829c3b024))
* **grill:** call the end-of-grill action Finish grill ([bb56e22](https://github.com/gitura-app/gitura/commit/bb56e2241c7d4b6966e16c762f5437984293872e))
* **grill:** close the grill's editors once a finish waits ([d4bb544](https://github.com/gitura-app/gitura/commit/d4bb544f99c21709ace6a6c0ce9612231446168c))
* **grill:** reject the user's input on the server while a finish waits ([140f26a](https://github.com/gitura-app/gitura/commit/140f26a5a6552094c9362b4fd4d4c64853380220))

## [2.9.0](https://github.com/gitura-app/gitura/compare/v2.8.2...v2.9.0) (2026-12-17)


### Features

* **dev:** sign in to the server build without GitHub ([16f1566](https://github.com/gitura-app/gitura/commit/16f156689349be22f521398c25a59500b48d3aac))
* **dev:** sign in to the server build without GitHub ([#205](https://github.com/gitura-app/gitura/issues/205)) ([f74809c](https://github.com/gitura-app/gitura/commit/f74809c1f028c4922c274762c2f2283838c4e6aa))
* **review:** show merge conflicts in place of the merge button ([f108c18](https://github.com/gitura-app/gitura/commit/f108c185bd637b76685c524f8a3456412f124d2d))
* **review:** warn about merge conflicts before you try to merge ([#207](https://github.com/gitura-app/gitura/issues/207)) ([f108c18](https://github.com/gitura-app/gitura/commit/f108c185bd637b76685c524f8a3456412f124d2d))


### Bug Fixes

* **frontend:** fail the staged Go check on files gofmt can't parse ([288c7ba](https://github.com/gitura-app/gitura/commit/288c7ba05c6e429cc9d7d541a9180704bdb58763))
* **frontend:** give danger text a colour that reads in dark mode ([21703ec](https://github.com/gitura-app/gitura/commit/21703ec9b7f8e500db27bec67fcfbe3289707301))
* **grill:** confirm writing the design doc in a dialog ([8ba7523](https://github.com/gitura-app/gitura/commit/8ba7523d08aa210a1b4c7cdc64dc8c3ba6a3ca5a))
* **grill:** let update_grill acknowledge the sends it handles ([5e5df51](https://github.com/gitura-app/gitura/commit/5e5df514bbdf1ba225be0bc32f1d26eda050abe4))
* **grill:** unblock sending after a round and confirm the doc in a dialog ([#204](https://github.com/gitura-app/gitura/issues/204)) ([e5494f6](https://github.com/gitura-app/gitura/commit/e5494f64bd506e72b9c582579b599c9a5d584f12))
* **hooks:** report Go files gofmt can't parse back to the agent ([b2c9306](https://github.com/gitura-app/gitura/commit/b2c930695e903744f620888f0be6d7dec4e3c844))
* **inbox:** reject posts that aren't valid UTF-8 ([e3d113d](https://github.com/gitura-app/gitura/commit/e3d113d0b0955d7054c0c73f4a4c6e5f3e4d515b))
* **markdown:** copy code blocks through copyText ([d59800d](https://github.com/gitura-app/gitura/commit/d59800dbebe676c7912f9a697dea22ffd4e3a703))
* **release:** stamp the release version into the platform build files ([7744e11](https://github.com/gitura-app/gitura/commit/7744e111072baa6776d8e51c99112be96f08014e))

## [2.8.2](https://github.com/gitura-app/gitura/compare/v2.8.1...v2.8.2) (2026-12-16)


### Bug Fixes

* **frontend:** paint the phone's system bars in the theme's background ([ac2bcd4](https://github.com/gitura-app/gitura/commit/ac2bcd47159e51ff2493421fcf6d200f51e9984d))
* **frontend:** paint the phone's system bars in the theme's background ([#202](https://github.com/gitura-app/gitura/issues/202)) ([135379a](https://github.com/gitura-app/gitura/commit/135379ad663076edf9abab3f1c5002fc3d97fa4e))

## [2.8.1](https://github.com/gitura-app/gitura/compare/v2.8.0...v2.8.1) (2026-12-16)


### Bug Fixes

* **frontend:** keep long grill topics from widening the grills page on phones ([655fcda](https://github.com/gitura-app/gitura/commit/655fcda4e59c4cfd75302c1d0fe9928b9b24afe3))
* **frontend:** keep long grill topics from widening the grills page on phones ([#200](https://github.com/gitura-app/gitura/issues/200)) ([1298989](https://github.com/gitura-app/gitura/commit/1298989bf92654ae92a54da63ac686467b44dfc4))

## [2.8.0](https://github.com/gitura-app/gitura/compare/v2.7.0...v2.8.0) (2026-12-15)


### Features

* **frontend:** collapse comments outside the diff when all are resolved ([3c95de9](https://github.com/gitura-app/gitura/commit/3c95de9bd5a2735013e779153b3f3f0d4665b1f4))
* **frontend:** collapse comments outside the diff when all are resolved ([#196](https://github.com/gitura-app/gitura/issues/196)) ([e36b1c2](https://github.com/gitura-app/gitura/commit/e36b1c27745f402f201f70d6bce47f9f344cbf10))
* **frontend:** make the server build installable as a PWA ([ac71d9b](https://github.com/gitura-app/gitura/commit/ac71d9b7cba364e5b80e89c6b17c97fa37e1b60b))
* **frontend:** make the server build installable as a PWA ([#199](https://github.com/gitura-app/gitura/issues/199)) ([3148a40](https://github.com/gitura-app/gitura/commit/3148a40a1e5ea6e443676a02499c92f077b2cc4f))


### Bug Fixes

* **frontend:** put the visual's feedback pane on the left ([9681e3f](https://github.com/gitura-app/gitura/commit/9681e3f8fd830e1467dcef3db42f4be89b80ea07))
* **frontend:** put the visual's feedback pane on the left ([#198](https://github.com/gitura-app/gitura/issues/198)) ([87c430c](https://github.com/gitura-app/gitura/commit/87c430c0829ad7f9ca75aa962d66a32f25e7bda0))

## [2.7.0](https://github.com/gitura-app/gitura/compare/v2.6.0...v2.7.0) (2026-12-15)


### Features

* **desktop:** notify when agents need you or a command run ends ([56f29c5](https://github.com/gitura-app/gitura/commit/56f29c584192fee153f43eead7b7c64146a40e3d))
* **frontend:** add notification settings and a web push switch ([a0b3da0](https://github.com/gitura-app/gitura/commit/a0b3da068810a40b9a4b8e4247ca6d92656cd950))
* **frontend:** keep web push per account and turn it off on sign-out ([59a5eb9](https://github.com/gitura-app/gitura/commit/59a5eb9f25802b7bca6dc2640f44c25c8fadaab5))
* notify you when an agent needs you, on the desktop and in the browser ([#193](https://github.com/gitura-app/gitura/issues/193)) ([89ee3d8](https://github.com/gitura-app/gitura/commit/89ee3d85604e708aa01fa16373febfae4e366d2b))
* **server:** send notifications to browsers with web push ([dfe4339](https://github.com/gitura-app/gitura/commit/dfe4339b9f13491ec4b8928693c8dac16af0d714))


### Bug Fixes

* **desktop:** check the notification switch after macOS answers the permission prompt ([b94be6d](https://github.com/gitura-app/gitura/commit/b94be6d8ed1ca3895be8a2b5adc61c40c3001b03))
* **desktop:** keep inbox posts made after startup when the first poll fails ([d391e29](https://github.com/gitura-app/gitura/commit/d391e29658a3e6292c7aa41f20896adefca384c8))
* **desktop:** keep notifications off while settings.toml couldn't be read ([5d75dbf](https://github.com/gitura-app/gitura/commit/5d75dbf13434ad54372d774dfe6490a811695331))
* **desktop:** notify when an agent reopens grill questions ([43d33f5](https://github.com/gitura-app/gitura/commit/43d33f593b5086505405fe4208e3e810a7087cfd))
* **desktop:** show notifications off the path of the write that raised them ([7d3dc34](https://github.com/gitura-app/gitura/commit/7d3dc347a92d9a63e20f4d259942ddf981385b72))
* **desktop:** skip notifications the user turned off, or whose settings can't be read ([20ce1a7](https://github.com/gitura-app/gitura/commit/20ce1a7c08cee275d8fa86afea3978313af89708))
* **desktop:** tell old inbox posts apart by the event log, not the clock ([b96bbd4](https://github.com/gitura-app/gitura/commit/b96bbd448527c5395ab4431193135c20347efb88))
* **frontend:** bound push cleanup on sign-out and enroll only the account that opted in ([a9f9c86](https://github.com/gitura-app/gitura/commit/a9f9c86609713551766a59e23aae602160faf063))
* **frontend:** claim this browser's push subscription for the signed-in user ([04cc6b6](https://github.com/gitura-app/gitura/commit/04cc6b677e6791c9cb1695617b47d28e59ea77c1))
* **frontend:** drop a leftover push subscription before turning push on ([f985075](https://github.com/gitura-app/gitura/commit/f9850754e1eeca7415479576e04874ea202a9233))
* **frontend:** track the web push service worker and icon ([8f89791](https://github.com/gitura-app/gitura/commit/8f89791860e43bb60ffaa647ef21dcd4dd20f001))
* **frontend:** wrap long words in comment and thread markdown ([4f2d7c7](https://github.com/gitura-app/gitura/commit/4f2d7c74332776b53c1893259d37a5c87cef0bc5))
* **frontend:** wrap long words in markdown bodies ([a8c6d54](https://github.com/gitura-app/gitura/commit/a8c6d546538bec4e379bc949b3b44093cee5f1d8))
* **frontend:** wrap long words in markdown bodies ([#194](https://github.com/gitura-app/gitura/issues/194)) ([0cd39e4](https://github.com/gitura-app/gitura/commit/0cd39e4dbed80786d104b37fd5a562c2bc7b36be))
* **server:** keep each web push endpoint with the account that enrolled it ([f56f588](https://github.com/gitura-app/gitura/commit/f56f588993ab47c6698c24bca415f86f83afef91))
* **server:** keep push on in at most 10 browsers per account ([98dc855](https://github.com/gitura-app/gitura/commit/98dc8550cf4986cafe7b81c111edf807f19330d2))
* **server:** keep web push on public addresses and send to each browser at once ([a2e4e94](https://github.com/gitura-app/gitura/commit/a2e4e94ba47b6aac66b712d96c2ed15e54190a36))
* **server:** refuse IANA's dummy IPv6 prefix for push endpoints ([2a96ef8](https://github.com/gitura-app/gitura/commit/2a96ef88664a135294ca4981c50e13bc7b6aa3b0))
* **server:** refuse special-purpose ranges for push endpoints and log redirects ([f6de97b](https://github.com/gitura-app/gitura/commit/f6de97b3352771f4e60ad7979b286b600b06db63))

## [2.6.0](https://github.com/gitura-app/gitura/compare/v2.5.0...v2.6.0) (2026-12-15)


### Features

* **desktop:** connect to a gitura server from the command line ([f371a8b](https://github.com/gitura-app/gitura/commit/f371a8b9361fce540403aa25bfcdfac9092afbc5))
* **desktop:** connect to a gitura server from the command line ([#191](https://github.com/gitura-app/gitura/issues/191)) ([fe56b8d](https://github.com/gitura-app/gitura/commit/fe56b8d14c5d757752eebaf6346a0d2966689214))


### Bug Fixes

* **desktop:** compare the saved server by its normalized address ([5229846](https://github.com/gitura-app/gitura/commit/52298462cc66da212537b5a4d2e7225fdd9c91a0))
* **desktop:** keep a server gitura connect saved when Settings disconnects ([41d5c5b](https://github.com/gitura-app/gitura/commit/41d5c5b2eee97f8699d94eec2a20d68dd8a9a773))
* **desktop:** keep the server setting until gitura disconnect can sign out ([387e62e](https://github.com/gitura-app/gitura/commit/387e62e3af4b55612b780659ed9c0323177e1bf6))
* **desktop:** keep the setting when gitura disconnect can't sign the bridge out here ([14e33ab](https://github.com/gitura-app/gitura/commit/14e33abb6846b5525c162ce712e18b2e4087353c))
* **desktop:** sign the app out under the sign-in lock refreshes take ([e8ac0d0](https://github.com/gitura-app/gitura/commit/e8ac0d05550b66312ad689d97031d16b59d0a29d))
* **desktop:** warn when gitura disconnect finds no sign-in to revoke ([7bc924b](https://github.com/gitura-app/gitura/commit/7bc924bb74e2da9c8f112a1ac35641cb325fafb8))
* **remote:** forget a sign-in another process deleted ([72e6fcf](https://github.com/gitura-app/gitura/commit/72e6fcf34f672779bd2c8571062577bc5f64b41f))

## [2.5.0](https://github.com/gitura-app/gitura/compare/v2.4.0...v2.5.0) (2026-12-15)


### Features

* **pr-list:** hide PRs and repos you never act on ([#188](https://github.com/gitura-app/gitura/issues/188)) ([465c7d7](https://github.com/gitura-app/gitura/commit/465c7d710fa92750d10fc3391220a50edba17e70))
* **pr-list:** ignore a pull request or a whole repository ([043037e](https://github.com/gitura-app/gitura/commit/043037ef92adb395c34f7ecfb1a348f8d4beb73e))
* **server:** run the server on Laravel Cloud's cheaper MySQL ([#190](https://github.com/gitura-app/gitura/issues/190)) ([f7aae31](https://github.com/gitura-app/gitura/commit/f7aae31098a620431fe47ca6a38103e808916eda))
* **server:** run the server on MySQL as well as Postgres ([8099e70](https://github.com/gitura-app/gitura/commit/8099e70b119a37be536b8131c2287dd63311a374))


### Bug Fixes

* **pr-list:** add and remove ignored entries one at a time ([d82be03](https://github.com/gitura-app/gitura/commit/d82be03d621648624553d3f45f5d0679d509a436))
* **pr-list:** cap ignored entries at GitHub's name lengths and 1000 per user ([671f8d2](https://github.com/gitura-app/gitura/commit/671f8d2e4061d8c8045c7061fa9e5ac5621267f6))
* **pr-list:** drop ignore-list answers that arrive after sign-out ([dfbfe16](https://github.com/gitura-app/gitura/commit/dfbfe162d8dac61519455db58323275eaa52099c))
* **pr-list:** fall back to the saved ignore list and keep focus in an emptied list ([5c40f5e](https://github.com/gitura-app/gitura/commit/5c40f5ed7af1c6d5a023a050bc9b8c26224170f7))
* **pr-list:** forget the ignored list on sign-out ([bc24935](https://github.com/gitura-app/gitura/commit/bc24935eacdf67c98d0b070d8e14f97a5f04f6fc))
* **pr-list:** offer Undo once the ignore is saved and keep the list after a failed sign-out ([564f1d9](https://github.com/gitura-app/gitura/commit/564f1d91975bda8f4b08973f2d8cf340902fc380))
* **pr-list:** save ignored entries in the order the user made them ([d2fcd85](https://github.com/gitura-app/gitura/commit/d2fcd850d8a76ae198e762d504957c907be38631))
* **pr-list:** share one ignore menu across the rows ([8e3c7da](https://github.com/gitura-app/gitura/commit/8e3c7daa7d1a3aa3ac2ac9f76b0d3499c9888803))
* **server:** compare strings byte for byte on MySQL ([18d2f66](https://github.com/gitura-app/gitura/commit/18d2f66bc2fa3a1bfe841eb29f737e49bf309751))
* **server:** stop concurrent writes to one item deadlocking on MySQL ([80542eb](https://github.com/gitura-app/gitura/commit/80542eb6cec3d28e2a046a5724187fd1d6784154))

## [2.4.0](https://github.com/gitura-app/gitura/compare/v2.3.0...v2.4.0) (2026-12-14)


### Features

* answer the server's inbox, reviews and grills from the desktop app on any computer ([#186](https://github.com/gitura-app/gitura/issues/186)) ([0fddf96](https://github.com/gitura-app/gitura/commit/0fddf96c1b1555563d8bc0bd3adf8a703fb25730))
* **desktop:** follow a gitura server from the desktop app ([29e3282](https://github.com/gitura-app/gitura/commit/29e328241b9a8cfeb7aab14dffbc39e6f41a0491))
* **server:** give desktop apps their own sign-in and /api routes ([006a619](https://github.com/gitura-app/gitura/commit/006a6196bbcec419620a7d956739d49aa7ac9ebf))


### Bug Fixes

* **desktop:** check the server serves desktop apps before following it ([c82790f](https://github.com/gitura-app/gitura/commit/c82790fcfce94782165d1c349975cee7b06b1220))
* **desktop:** harden following a gitura server ([96fd320](https://github.com/gitura-app/gitura/commit/96fd320bf669bf44532e9221d04d79ea8225d703))
* **desktop:** let the latest connect or disconnect win ([493c02f](https://github.com/gitura-app/gitura/commit/493c02ff1c44fdab170b37b563d90a2270c89d20))
* **desktop:** require https and serialize disconnects for a followed server ([d3b1b1b](https://github.com/gitura-app/gitura/commit/d3b1b1b57a27e0fe3af9b9f91aacd6983ed2fa89))
* **desktop:** serialize and report a failed connect's sign-out ([cccb442](https://github.com/gitura-app/gitura/commit/cccb442faa6a57405246aafb931ef671288c9ca1))

## [2.3.0](https://github.com/gitura-app/gitura/compare/v2.2.0...v2.3.0) (2026-12-14)


### Features

* **inbox:** post from the CLI to a gitura server ([f0c69b3](https://github.com/gitura-app/gitura/commit/f0c69b359ab96f2623aea7f9ea203f236ecc6904))
* **inbox:** send scripts' inbox posts to the gitura server their agents use ([#182](https://github.com/gitura-app/gitura/issues/182)) ([bd0dc66](https://github.com/gitura-app/gitura/commit/bd0dc66acb2a672565121139e7b043692fa8df69))


### Bug Fixes

* **deps:** bump golang.org/x/net to v0.64.0 for GO-2026-7051 ([e02c117](https://github.com/gitura-app/gitura/commit/e02c117c5c4ecad746128e8ddb6a156724fcc53d))
* turn main green again (flaky bridge sign-in test, x/net GO-2026-7051) ([#183](https://github.com/gitura-app/gitura/issues/183)) ([2d8f1d6](https://github.com/gitura-app/gitura/commit/2d8f1d65b3864e220dd38699df506a638499f736))


### Performance Improvements

* **nix:** cut flake package rebuilds from ~5 min to ~1.5 min ([acdc47e](https://github.com/gitura-app/gitura/commit/acdc47e54bb13dc5f309f7dd919fe0b2785d9f40))
* **nix:** cut flake package rebuilds from ~5 min to ~1.5 min ([#180](https://github.com/gitura-app/gitura/issues/180)) ([c0c5773](https://github.com/gitura-app/gitura/commit/c0c57731f08260f9819d6ce4991901b8e681e0f1))

## [2.2.0](https://github.com/gitura-app/gitura/compare/v2.1.1...v2.2.0) (2026-12-10)


### Features

* **nix:** add a headless bridge package ([7728ddc](https://github.com/gitura-app/gitura/commit/7728ddc0c0a2f657d7deacbba93187e41934d11c))
* **nix:** run the remote bridge on headless hosts without GTK or WebKit ([#178](https://github.com/gitura-app/gitura/issues/178)) ([118f25c](https://github.com/gitura-app/gitura/commit/118f25c353e5a6351ebcb9a6ffc3404a3f167d4a))


### Bug Fixes

* **nix:** install the binary as gitura ([efbcbf5](https://github.com/gitura-app/gitura/commit/efbcbf50eda30a2ae5bbc07180226c805852a270))

## [2.1.1](https://github.com/gitura-app/gitura/compare/v2.1.0...v2.1.1) (2026-12-10)


### Bug Fixes

* **ui:** make scrollbars look the same in the window and browser tabs ([#176](https://github.com/gitura-app/gitura/issues/176)) ([5834e21](https://github.com/gitura-app/gitura/commit/5834e2191d75dcdec113a27ad46cb21a3b0c0b13))
* **ui:** style scrollbars the same in the window and browser tabs, and keep code blocks' scrollbar at their edge ([865d031](https://github.com/gitura-app/gitura/commit/865d0315139c3297765704be6b9d8d797db2c012))

## [2.1.0](https://github.com/gitura-app/gitura/compare/v2.0.0...v2.1.0) (2026-12-10)


### ⚠ BREAKING CHANGES

* **server:** sign users in with an OAuth App and the repo scope ([#164](https://github.com/gitura-app/gitura/issues/164))
* **server:** point GITHUB_CLIENT_ID and GITHUB_CLIENT_SECRET at a GitHub OAuth App; users signed in through the GitHub App sign in again once their token expires.

### Features

* **inbox:** let agents behind the remote bridge get answers through reply_command ([#172](https://github.com/gitura-app/gitura/issues/172)) ([7b30b5f](https://github.com/gitura-app/gitura/commit/7b30b5f4b3bd5bd1bf3d456d2a195a6744b7f282))
* **inbox:** run reply commands on the bridge's machine for server items ([1d20237](https://github.com/gitura-app/gitura/commit/1d202375b8d531b39edc551bf4c0b998bf5b90db))
* **inbox:** stop bridge reply commands from the server tab ([1e032a4](https://github.com/gitura-app/gitura/commit/1e032a42a9e5c6bec15ca2026839dfb82ab43823))
* **mcp:** find a file sign-in without --sign-in-file ([10828e8](https://github.com/gitura-app/gitura/commit/10828e8d72e9f0de7762460c56ddc37020f7253b))
* **mcp:** sign the remote bridge in on headless hosts ([50b5499](https://github.com/gitura-app/gitura/commit/50b549933ae73d26fe9496dcf54920b3e551e71e))
* **mcp:** sign the remote bridge in on headless hosts over SSH and WSL ([#173](https://github.com/gitura-app/gitura/issues/173)) ([7f9c01e](https://github.com/gitura-app/gitura/commit/7f9c01e428c4e9b9aa90768d2f54e8995184ea07))
* **mobile:** bottom tab bar and one-pane back arrow on phones ([835b674](https://github.com/gitura-app/gitura/commit/835b6742f0337c743162b1b78ecf06e0253cfeb0))
* **mobile:** design grills one question at a time on phones ([633981e](https://github.com/gitura-app/gitura/commit/633981ef8b4f42d30018a72660724877939cb9ec))
* **mobile:** finger-sized controls and the whole PR title on phones ([#165](https://github.com/gitura-app/gitura/issues/165)) ([262edc3](https://github.com/gitura-app/gitura/commit/262edc358cf1df090a32204421fa17170fc8a501))
* **mobile:** guided reviews show the stop list, then one stop, on phones ([12eb2af](https://github.com/gitura-app/gitura/commit/12eb2af4c8cca70f2ec0c784e238757ab45e067b))
* **mobile:** inbox list, then the item full width on phones ([6130b22](https://github.com/gitura-app/gitura/commit/6130b227178b070a86378ffae59aebe6cd1206d7))
* **mobile:** one-column diff and file list first in PR review on phones ([3345a72](https://github.com/gitura-app/gitura/commit/3345a72cdcbd92e8f9c71a62acd1c1c7fc08e6da))
* **mobile:** PR list first on phones, filters behind a button ([1127ee2](https://github.com/gitura-app/gitura/commit/1127ee2d46e03e24bdf0fece9d8215ba0e145464))
* **mobile:** settings sections one at a time on phones ([e3d655c](https://github.com/gitura-app/gitura/commit/e3d655c71fb875be28762b9fcfa1869fd3cb74ec))
* **mobile:** touch-size controls and the full PR title on phones ([b0455f4](https://github.com/gitura-app/gitura/commit/b0455f40b8aa9ee2742c3c7c2ee4f88ac418c96d))
* **mobile:** use gitura from a phone, with a bottom tab bar and one pane at a time ([#160](https://github.com/gitura-app/gitura/issues/160)) ([c060496](https://github.com/gitura-app/gitura/commit/c0604963915e926b41b841b3b25b90ebf2373476))
* **remote:** stop running reply commands on a second signal ([44481c8](https://github.com/gitura-app/gitura/commit/44481c8e0e365637978cf4d96d9091496e2b2d2e))
* **server:** greet signed-out visitors with the gitura landing page ([#159](https://github.com/gitura-app/gitura/issues/159)) ([7ec6c5e](https://github.com/gitura-app/gitura/commit/7ec6c5ed3ad786cfda76c0fba16f4c780181d0ee))
* **server:** show signed-out visitors the website's landing page ([64d8c3d](https://github.com/gitura-app/gitura/commit/64d8c3d058af0f9ac53d96b98b56c01e89a0ae60))
* **server:** sign users in with an OAuth App and the repo scope ([3d141f5](https://github.com/gitura-app/gitura/commit/3d141f5de938e9680ac98e294fa1d44697864448))
* **server:** sign users in with an OAuth App and the repo scope ([#164](https://github.com/gitura-app/gitura/issues/164)) ([84ebe9d](https://github.com/gitura-app/gitura/commit/84ebe9d93102329af8d85076162fb3cc9ad7205e))
* **shell:** hide the guided reviews button until one exists ([a8c87b5](https://github.com/gitura-app/gitura/commit/a8c87b5d600a081761cf2ed109d78e983d465593))


### Bug Fixes

* **remote:** delete the kept reply commands of items that are done ([36cdeae](https://github.com/gitura-app/gitura/commit/36cdeae8b7c1cdbb317d3c6ac286198815c25c5a))
* **remote:** sign the bridge in again as the same OAuth client ([dc0751e](https://github.com/gitura-app/gitura/commit/dc0751e0c648b06c039412b224957e729bc3da7b))
* **server:** answer GitHub errors with 424 so their message reaches the tab ([62fdd72](https://github.com/gitura-app/gitura/commit/62fdd7271638807731a894bc8d99b4822eb82bb2))
* **server:** answer GitHub errors with 424 so their message reaches the tab ([#163](https://github.com/gitura-app/gitura/issues/163)) ([550f4c2](https://github.com/gitura-app/gitura/commit/550f4c291cf037683cef0ed589faf37cde57e4b5))
* **server:** revoke only the server's GitHub token when deleting an account ([c45d96b](https://github.com/gitura-app/gitura/commit/c45d96b78ea60289a3996408e0c0b78036356c03))
* **server:** show the gitura logo as the tab icon in the app ([ef6ff51](https://github.com/gitura-app/gitura/commit/ef6ff510db9daedf0e03292a4c219307abe9af78))
* **server:** show the gitura logo as the tab icon in the app ([#174](https://github.com/gitura-app/gitura/issues/174)) ([a75aa3c](https://github.com/gitura-app/gitura/commit/a75aa3c208bdc77e2af0e9a4b0756f094fc285df))
* **shell:** line the title strip's actions up with the toolbar below ([07611af](https://github.com/gitura-app/gitura/commit/07611afa3cc22ae7db95945f6e2a3f43d58dd1e1))
* **shell:** line up the title strip's buttons with the toolbar below ([#175](https://github.com/gitura-app/gitura/issues/175)) ([8bfe167](https://github.com/gitura-app/gitura/commit/8bfe167fea357cec457f06fc583bd84f699f5a19))
* **shell:** stop the rail and account menus flashing a scrollbar as they open ([6ef47d2](https://github.com/gitura-app/gitura/commit/6ef47d2b6ac7027f7c10607f6366b736dbf567e6))
* **shell:** stop the rail and account menus flashing a scrollbar as they open ([#166](https://github.com/gitura-app/gitura/issues/166)) ([a776d25](https://github.com/gitura-app/gitura/commit/a776d255a37bc72eef9475d3551d7ede03613871))
* **ui:** keep the menus' rise-in without flashing a scrollbar ([7f0c7f2](https://github.com/gitura-app/gitura/commit/7f0c7f2a3bf29bf8411b3974198fd77b7d31cb7d))
* **ui:** keep the menus' rise-in without flashing a scrollbar ([#169](https://github.com/gitura-app/gitura/issues/169)) ([f44c225](https://github.com/gitura-app/gitura/commit/f44c2258f1f360cccaca0e25f2580c992b524fc9))


### Miscellaneous Chores

* release 2.1.0 ([accf098](https://github.com/gitura-app/gitura/commit/accf09843c39dce089ecb59fb08895bc9595a84a))

## [2.0.0](https://github.com/gitura-app/gitura/compare/v1.21.0...v2.0.0) (2026-12-10)


### ⚠ BREAKING CHANGES

* run gitura as a public multi-user service on Laravel Go, keeping the desktop app ([#158](https://github.com/gitura-app/gitura/issues/158))

### Features

* run gitura as a public multi-user service on Laravel Go, keeping the desktop app ([#158](https://github.com/gitura-app/gitura/issues/158)) ([74a1b9b](https://github.com/gitura-app/gitura/commit/74a1b9bc1f752d35d99959a5b8cdf8c825913e15))
* **server:** browser stand-ins for file dialogs and links ([caee602](https://github.com/gitura-app/gitura/commit/caee6021931995e8b3c330ac72593b96048460df))
* **server:** one shared gitura in a browser tab for every workstation and agent ([#156](https://github.com/gitura-app/gitura/issues/156)) ([3033987](https://github.com/gitura-app/gitura/commit/303398763838b75d35208c0604a18f8fa0e725b1))
* **server:** run gitura as a server behind an authenticating proxy ([fb89c8c](https://github.com/gitura-app/gitura/commit/fb89c8c44cceedba009af791869ff62dd9dd1594))


### Bug Fixes

* **frontend:** keep the diff toolbar's controls in place as you step through files ([4ef606e](https://github.com/gitura-app/gitura/commit/4ef606e9bd0087b97c1938ea6b900f433a59d9b9))
* **frontend:** keep the diff toolbar's controls in place as you step through files ([#154](https://github.com/gitura-app/gitura/issues/154)) ([ba5136d](https://github.com/gitura-app/gitura/commit/ba5136d3c4ac1e593a729c32f3fd8c4c312a3cf9))
* **frontend:** leave "Mark hidden tests as viewed" to Settings ([1971336](https://github.com/gitura-app/gitura/commit/1971336ce9107410965db98d272372926daa0e45))

## [1.21.0](https://github.com/gitura-app/gitura/compare/v1.20.0...v1.21.0) (2026-12-08)


### Features

* **frontend:** one composer for writing to an agent ([5ec8457](https://github.com/gitura-app/gitura/commit/5ec8457253ad8637f75dfc48ad9521acddc32128))


### Bug Fixes

* **frontend:** drop a background page's title strip actions; show rate-limit waits in amber ([f424303](https://github.com/gitura-app/gitura/commit/f424303d53d2803f404dd718156143037acefa93))
* **frontend:** every page on the shared layout parts, colour tokens and size variants ([#153](https://github.com/gitura-app/gitura/issues/153)) ([6e8360c](https://github.com/gitura-app/gitura/commit/6e8360c9213bbe5a37f46c1d9604b4a828388697))
* **frontend:** honour dialog widths, keep destructive menu items red, name failed actions in toasts ([f16828a](https://github.com/gitura-app/gitura/commit/f16828aafc3258992794d1096b2b270e976adc09))
* **frontend:** one layout for page bars, panes and agent composers ([#151](https://github.com/gitura-app/gitura/issues/151)) ([49c81bc](https://github.com/gitura-app/gitura/commit/49c81bcdc15f0ac815a9d037711a0b8da893a2cf))
* **grill:** colour good ratings green ([05802d1](https://github.com/gitura-app/gitura/commit/05802d1b0ecdf82b51fac1986b8ad8ebd52288d3))
* **grill:** confirm the design doc in the title strip ([e349643](https://github.com/gitura-app/gitura/commit/e34964374a104d18f785040b523a310bff72ead8))
* **grill:** keep the grill page to one bar under the title strip ([d212f87](https://github.com/gitura-app/gitura/commit/d212f87a67ee79b9745bea51b0f7ae0255353ea9))
* **grill:** show that no agent is listening as a dot ([6762b1f](https://github.com/gitura-app/gitura/commit/6762b1fa4f289abf1755e7446b2e4fee077f2500))
* **inbox:** stack the history and reply command line ([68a7f06](https://github.com/gitura-app/gitura/commit/68a7f06b358136d46b3eff8e7a171eb63dcd4b19))

## [1.20.0](https://github.com/gitura-app/gitura/compare/v1.19.0...v1.20.0) (2026-12-07)


### Features

* **shell:** separate the start actions from the views in the side rail ([e6d9e86](https://github.com/gitura-app/gitura/commit/e6d9e86f6f1f382d83419823269c328b499be7a2))
* **shell:** set the start buttons apart from the pages in the side rail ([#148](https://github.com/gitura-app/gitura/issues/148)) ([7b75df7](https://github.com/gitura-app/gitura/commit/7b75df73ce518564b13d0d655cc183c65c50cd67))


### Bug Fixes

* **inbox:** hide the side rail's inbox button while nothing is open ([36aaa99](https://github.com/gitura-app/gitura/commit/36aaa998e7926b3e5b4506f70dd05309a2e72132))
* **inbox:** keep an empty inbox out of the side rail ([#150](https://github.com/gitura-app/gitura/issues/150)) ([c5ba54f](https://github.com/gitura-app/gitura/commit/c5ba54f93d644e24afd050b55b6c9e23b5f6f491))

## [1.19.0](https://github.com/gitura-app/gitura/compare/v1.18.0...v1.19.0) (2026-12-07)


### Features

* **inbox:** let agents ask you for a decision and get your answer back ([ad63e04](https://github.com/gitura-app/gitura/commit/ad63e0402920087f7276eebfca13f5e46bdb1ac3))
* **inbox:** let agents ask you for a decision and get your answer back ([#147](https://github.com/gitura-app/gitura/issues/147)) ([8148c2d](https://github.com/gitura-app/gitura/commit/8148c2dd08f1957cd81829d633c61a2c93f5ec63))
* **inbox:** move Dismiss to the left of the composer, away from the actions ([dc3df52](https://github.com/gitura-app/gitura/commit/dc3df52fd6416b3301ca04ef0c8563ae915457b1))
* **runner:** run an argv with input on stdin, without a shell ([0717fdc](https://github.com/gitura-app/gitura/commit/0717fdccb2e3af9f781abd0feaa7a1efaad01178))


### Bug Fixes

* **grill:** hide the design grills rail button until a grill exists ([54969ee](https://github.com/gitura-app/gitura/commit/54969ee3b701c6995e24cd0631cca528dfa27871))
* **grill:** keep the design grills button off the rail until a grill exists ([#145](https://github.com/gitura-app/gitura/issues/145)) ([54969ee](https://github.com/gitura-app/gitura/commit/54969ee3b701c6995e24cd0631cca528dfa27871))

## [1.18.0](https://github.com/gitura-app/gitura/compare/v1.17.1...v1.18.0) (2026-12-07)


### Features

* **app:** bind design grills and emit grill:updated and grill:open ([e6aa18a](https://github.com/gitura-app/gitura/commit/e6aa18a3855a42caf516140efdf0acc4d9f20e74))
* **grill,guide:** make design grills and guided reviews flow like the PR list ([#144](https://github.com/gitura-app/gitura/issues/144)) ([d906f25](https://github.com/gitura-app/gitura/commit/d906f251ad292d502ba1b13307035987ec4b9f32))
* **grill:** add motion to the design grill pages ([597d208](https://github.com/gitura-app/gitura/commit/597d2083ae1cc27121cd5569cd7eca4517f512a2))
* **grill:** add the design grill pages ([5fa1a3d](https://github.com/gitura-app/gitura/commit/5fa1a3d986876946609693a9e691aacd4d488962))
* **grill:** let an agent grill you about a design in gitura, ending in a design doc ([#142](https://github.com/gitura-app/gitura/issues/142)) ([4711671](https://github.com/gitura-app/gitura/commit/4711671a80327b1c0d16d0c9c1273b64879d39e8))
* **grill:** store design grills and serve them to agents over MCP ([4377d85](https://github.com/gitura-app/gitura/commit/4377d8512099f27f28f734e91f41ec153bb82402))
* **guide:** add motion to the guided review pages ([f6fc52d](https://github.com/gitura-app/gitura/commit/f6fc52d1af2f29bdbee5f23dfb76e45e8f6d5185))
* **guide:** open guided stops on the diff with the file list hidden ([f5c56a4](https://github.com/gitura-app/gitura/commit/f5c56a4dbd56c8e77b90ca786c20b632753906b7))
* **guide:** show only the diff at a guided stop, and have tours cover every file ([#140](https://github.com/gitura-app/gitura/issues/140)) ([3772e99](https://github.com/gitura-app/gitura/commit/3772e999ae184cb0b4b1bef51ea268cc9763e491))


### Bug Fixes

* **grill:** guard sends and note boxes against lost or doubled input ([9320173](https://github.com/gitura-app/gitura/commit/93201737d6d1c9d165fec2e9a8446b781ee23243))
* **grill:** keep an agent's wait from bumping a grill's updated_at ([d003b93](https://github.com/gitura-app/gitura/commit/d003b9326751b5d0a1b50fd5458bc2ba925aeca0))
* **grill:** keep an agent's wait from bumping a grill's updated_at ([#143](https://github.com/gitura-app/gitura/issues/143)) ([54e6e9a](https://github.com/gitura-app/gitura/commit/54e6e9ab6c7197d10fffbc1d60426ce25f802d1b))
* **grill:** keep the confirm step from racing a second send ([4d6bef2](https://github.com/gitura-app/gitura/commit/4d6bef23d6ef3eef3f0f870d33498568a3a02260))
* **grill:** reopen accepted answers when the recommendation changes ([2766801](https://github.com/gitura-app/gitura/commit/276680121df67639d748ed2ef663ae4397801984))

## [1.17.1](https://github.com/gitura-app/gitura/compare/v1.17.0...v1.17.1) (2026-12-04)


### Bug Fixes

* let downloaded releases sign in to GitHub ([#137](https://github.com/gitura-app/gitura/issues/137)) ([c933d21](https://github.com/gitura-app/gitura/commit/c933d2125ec0025dc437d806ad4b2fe3d6b6e1d2))
* let release builds sign in to GitHub ([dfdf97f](https://github.com/gitura-app/gitura/commit/dfdf97f44ca8a2d5948c157e839b8701b2309800))

## [1.17.0](https://github.com/viicslen/gitura/compare/v1.16.3...v1.17.0) (2026-12-04)


### Features

* **guide:** move to the next stop after approving one ([774bd11](https://github.com/viicslen/gitura/commit/774bd11c07ef98df7f6dcbb42fb7c89675261d3f))
* **guide:** move to the next stop after approving one ([#134](https://github.com/viicslen/gitura/issues/134)) ([257eea0](https://github.com/viicslen/gitura/commit/257eea0fe50cabf792a8d7ea0d92c2f7d95e43cd))
* **shell:** move local review and tour import into a sidebar menu ([9c9f9be](https://github.com/viicslen/gitura/commit/9c9f9be5322bd9fa97673d20cd7710f82b5fa743))
* **shell:** start a local review or open a tour from any page ([#133](https://github.com/viicslen/gitura/issues/133)) ([19e4057](https://github.com/viicslen/gitura/commit/19e4057cabaf7d43babea03d828dba3892e9430c))


### Bug Fixes

* **shell:** reset the local review when another checkout is opened ([891d9bd](https://github.com/viicslen/gitura/commit/891d9bdc46cfc82c50b03d1e6f66f77e3fbd9ded))

## [1.16.3](https://github.com/viicslen/gitura/compare/v1.16.2...v1.16.3) (2026-12-03)


### Bug Fixes

* **diff:** keep outdated comments from crowding the code ([77f9856](https://github.com/viicslen/gitura/commit/77f98560a0b1c3f36f918584663f32a9778f20a5))
* **diff:** keep outdated comments from crowding the code ([#130](https://github.com/viicslen/gitura/issues/130)) ([1981b4e](https://github.com/viicslen/gitura/commit/1981b4e020bcb88712574c070b00ffc5c63b5342))
* **panels:** prevent text selection while resizing ([81e4d14](https://github.com/viicslen/gitura/commit/81e4d14c26b40d5002ea23b6bfc06480f3b1a16d))
* **panels:** prevent text selection while resizing ([#132](https://github.com/viicslen/gitura/issues/132)) ([354c0dc](https://github.com/viicslen/gitura/commit/354c0dcf882ed870c3f7f85b6c66d6cff05ec06c))

## [1.16.2](https://github.com/viicslen/gitura/compare/v1.16.1...v1.16.2) (2026-12-03)


### Bug Fixes

* **review:** bring back the Merge button and Files shortcuts on PR reviews ([#128](https://github.com/viicslen/gitura/issues/128)) ([98acd00](https://github.com/viicslen/gitura/commit/98acd000a28d5b7dea5547cee1d5fce5ba4599ae))
* **review:** restore shortcuts and merge controls by default ([03cf248](https://github.com/viicslen/gitura/commit/03cf2487f0270bca48cacbc0345028ae398366e5))

## [1.16.1](https://github.com/viicslen/gitura/compare/v1.16.0...v1.16.1) (2026-12-03)


### Bug Fixes

* **guide:** find the app's socket without XDG_RUNTIME_DIR and fail fast when launch dies ([e5f4b6c](https://github.com/viicslen/gitura/commit/e5f4b6c1b8a5836e4f1480ee47bc5896a76597eb))
* **guide:** find the app's socket without XDG_RUNTIME_DIR and fail fast when launch dies ([#125](https://github.com/viicslen/gitura/issues/125)) ([4d0c811](https://github.com/viicslen/gitura/commit/4d0c81125943c1e685f8b4260aa15c94e2a79c2e))
* **guide:** offer the note's clear again when clearing it failed ([c95b7e3](https://github.com/viicslen/gitura/commit/c95b7e3c7df855ddd2324ba8ee93d23b5fd6938d))

## [1.16.0](https://github.com/viicslen/gitura/compare/v1.15.4...v1.16.0) (2026-12-03)


### Features

* **diff:** open a review at a guided stop's files and lines ([f57a696](https://github.com/viicslen/gitura/commit/f57a69662efb0f4f3d0032ef7c79bdd76b69021e))
* **guide:** expose guided reviews to the frontend ([7f5b690](https://github.com/viicslen/gitura/commit/7f5b690f2dd105d455bbbdae83084fdee661aaa5))
* **guide:** let agents drive guided reviews over MCP ([02bfaa1](https://github.com/viicslen/gitura/commit/02bfaa1eb05f8e479e92291bd93384d7638e9270))
* **guide:** let agents walk you through a multi-PR review in gitura ([#123](https://github.com/viicslen/gitura/issues/123)) ([6af3bbb](https://github.com/viicslen/gitura/commit/6af3bbb88e35ba49f2d2c100c5b7d9b7889cb541))
* **guide:** step through guided reviews in the app ([01a50ca](https://github.com/viicslen/gitura/commit/01a50ca2213019df9d80831ac26971ddc466948c))
* **guide:** store guided reviews and their event log ([fd69ac1](https://github.com/viicslen/gitura/commit/fd69ac17c32ff4eda7abe40eae773005f885b011))


### Bug Fixes

* **guide:** address CodeRabbit findings on the council rounds ([ce922d5](https://github.com/viicslen/gitura/commit/ce922d53a6b19afce6cfce7fa0a561a1ebf95691))
* **guide:** address council review round 1 ([352d061](https://github.com/viicslen/gitura/commit/352d061d9f2af631f087f06f061ce1942788c849))
* **guide:** address council review round 10 ([f74e21b](https://github.com/viicslen/gitura/commit/f74e21ba5f10c215d90894c90477166f0cb4d3d2))
* **guide:** address council review round 11 ([82813b7](https://github.com/viicslen/gitura/commit/82813b7bf99d6b70036c7503e615ba6f6306a85f))
* **guide:** address council review round 12 ([4cc26a6](https://github.com/viicslen/gitura/commit/4cc26a69e7a7e2871ae68ac027ad1e031e3368d5))
* **guide:** address council review round 13 ([1ebf9a3](https://github.com/viicslen/gitura/commit/1ebf9a3d8e62fdc755f3107849985ff92a01bbd5))
* **guide:** address council review round 14 ([eb633fa](https://github.com/viicslen/gitura/commit/eb633fad6ea98a3c3c6d5e68d1262368c7cf823b))
* **guide:** address council review round 2 ([a7cc80d](https://github.com/viicslen/gitura/commit/a7cc80d51b54c84245f0b22c4edb87e39be57977))
* **guide:** address council review round 3 ([b155633](https://github.com/viicslen/gitura/commit/b1556331b532016980bc76db5e72e562d0d5aba7))
* **guide:** address council review round 4 ([0b2f8a1](https://github.com/viicslen/gitura/commit/0b2f8a1509f565ceb44e4d14eb7f3b6b52586c55))
* **guide:** address council review round 5 ([71b2658](https://github.com/viicslen/gitura/commit/71b26588c7c0794caee91b70f8f0aa8317d3e4b5))
* **guide:** address council review round 6 ([8eb2743](https://github.com/viicslen/gitura/commit/8eb2743f41e9bea8d977c2dd876b7d48d548f67c))
* **guide:** address council review round 7 ([884e900](https://github.com/viicslen/gitura/commit/884e9006344965037e7eff06a0cc9af5f464a2ea))
* **guide:** address council review round 8 ([001a532](https://github.com/viicslen/gitura/commit/001a532c8be3590aaea225c41a4341683c336db8))
* **guide:** address council review round 9 ([3ded72a](https://github.com/viicslen/gitura/commit/3ded72a5a52dee399e866df5cc3eea61baf71455))
* **guide:** close review gaps in the store, MCP cursor, bridge and publishing ([c08209e](https://github.com/viicslen/gitura/commit/c08209e1cb481bc4c94124a311de08e8908221c7))
* **guide:** document why the flagged gosec calls are safe ([58e469f](https://github.com/viicslen/gitura/commit/58e469f0d5341db0a5da4915b00125832a438bca))
* **guide:** find a queued draft write's draft when it runs ([72298fc](https://github.com/viicslen/gitura/commit/72298fceb810116dc455ab6a0123fa479cbad7cc))
* **guide:** follow the set of review IDs, not their count ([5857847](https://github.com/viicslen/gitura/commit/585784777aee23191e57c123e7d2ba3ba6ad0b7f))
* **guide:** keep exported tours private and mark imported tour text as data ([6c5c714](https://github.com/viicslen/gitura/commit/6c5c714c0e6031631b693fac72642e1478cd2328))
* **guide:** keep following other windows after a failed first read ([624aa7f](https://github.com/viicslen/gitura/commit/624aa7f1910de5e8687aba028729b0aa0af2900f))
* **guide:** keep typed comments and verdicts when saves overlap ([7c8524a](https://github.com/viicslen/gitura/commit/7c8524a8c078f80ee315a23e34634122402933ad))
* **guide:** keep unsent comments and fresh state across guided review flows ([b015d0d](https://github.com/viicslen/gitura/commit/b015d0d962be05802d0ccd454653d975db3d4119))
* **guide:** mark imported stop text as data in the get_review description ([d7dc1c0](https://github.com/viicslen/gitura/commit/d7dc1c0aeab6338da126b42de7ee1ded8b8ff064))
* **guide:** refuse to finish after a failed verdict save and never re-offer a posted PR ([3dc2e9e](https://github.com/viicslen/gitura/commit/3dc2e9e9eaa8d7229b34d85af56a56a4b6c36593))
* **guide:** report only confirmed posts, bound the bridge drain, match PR URLs case-insensitively ([491e2ca](https://github.com/viicslen/gitura/commit/491e2cafe7c4fc5464fda82cda00aa543d209d14))
* **guide:** track failed verdict saves per stop and keep posted reviews across reopening ([e7b1046](https://github.com/viicslen/gitura/commit/e7b10460d770a5aa40281749bef0fd484ddf5881))
* **guide:** wait for Follow's first read before the window serves ([b8fe5d1](https://github.com/viicslen/gitura/commit/b8fe5d18ff537f2586d73acfa1b098747b36b370))
* **guide:** wake waiters when a review is deleted and another created ([50a2766](https://github.com/viicslen/gitura/commit/50a276603416d55ffea5635fbf8782f12fdcd8de))

## [1.15.4](https://github.com/viicslen/gitura/compare/v1.15.3...v1.15.4) (2026-12-02)


### Bug Fixes

* **github:** address review findings on the new caches ([bad7a74](https://github.com/viicslen/gitura/commit/bad7a74be6dbc4b89525a2e30eceb648dc45aded))
* **github:** cut API calls that exhausted the rate limit ([2ae640d](https://github.com/viicslen/gitura/commit/2ae640d7048e00ec1ea1d6146105cc6206214d7d))
* **github:** stop gitura from exhausting the GitHub rate limit ([#120](https://github.com/viicslen/gitura/issues/120)) ([a39322e](https://github.com/viicslen/gitura/commit/a39322e307f2a2a8aefdac5bdfe87c7ea390fad1))
* **github:** wait for the GraphQL rate-limit reset before retrying submodule marks ([#121](https://github.com/viicslen/gitura/issues/121)) ([dfd34ac](https://github.com/viicslen/gitura/commit/dfd34ac654c489891d12f7d22e5a0c3b79a7142b))
* **github:** wait for the reset when GraphQL is rate-limited ([439ad49](https://github.com/viicslen/gitura/commit/439ad49b7719ffa424d5ecd330e5f5b1d424137e))

## [1.15.3](https://github.com/viicslen/gitura/compare/v1.15.2...v1.15.3) (2026-12-01)


### Bug Fixes

* **launch:** raise the running window on Wayland when a launcher starts gitura again ([e159571](https://github.com/viicslen/gitura/commit/e15957180c44e04f1020b2a3cb71f090ded0bd61))
* **launch:** raise the running window on Wayland when a launcher starts gitura again ([#118](https://github.com/viicslen/gitura/issues/118)) ([c96cbf6](https://github.com/viicslen/gitura/commit/c96cbf6c2819a1531de82d51f8dd6afbaea990c0))

## [1.15.2](https://github.com/viicslen/gitura/compare/v1.15.1...v1.15.2) (2026-12-01)


### Bug Fixes

* **nix:** load https images in the packaged app by shipping WebKit's TLS backend ([65d6917](https://github.com/viicslen/gitura/commit/65d6917e912bbca83e9b5104aab12ed5956a4fa8))
* **nix:** show shields.io badges and other https images in the packaged app ([#117](https://github.com/viicslen/gitura/issues/117)) ([7e88955](https://github.com/viicslen/gitura/commit/7e88955a8d4cbf7793222f990bf65954e0a0136c))
* **review:** drop the "This is the last thread" notice ([ffba0bb](https://github.com/viicslen/gitura/commit/ffba0bb395d2ae3e5af44b55ad1fd92a71e22350))
* **review:** drop the redundant "This is the last thread" notice ([#116](https://github.com/viicslen/gitura/issues/116)) ([f005e65](https://github.com/viicslen/gitura/commit/f005e65da108671bedc03e76af68fcc3e142d327))
* **run:** fill file and line when running a command on a pending comment ([1b75aca](https://github.com/viicslen/gitura/commit/1b75acace985096a6ffd222b3bdd8b27f207d6d2))
* **run:** give agents the file and line of a pending comment ([#114](https://github.com/viicslen/gitura/issues/114)) ([851f604](https://github.com/viicslen/gitura/commit/851f604857be77df5aaf64b95efc1ba3b0f32985))

## [1.15.1](https://github.com/viicslen/gitura/compare/v1.15.0...v1.15.1) (2026-11-27)


### Bug Fixes

* **nix:** stop fixup from patching store paths into frontend deps ([3e28133](https://github.com/viicslen/gitura/commit/3e28133a76043b8f8e3e0fd673df3b3a7bc69e1a))
* **nix:** stop fixup from patching store paths into frontend deps ([#112](https://github.com/viicslen/gitura/issues/112)) ([33f2e6a](https://github.com/viicslen/gitura/commit/33f2e6aff0284f0aaf5508d3a1423a0aee591682))

## [1.15.0](https://github.com/viicslen/gitura/compare/v1.14.0...v1.15.0) (2026-11-27)


### Features

* **markdown:** click a diagram to see it full size ([59287c8](https://github.com/viicslen/gitura/commit/59287c814d25588bdfdcef13ec8d7a48f657bbd0))
* **markdown:** draw mermaid diagrams instead of showing their source ([#109](https://github.com/viicslen/gitura/issues/109)) ([981d1fe](https://github.com/viicslen/gitura/commit/981d1fe83cd202df39a3b334e5f87506663111b0))
* **markdown:** render mermaid diagrams in PR descriptions and comments ([26efa1b](https://github.com/viicslen/gitura/commit/26efa1bb88374ea58d0e49bdce67a47c739393a3))
* **shell:** drop window buttons the window manager asks to hide ([#110](https://github.com/viicslen/gitura/issues/110)) ([6920516](https://github.com/viicslen/gitura/commit/6920516b7eb479136f93c0b3ec0e575b7ef1973c))
* **shell:** hide window buttons the window manager asks to leave out ([e06bbbb](https://github.com/viicslen/gitura/commit/e06bbbb454a163c2441e02100c48a58d15a69d73))


### Bug Fixes

* **markdown:** keep linked diagrams as links and show image nodes when zoomed ([29e4c4a](https://github.com/viicslen/gitura/commit/29e4c4abf12eb5a99bbf4c537b258b8ca2d6e0f2))
* **markdown:** sanitize the rendered diagram before inserting it ([2b30b18](https://github.com/viicslen/gitura/commit/2b30b180e6f6e2ddb74d1b6ccaba8cccb6628584))
* **markdown:** show a diagram's source when mermaid cannot draw it, and load image nodes ([b418d76](https://github.com/viicslen/gitura/commit/b418d763d8029273ae2917e92e9d3d55eea600c9))
* **shell:** build the window-button probe against GTK older than 4.20 ([e614adc](https://github.com/viicslen/gitura/commit/e614adc8fe2c886851292a611653b9e7441e2616))

## [1.14.0](https://github.com/viicslen/gitura/compare/v1.13.1...v1.14.0) (2026-11-27)


### Features

* **diff:** see and comment on the files a submodule bump changes, in local and PR review ([#106](https://github.com/viicslen/gitura/issues/106)) ([69deb78](https://github.com/viicslen/gitura/commit/69deb780ae82484156cecdef6b816b3d5a3e7991))


### Bug Fixes

* **diff:** clear a gitura-kept Viewed mark when a submodule file's mode changes, and list submodules nested in added or removed ones ([46ccf2e](https://github.com/viicslen/gitura/commit/46ccf2e9169d233281ab2a936316138712cdb9f8))
* **diff:** give a submodule nested in a deleted one its own group in local review ([cf59331](https://github.com/viicslen/gitura/commit/cf593317e20e8d8b6e6cbd35962debcb9ebd0854))
* **diff:** keep files of a submodule two levels inside a deleted one in their own group ([0339053](https://github.com/viicslen/gitura/commit/033905334c3cb1aecd2fff73c98085d16916bff3))
* **review:** announce the submodule destination choice as a radio group, not tabs that control nothing ([6068521](https://github.com/viicslen/gitura/commit/60685211e9e58d3d5e1cbbb23a17eddceb1aa8f9))
* **review:** close the risks and limits left after submodule review ([#108](https://github.com/viicslen/gitura/issues/108)) ([ccbe248](https://github.com/viicslen/gitura/commit/ccbe24853ccc1ceb1c7c0f72e37d9f0f3cd0c8fd))
* **review:** leave a pending review alone when a thread's comments run past one page ([9eb0cf8](https://github.com/viicslen/gitura/commit/9eb0cf88f17e2ae53eb4edd199f5fe6b629d8e8f))
* **review:** let a retry clear the pending review a failed submit left on GitHub ([#105](https://github.com/viicslen/gitura/issues/105)) ([d67e154](https://github.com/viicslen/gitura/commit/d67e154c82c36fa3e6e69983677bca37d2e5ff51))
* **review:** look for an immediate comment's earlier post before sending it again after an unclear failure ([f85a9d5](https://github.com/viicslen/gitura/commit/f85a9d5edbd70a4c8e817e0ac764eabea60d261c))
* **review:** match a pending review a failed create may have left on its comments' lines, not just their text ([d046edd](https://github.com/viicslen/gitura/commit/d046edd7297673e01f760b3cc6f0aa7217f07407))
* **review:** settle an immediate comment's earlier send to an older commit before sending it again ([cb9e59d](https://github.com/viicslen/gitura/commit/cb9e59dcdc4c535ceb5036e1c384ff15f466b110))

## [1.13.1](https://github.com/viicslen/gitura/compare/v1.13.0...v1.13.1) (2026-11-24)


### Bug Fixes

* **diff:** scroll the diff with the keyboard as soon as you open the Files tab ([#103](https://github.com/viicslen/gitura/issues/103)) ([4d8d4b9](https://github.com/viicslen/gitura/commit/4d8d4b905330c0bc5b9a26141deeda422181d781))

## [1.13.0](https://github.com/viicslen/gitura/compare/v1.12.0...v1.13.0) (2026-11-23)


### Features

* **keys:** jump through changes and comments, mark a file viewed and open the merge menu from the keyboard ([fffd5f6](https://github.com/viicslen/gitura/commit/fffd5f62d390c18a0c54c769be4bb0c5584396a5))
* **keys:** review a PR without the mouse: jump through changes and comments, mark viewed, open merge ([#100](https://github.com/viicslen/gitura/issues/100)) ([ae5f22b](https://github.com/viicslen/gitura/commit/ae5f22ba80080fbf0ad8908511d91d129877e932))


### Bug Fixes

* **diff:** keep the head pane in step when the base pane is scrolled or can't scroll ([e8d8603](https://github.com/viicslen/gitura/commit/e8d8603bde4dfe09ee11a3edcb3b27d4bb0489fa))
* **keys:** reach every change, go back to a file's last change, keep saved keys over new defaults ([903725a](https://github.com/viicslen/gitura/commit/903725a5843f440a99b5e5d052a46f63c218fb95))

## [1.12.0](https://github.com/viicslen/gitura/compare/v1.11.0...v1.12.0) (2026-11-23)


### Features

* **conversation:** see an outdated thread's code as it is now ([#99](https://github.com/viicslen/gitura/issues/99)) ([ea1e854](https://github.com/viicslen/gitura/commit/ea1e854e139076c07997770f5d8bcc0237249604))
* **conversation:** show an outdated thread's code as it is now ([6eaf08d](https://github.com/viicslen/gitura/commit/6eaf08d76d113119e221937b66381a58c6e11290))
* **diff:** hide whitespace changes ([f449007](https://github.com/viicslen/gitura/commit/f4490075e63b8788d8b70435800b3b5469cd1dfb))
* **diff:** hide whitespace-only changes so real edits stand out ([#96](https://github.com/viicslen/gitura/issues/96)) ([acff84d](https://github.com/viicslen/gitura/commit/acff84dd0c1fc591fde90fd5b8329d66b69d0f6b))
* **keys:** get around the whole app from the keyboard with vim keys ([#98](https://github.com/viicslen/gitura/issues/98)) ([f28420c](https://github.com/viicslen/gitura/commit/f28420c6f0e45b3e04fed699216914b83a4d3e1f))
* **keys:** navigate the whole app with rebindable vim keys ([d25034a](https://github.com/viicslen/gitura/commit/d25034a765a5fd20ad06d37de1a96ac174032151))
* **keys:** remove a shortcut with Backspace, and turn vim keys off ([1a074e8](https://github.com/viicslen/gitura/commit/1a074e8e0adfe1ff1c5aaef1748952d0121093af))


### Bug Fixes

* **conversation:** retry a failed current-code load and skip base-side threads ([c92c0a2](https://github.com/viicslen/gitura/commit/c92c0a2ecf0aa7b1cd61a1bd30799c526f925b50))
* **diff:** keep comments and comment ranges right when hiding whitespace ([53a576f](https://github.com/viicslen/gitura/commit/53a576fce851d831158ec92622dc5a33579b1448))
* **diff:** remap a restored comment form to its current hunk ([30b086f](https://github.com/viicslen/gitura/commit/30b086f581931b5cd1fcd569e7eee689e881c317))
* **keys:** expire a half-typed sequence, jump to the first or last thread, keep a newer recording ([7611539](https://github.com/viicslen/gitura/commit/7611539be2bdba72f2be38259e55966a0f25c686))
* **keys:** show where vim keys move focus, and enter a tree that loads late ([f874c6e](https://github.com/viicslen/gitura/commit/f874c6ed54c14ffa144aa241bac740a1fa9e8fd8))
* **settings:** describe every setting ([f5ed970](https://github.com/viicslen/gitura/commit/f5ed970a1de4cc922dce7487d8ff3b190e2e298f))
* **settings:** keep a restarted shortcut recording when an earlier save answers late ([827fb55](https://github.com/viicslen/gitura/commit/827fb55eece0e9878651a5c64af89f0cfe06f7c3))
* **settings:** mention indented code blocks in the Code block hint ([e88eede](https://github.com/viicslen/gitura/commit/e88eede1f3b1bda716f576bab27a9a04ca3de5c4))
* **settings:** stop pull request list hints stating a value ([75e8041](https://github.com/viicslen/gitura/commit/75e80413fc9fbcd41a4534329aa11e73f763b385))

## [1.11.0](https://github.com/viicslen/gitura/compare/v1.10.0...v1.11.0) (2026-11-20)


### Features

* **run:** pick a default command for each kind of thing you run ([bcfbcf2](https://github.com/viicslen/gitura/commit/bcfbcf2092bd1c590c133c9b42591248f3d25af9))
* **run:** pick a default command per target, and stop gitura windows erasing each other's settings ([#94](https://github.com/viicslen/gitura/issues/94)) ([4f97f9f](https://github.com/viicslen/gitura/commit/4f97f9fa5466a8bc6d7393a36fc67c75db2d968f))


### Bug Fixes

* **settings:** close two windows where a stale config could win ([32c0814](https://github.com/viicslen/gitura/commit/32c0814d36deb32758a8bd1efe3c1e7354247e45))
* **settings:** drop the repo index when the first cached config arrives ([bfa57fa](https://github.com/viicslen/gitura/commit/bfa57fab084e7393a017d0515e0d249c4fbac60a))
* **settings:** keep changes made in another gitura window ([be034fa](https://github.com/viicslen/gitura/commit/be034faf0661d7db31275ac05ef210a01f23b239))
* **settings:** read cached settings without racing their saves ([2edaed8](https://github.com/viicslen/gitura/commit/2edaed8faa7c5f19856446461d997e8fe7af3d9a))
* **settings:** stop overlapping saves from breaking settings.toml ([e1155c0](https://github.com/viicslen/gitura/commit/e1155c02c4bdfd1883a8650ce6301856d8ccbd43))
* **settings:** swap in new project folders and drop the repo index together ([af3aa5f](https://github.com/viicslen/gitura/commit/af3aa5fb2bbf8b99bf869b0f1d7e37a2d9ed8a91))
* **settings:** tighten the per-target rows and drop defaults naming no command ([d0a5313](https://github.com/viicslen/gitura/commit/d0a5313a1c602638f6c21edc80c55e6a6cf7fbe5))

## [1.10.0](https://github.com/viicslen/gitura/compare/v1.9.0...v1.10.0) (2026-11-19)


### Features

* **run:** run a comment straight from the comment form ([e270fa4](https://github.com/viicslen/gitura/commit/e270fa45ad985cd2d08f70da8ec46a66f1e50be9))
* **run:** run a pending comment, optionally removing it afterwards ([c18bbf9](https://github.com/viicslen/gitura/commit/c18bbf90d19dd341fc7f983f78f47ad3f86a1043))
* **run:** run commands from the overview and the diff's inline threads ([4f51cc2](https://github.com/viicslen/gitura/commit/4f51cc22e1551dc1d0d219c77dcf939f814c038a))
* **run:** run commands on the whole PR, a review, a thread, a pending comment or one you're writing ([#92](https://github.com/viicslen/gitura/issues/92)) ([b51ad7b](https://github.com/viicslen/gitura/commit/b51ad7bc8d9dc01a9864eb4c6517a91a56a09862))
* **ui:** mark threads GitHub calls outdated in the Conversation tab ([aa02b9e](https://github.com/viicslen/gitura/commit/aa02b9e94ac2ac498cc54e9123aac2c30b636db5))
* **ui:** show when GitHub marks a review thread outdated ([#90](https://github.com/viicslen/gitura/issues/90)) ([aa02b9e](https://github.com/viicslen/gitura/commit/aa02b9e94ac2ac498cc54e9123aac2c30b636db5))


### Bug Fixes

* **run:** hold the pending comment when its run starts, not on click ([c551f13](https://github.com/viicslen/gitura/commit/c551f136e003e29caedda982d45201c368f315d1))
* **run:** remove a pending comment only when its run started with its current text ([11f4adb](https://github.com/viicslen/gitura/commit/11f4adbe7295f3d2ed4d330df58d9ba3ab213b52))
* **run:** remove only the pending comment whose run button was pressed ([7afb150](https://github.com/viicslen/gitura/commit/7afb1502bd097ea7f16c3f2bd7ecd9bee65268f0))

## [1.9.0](https://github.com/viicslen/gitura/compare/v1.8.1...v1.9.0) (2026-11-19)


### Features

* **commands:** compose commands with PR and comment placeholders, plus T3 Code fix templates ([#87](https://github.com/viicslen/gitura/issues/87)) ([c2130a3](https://github.com/viicslen/gitura/commit/c2130a3941254846634dfaf96f8d29710dba5540))
* **commands:** fill PR and comment placeholders and allow editing commands ([03c7777](https://github.com/viicslen/gitura/commit/03c7777b5851dc3a971905163c1d39d42bd0671f))
* comment on a whole file, not just its lines ([c753eb3](https://github.com/viicslen/gitura/commit/c753eb3808792f09dab2e05ad8fed8ad693630c5))
* comment on a whole file, not just its lines ([#89](https://github.com/viicslen/gitura/issues/89)) ([e2dfd0a](https://github.com/viicslen/gitura/commit/e2dfd0a29e0140af4a2df3eb1c5581062e4fd95d))
* find a PR's local clone in your project folders instead of asking for it ([b94f46a](https://github.com/viicslen/gitura/commit/b94f46a16043c42232c8516c7a1efea323f46e37))
* open PRs ready to run commands by finding their local clone in your project folders ([#86](https://github.com/viicslen/gitura/issues/86)) ([3137eb6](https://github.com/viicslen/gitura/commit/3137eb62ea22b43fac0656b29bc336b96aa8c322))
* **ui:** compose commands with placeholders and T3 Code templates ([5636bae](https://github.com/viicslen/gitura/commit/5636baeebb6aaa53fbe65fd2d93ca4d6901cdebb))
* **ui:** mark the words that changed inside similar diff lines ([#88](https://github.com/viicslen/gitura/issues/88)) ([6a3c60e](https://github.com/viicslen/gitura/commit/6a3c60ed8832799f60faa5df92564a6b3843d969))
* **ui:** mark the words that changed within similar lines of a diff ([c036829](https://github.com/viicslen/gitura/commit/c036829e242f96e61f79a28c629fcbc2eabbf282))
* **ui:** open the command composer only when adding or editing ([5d04e99](https://github.com/viicslen/gitura/commit/5d04e99809ef7c14f265f49e32f2ad8bc7c34a77))
* **ui:** pick project folders in settings so PRs open ready to run commands ([e40eb56](https://github.com/viicslen/gitura/commit/e40eb56613e8eae42f3c8d1eab03d00677c34c4a))


### Bug Fixes

* **commands:** keep a slow save from closing a newer editor; isolate test config on every OS ([2b81093](https://github.com/viicslen/gitura/commit/2b81093cb0c0da8a08a3ebf6d5e0ce988c4dffad))
* keep line numbers when restoring a pending review from GitHub ([eb02fbd](https://github.com/viicslen/gitura/commit/eb02fbdc27bd505acb07b737b92b9e7fa86e899c))
* never drop pending-review comments when restoring or resubmitting ([f69fba1](https://github.com/viicslen/gitura/commit/f69fba12c8348d54128879842c8dd00a9183cb49))
* **ui:** keep comment edit and delete off the comment text on every view ([#83](https://github.com/viicslen/gitura/issues/83)) ([a5d18db](https://github.com/viicslen/gitura/commit/a5d18dbd212fdd5d62de0bd6e229b06c77f1d1b1))
* **ui:** keep the run dropdown working after a run and show new commands without a reload ([#84](https://github.com/viicslen/gitura/issues/84)) ([6985a82](https://github.com/viicslen/gitura/commit/6985a8253421d94ff3053e977231444448c25756))
* **ui:** keep the run dropdown working after running a command from it ([a60fa63](https://github.com/viicslen/gitura/commit/a60fa63801fb5306ef7f91c88afe2f2bf2338a40))
* **ui:** put comment edit and delete in the comment header everywhere ([542ca60](https://github.com/viicslen/gitura/commit/542ca602cae4485ca311e37853030c53ccbee27a))
* **ui:** show commands added in settings without reloading the app ([acf25ca](https://github.com/viicslen/gitura/commit/acf25ca6937781ccb1abe630f6dcf07cc7b7e47c))

## [1.8.1](https://github.com/viicslen/gitura/compare/v1.8.0...v1.8.1) (2026-11-18)


### Bug Fixes

* **ui:** keep long code in a comment from widening the comment box ([0cafc4a](https://github.com/viicslen/gitura/commit/0cafc4a659ac44a906a24da850943b05c310521a))
* **ui:** move comment edit and delete to the author line so the run button can't cover them ([#82](https://github.com/viicslen/gitura/issues/82)) ([8764a87](https://github.com/viicslen/gitura/commit/8764a8726159b117f0797c61b0ef57734ceae62b))
* **ui:** put edit and delete on the comment's author line in threads ([22f2072](https://github.com/viicslen/gitura/commit/22f207231802cd605c575e62f79a88fac5a70d39))
* **ui:** stop long code in a comment from pushing its text off-screen ([#80](https://github.com/viicslen/gitura/issues/80)) ([29df5d0](https://github.com/viicslen/gitura/commit/29df5d0d2d56912dbc325f60c10dbffc064b82b3))
* **ui:** stop the run button covering edit and delete on short comments ([eee7e4d](https://github.com/viicslen/gitura/commit/eee7e4d351b9c9cd7cdace074cd2b98a171319e8))

## [1.8.0](https://github.com/viicslen/gitura/compare/v1.7.0...v1.8.0) (2026-11-18)


### Features

* **api:** look up the base and head branch of each open PR ([27defb3](https://github.com/viicslen/gitura/commit/27defb364e4437df2a982053cba9cb16ba438d91))
* **ui:** copy a PR's base and head branch from the Overview ([492b7f7](https://github.com/viicslen/gitura/commit/492b7f7a3fd70754f4161e0fc718e232bef88964))
* **ui:** copy a PR's base and head branch straight from the Overview ([#77](https://github.com/viicslen/gitura/issues/77)) ([1aff414](https://github.com/viicslen/gitura/commit/1aff414f16f6b909efeb09b40ec1d7bb8a290855))
* **ui:** match the List / Tree switch to the toolbar button height ([9625e17](https://github.com/viicslen/gitura/commit/9625e17892bff23fc75a5ec95292b60578006330))
* **ui:** put a PR's labels beside its branches in the Overview ([3e3acba](https://github.com/viicslen/gitura/commit/3e3acbaf912b643654334b05ad65c47dfd5b4599))
* **ui:** put the List / Tree switch at the end of the PR list toolbar ([073e840](https://github.com/viicslen/gitura/commit/073e840a30322106fc822bd154080e3f1df99c77))
* **ui:** see stacked PRs nested under their base PR in the PR list ([#79](https://github.com/viicslen/gitura/issues/79)) ([6df1d4a](https://github.com/viicslen/gitura/commit/6df1d4aa500642ae1fc40832d172c2b2a83a2dd9))
* **ui:** show stacked PRs as a tree in the PR list ([d06e10a](https://github.com/viicslen/gitura/commit/d06e10a286490f55a3d9973402d3cfe8f53bb8e3))


### Bug Fixes

* **ui:** save toggle changes in order ([7afef98](https://github.com/viicslen/gitura/commit/7afef9809162fb7b5b9cb99d8008019b20344bf5))

## [1.7.0](https://github.com/viicslen/gitura/compare/v1.6.0...v1.7.0) (2026-11-18)


### Features

* **ui:** add a Timeline view that interleaves commits, reviews and comments ([933dae0](https://github.com/viicslen/gitura/commit/933dae0c7d0afc89361d9e5bec4573140036a836))
* **ui:** call the Overview's sectioned layout Details ([8a8a20b](https://github.com/viicslen/gitura/commit/8a8a20b9f9f9fece89cc57ce1c97c56f59b0dc5e))
* **ui:** run commands and watch run history from every PR view ([a64964a](https://github.com/viicslen/gitura/commit/a64964a4b7ddade86d02e3abed771ea24a79503e))
* **ui:** see what was reviewed, replied or resolved after each commit in an Overview timeline ([#75](https://github.com/viicslen/gitura/issues/75)) ([7d6698a](https://github.com/viicslen/gitura/commit/7d6698ada0287aaf3bccbf470788b47642eb04fb))
* **ui:** set the run checkout and watch run history from Overview and Files too ([#74](https://github.com/viicslen/gitura/issues/74)) ([4f3783f](https://github.com/viicslen/gitura/commit/4f3783fbdce5de2e2fab690392904572b62ae8ff))
* **ui:** show the timeline as an Overview layout instead of its own view ([1ea0354](https://github.com/viicslen/gitura/commit/1ea035426e40f0ffc6e5af1d9f72b1825e68b80e))

## [1.6.0](https://github.com/viicslen/gitura/compare/v1.5.1...v1.6.0) (2026-11-17)


### Features

* **search:** search any pull request on GitHub, with its open, closed or merged state ([ee6ae96](https://github.com/viicslen/gitura/commit/ee6ae96faf3e50d8fe9f452101d0b05dc0fa2093))
* **ui:** open any pull request from Ctrl+K by searching or typing its number ([1bea8a6](https://github.com/viicslen/gitura/commit/1bea8a6d95710d5be3c6e041a92552a35bfba418))
* **ui:** open any pull request from Ctrl+K by searching or typing its number ([#72](https://github.com/viicslen/gitura/issues/72)) ([918a0ab](https://github.com/viicslen/gitura/commit/918a0ab6747676b4dfc729d45df4fd457129362d))

## [1.5.1](https://github.com/viicslen/gitura/compare/v1.5.0...v1.5.1) (2026-11-16)


### Bug Fixes

* **ui:** stop glows staying lit when Effects is switched off ([#69](https://github.com/viicslen/gitura/issues/69)) ([f87cfd2](https://github.com/viicslen/gitura/commit/f87cfd2f99f3c3b3d3cde706b0477b2576331f33))
* **ui:** stop the rail and viewed-bar glows staying lit with Effects off ([6c69d9e](https://github.com/viicslen/gitura/commit/6c69d9ea1c9b67c497b437521c535e90711a35fd))


### Performance Improvements

* **diff:** cut instead of glide when many files change viewed state at once ([ace9077](https://github.com/viicslen/gitura/commit/ace9077ff220c885e2703551eb9a80da06e19621))
* **ui:** keep dialogs, the run panel and bulk file marking smooth by moving their motion off layout and full-window blur ([#71](https://github.com/viicslen/gitura/issues/71)) ([3ceb3c5](https://github.com/viicslen/gitura/commit/3ceb3c536eb7d296ccc06527d31a752e4438f785))
* **ui:** open the run panel without re-laying out the diff every frame ([9a5142a](https://github.com/viicslen/gitura/commit/9a5142a01e6d809d1da557292517cbcccb4aa5b5))
* **ui:** repaint the busy glow 20 times a second and cascade only 15 cards ([17ddc1a](https://github.com/viicslen/gitura/commit/17ddc1a23e7f7b9e209b45a0aee2dc39a961a33b))
* **ui:** stop blurring the whole window behind every dialog ([dbdb7cf](https://github.com/viicslen/gitura/commit/dbdb7cfac93bdb4deef8ba53db6b7bdd0077ff83))
* **ui:** stop the pointer tilt forcing a layout on every mouse move ([b6e91cc](https://github.com/viicslen/gitura/commit/b6e91cc1a070e2263c10babdc400f21b78778e93))

## [1.5.0](https://github.com/viicslen/gitura/compare/v1.4.0...v1.5.0) (2026-11-16)


### Features

* **ui:** add an Effects switch, off by default, and drop the cursor glow and aurora ([32fed75](https://github.com/viicslen/gitura/commit/32fed75d26c0f1d3d50fd0648998934c2753c732))
* **ui:** add spring, light and celebration effects in the logo's emerald ([4cf7699](https://github.com/viicslen/gitura/commit/4cf7699eff0854400822eaaf68161538baefcdba))
* **ui:** cascade, light up and roll the counts of the PR list ([20265ae](https://github.com/viicslen/gitura/commit/20265aeee1d6de5cdbf6c8ecef3ff04f77ebfa62))
* **ui:** celebrate resolved threads and merges, and deal threads like cards ([325f6b7](https://github.com/viicslen/gitura/commit/325f6b7a6d2c1b21a34e4247f410a7ba4fa2f3f9))
* **ui:** fly the PR title into the title strip and reveal the app from the sign-in card ([3c71e05](https://github.com/viicslen/gitura/commit/3c71e05c2c3504159201dc08d99dda77f46f8d5c))
* **ui:** make every screen land with spring, light and celebration in the logo's emerald ([#68](https://github.com/viicslen/gitura/issues/68)) ([0f9b6f1](https://github.com/viicslen/gitura/commit/0f9b6f126e7872d20da8726ed72396ff680d9e3f))
* **ui:** slide files in tree order, light up viewed files and the run panel's result ([4662919](https://github.com/viicslen/gitura/commit/4662919d6c402175d5d5b58540fae8975a64b2df))
* **ui:** spring every dialog, menu and toast open and reveal a new theme from where it was picked ([e0d8a82](https://github.com/viicslen/gitura/commit/e0d8a820b32f77db086aefd377d2d637ddabc7ee))


### Bug Fixes

* **ui:** keep wide tables inside their comment card instead of stretching it off-screen ([09b93cd](https://github.com/viicslen/gitura/commit/09b93cddb106243673fb9d82681f185da26044fd))
* **ui:** keep wide tables inside their comment card instead of stretching it off-screen ([#65](https://github.com/viicslen/gitura/issues/65)) ([7c08d90](https://github.com/viicslen/gitura/commit/7c08d904bfea28e25a43ebf7df3075a19384fb0e))
* **ui:** stop the app freezing on view transitions on NVIDIA under Linux ([1ab8ff0](https://github.com/viicslen/gitura/commit/1ab8ff013f16f38f6decae9381dec4a1dbf4f99f))
* **ui:** stop the PR filter sidebar showing a scrollbar when nothing overflows ([c08b8e4](https://github.com/viicslen/gitura/commit/c08b8e4949a224dc508e989d6b19b2c40b7e7d1d))
* **ui:** stop the PR filter sidebar showing a scrollbar when nothing overflows ([#67](https://github.com/viicslen/gitura/issues/67)) ([483c4e4](https://github.com/viicslen/gitura/commit/483c4e4e076505ca41dd03586dc217f984696fc1))

## [1.4.0](https://github.com/viicslen/gitura/compare/v1.3.0...v1.4.0) (2026-11-13)


### Features

* **ui:** finish the motion pass so thread, file, list and page changes glide instead of popping ([#64](https://github.com/viicslen/gitura/issues/64)) ([94d3676](https://github.com/viicslen/gitura/commit/94d3676a3926a8cd42638f8d8d76664d84301a56))
* **ui:** flow between states instead of cutting, and bring back the dead dialog and menu animations ([#61](https://github.com/viicslen/gitura/issues/61)) ([eecaf34](https://github.com/viicslen/gitura/commit/eecaf34c71dd049f2e33a4206d8d6f7f8da1fe70))
* **ui:** flow page, list, panel and inline changes into their next state ([259b3e0](https://github.com/viicslen/gitura/commit/259b3e0df5f759d9fb449158bcb9cf92843cdb62))
* **ui:** glide, crossfade or settle every remaining state change ([1b31cb2](https://github.com/viicslen/gitura/commit/1b31cb2fa0e48e9dc9583bee89d6843a90ba1107))


### Bug Fixes

* **dev:** bind the Vite dev server to IPv4 so the app window is not blank ([d8bcdce](https://github.com/viicslen/gitura/commit/d8bcdceff1593afa74762d1c4634d83c6d13eaa3))
* **dev:** stop `just dev` opening a blank window ([#63](https://github.com/viicslen/gitura/issues/63)) ([37c7980](https://github.com/viicslen/gitura/commit/37c7980e881681004547293ed0524c635ddb1575))
* **ui:** bring back dialog and menu animations and add motion tokens ([ec059e9](https://github.com/viicslen/gitura/commit/ec059e93e87dced6cfff81b98e822f5ec9b07ee2))

## [1.3.0](https://github.com/viicslen/gitura/compare/v1.2.0...v1.3.0) (2026-11-13)


### Features

* **linux:** render the webview on the GPU ([6e3900d](https://github.com/viicslen/gitura/commit/6e3900d030e4a2e0275e2c1f7514a1870e32c717))


### Performance Improvements

* **linux:** render the webview on the GPU now that Wails 3 handles NVIDIA ([#59](https://github.com/viicslen/gitura/issues/59)) ([4579202](https://github.com/viicslen/gitura/commit/4579202aac59b9b8c26bf7df7649dc333fbac162))

## [1.2.0](https://github.com/viicslen/gitura/compare/v1.1.0...v1.2.0) (2026-11-13)


### Features

* **appearance:** save the theme in settings.toml and show it as icons in the account menu ([4aef992](https://github.com/viicslen/gitura/commit/4aef992e63af49162a0f052a99b5d25c26faa253))
* **launch:** add --focus to open a review in its own restricted window ([e2ca296](https://github.com/viicslen/gitura/commit/e2ca296f5d75c008926dc419eaa2b128fee53e65))
* **launch:** review a single PR or local changes from the CLI without the rest of the app ([#56](https://github.com/viicslen/gitura/issues/56)) ([e0b07e5](https://github.com/viicslen/gitura/commit/e0b07e54bab342d6aed548742a6d9a039a8c17c1))
* **settings:** keep diff, review and PR list preferences in settings ([dbc15a9](https://github.com/viicslen/gitura/commit/dbc15a992de5ca54b95aa085d229c5dd07c7c9fe))
* **settings:** keep theme, diff and PR list preferences in Settings, and optionally leave a review after merging ([#58](https://github.com/viicslen/gitura/issues/58)) ([0b401a6](https://github.com/viicslen/gitura/commit/0b401a68c0cde69d5af573a1ec48d37d3b6b8c50))

## [1.1.0](https://github.com/viicslen/gitura/compare/v1.0.1...v1.1.0) (2026-11-13)


### Features

* **launch:** open the branch's PR from --local once everything is pushed ([8799bfe](https://github.com/viicslen/gitura/commit/8799bfe7610a45ee14e348c45b1ece644b2a147c))
* **launch:** open the branch's PR from --local when nothing is left unpushed ([#55](https://github.com/viicslen/gitura/issues/55)) ([8799bfe](https://github.com/viicslen/gitura/commit/8799bfe7610a45ee14e348c45b1ece644b2a147c))


### Bug Fixes

* **ui:** put the Refresh button next to the PR title ([ff0d8e1](https://github.com/viicslen/gitura/commit/ff0d8e1c91d5980702c19c7b8510de82f6f66b45))
* **ui:** put the Refresh button next to the PR title it reloads ([#53](https://github.com/viicslen/gitura/issues/53)) ([ff0d8e1](https://github.com/viicslen/gitura/commit/ff0d8e1c91d5980702c19c7b8510de82f6f66b45))

## [1.0.1](https://github.com/viicslen/gitura/compare/v1.0.0...v1.0.1) (2026-11-12)


### Bug Fixes

* **nix:** build with Go 1.27 and GTK4/WebKitGTK 6.0 ([ffd5e48](https://github.com/viicslen/gitura/commit/ffd5e48fd3e8ba5575f42ae52aef6f0eb40c5855))

## [1.0.0](https://github.com/viicslen/gitura/compare/v0.15.0...v1.0.0) (2026-11-12)


### ⚠ BREAKING CHANGES

* move to Wails v3 and put every dependency on its latest stable release ([#50](https://github.com/viicslen/gitura/issues/50))

### Features

* move to Wails v3 and put every dependency on its latest stable release ([#50](https://github.com/viicslen/gitura/issues/50)) ([b9c2cc9](https://github.com/viicslen/gitura/commit/b9c2cc98763e6e2537814928b77fae3101f90743))

## [0.15.0](https://github.com/viicslen/gitura/compare/v0.14.0...v0.15.0) (2026-11-12)


### Features

* **diff:** mark a folder's files viewed from its context menu, and auto-mark hidden tests ([5093834](https://github.com/viicslen/gitura/commit/509383429db69527d0bc2f6b58637f766c6fa346))
* **diff:** mark a whole folder viewed from its right-click menu, and auto-mark hidden tests ([#48](https://github.com/viicslen/gitura/issues/48)) ([3cf3cb5](https://github.com/viicslen/gitura/commit/3cf3cb59421b01412041924082dd11e9e44748ce))
* **title-strip:** make Merge stand out and keep the GitHub link by the PR state ([aacbf99](https://github.com/viicslen/gitura/commit/aacbf997fdc5fa2f997a5a5438ae1591857b7a46))
* **title-strip:** make Merge stand out and keep the GitHub link by the PR state ([#46](https://github.com/viicslen/gitura/issues/46)) ([f527fdf](https://github.com/viicslen/gitura/commit/f527fdfce13e6bb9b0b765a5f4506404c2e160d0))


### Bug Fixes

* **comments:** keep diff line colours across the full width when scrolling sideways ([975422e](https://github.com/viicslen/gitura/commit/975422e9aead6857fd700132defe311d4d55313b))
* **comments:** keep diff line colours across the full width when scrolling sideways ([#45](https://github.com/viicslen/gitura/issues/45)) ([d902711](https://github.com/viicslen/gitura/commit/d90271112df0bf360c3bf795a18fc180484cda82))
* **diff:** stop comment threads from stalling while you scroll them ([248c3df](https://github.com/viicslen/gitura/commit/248c3dfd251975175152a585623da244b6c81cc3))
* **diff:** stop comment threads from stalling while you scroll them ([#49](https://github.com/viicslen/gitura/issues/49)) ([e1c498f](https://github.com/viicslen/gitura/commit/e1c498fb6ddac0d24920ba6dd5e0d5568c89dc7c))


### Performance Improvements

* **diff:** stop collapsing a thread from re-parsing its comments ([76ffae8](https://github.com/viicslen/gitura/commit/76ffae875f46763a7f917b9bd9e81aa847e97b09))
* **diff:** stop typing a comment from re-rendering every diff line ([0ced3fd](https://github.com/viicslen/gitura/commit/0ced3fdfae3f4c62c2d5aca122fd4b8f4507e716))

## [0.14.0](https://github.com/viicslen/gitura/compare/v0.13.5...v0.14.0) (2026-11-11)


### Features

* **cli:** open a PR from the command line, in the window you already have ([#43](https://github.com/viicslen/gitura/issues/43)) ([b710880](https://github.com/viicslen/gitura/commit/b7108805e8570cef6f9440dea0f296bb38761203))
* **cli:** open a PR straight from the command line ([505dae5](https://github.com/viicslen/gitura/commit/505dae5ffe6e9863daee15f467d5e7ce48f48520))
* **cli:** open local changes from the command line ([869b6b9](https://github.com/viicslen/gitura/commit/869b6b9eaa8a6609c86f9ad82ea7fbbbfc629652))
* **cli:** open local changes from the command line, in the window you already have ([#44](https://github.com/viicslen/gitura/issues/44)) ([6af61ae](https://github.com/viicslen/gitura/commit/6af61ae0514b682763513830a5acdc1f9f33e3c6))


### Bug Fixes

* **pr-list:** drop merged PRs from the list when leaving the PR view ([#41](https://github.com/viicslen/gitura/issues/41)) ([bca408b](https://github.com/viicslen/gitura/commit/bca408b0dce1c0aea47b64271ef74d82ac0e3295))
* **pr-list:** reflect merges and edits from the PR view in the list ([59286e6](https://github.com/viicslen/gitura/commit/59286e60ca4460327d753b5b5e39b2dd56d7219a))

## [0.13.5](https://github.com/viicslen/gitura/compare/v0.13.4...v0.13.5) (2026-11-10)


### Bug Fixes

* **nix:** stop gitura opening to a blank window from app launchers ([#39](https://github.com/viicslen/gitura/issues/39)) ([b77f9d0](https://github.com/viicslen/gitura/commit/b77f9d064715961ca913ae516d1960a67d5103c2))
* **nix:** wrap gitura so WebKitGTK finds GSettings schemas ([0b1580f](https://github.com/viicslen/gitura/commit/0b1580f6bceb89806f634c887903632fd353fcb0))

## [0.13.4](https://github.com/viicslen/gitura/compare/v0.13.3...v0.13.4) (2026-11-10)


### Bug Fixes

* **nix:** show gitura in app launchers ([#37](https://github.com/viicslen/gitura/issues/37)) ([1d9f70f](https://github.com/viicslen/gitura/commit/1d9f70fbc7643bede8bb7c968e2b9c1b26c0c4f9))

## [0.13.3](https://github.com/viicslen/gitura/compare/v0.13.2...v0.13.3) (2026-11-10)


### Bug Fixes

* **deps:** bump echo to v4.16.3 for Dependabot advisories ([9a8372e](https://github.com/viicslen/gitura/commit/9a8372e0adfaa71ecd3ffdf271263b254c78e147))
* **diff:** strip comment-preview tags until stable ([21e296f](https://github.com/viicslen/gitura/commit/21e296f08472aba187de6698ff35605718d016b1))
* **diff:** strip stray angle brackets from inline thread previews ([0e7a477](https://github.com/viicslen/gitura/commit/0e7a4777f029e39f03c85029e8189070330e0bb2))

### License

* relicense under AGPL-3.0; releases up to v0.13.2 remain MIT ([148e6ba](https://github.com/viicslen/gitura/commit/148e6ba68a7ba89f62a3b3a38befbd4fe8ab67e5))

## [0.13.2](https://github.com/viicslen/gitura/compare/v0.13.1...v0.13.2) (2026-11-10)


### Bug Fixes

* **app:** re-check asset proxy redirects against the host allowlist ([57f71ea](https://github.com/viicslen/gitura/commit/57f71ea2cb1b68ac66c17ab0a53b07f0bfd119a7))

## [0.13.1](https://github.com/viicslen/gitura/compare/v0.13.0...v0.13.1) (2026-11-10)


### Bug Fixes

* **nix:** use stdenv.hostPlatform.isLinux ([af1af95](https://github.com/viicslen/gitura/commit/af1af9555d3b14b134ee76471c69265e6eefaabc))

## [0.13.0](https://github.com/viicslen/gitura/compare/v0.12.1...v0.13.0) (2026-11-09)


### Features

* **frontend:** merge, squash, rebase or close a PR from the title strip ([07e2548](https://github.com/viicslen/gitura/commit/07e25482e8ae345faa7077c23f8e73224901c591))
* **frontend:** zoom markdown images in a lightbox on click ([24176c2](https://github.com/viicslen/gitura/commit/24176c204017703f2398ffd68c4e2c7f6ab0c00a))
* **github:** merge and close the loaded pull request ([73a90aa](https://github.com/viicslen/gitura/commit/73a90aae473831fa97db9f35338ff744b5a5ee35))
* **review:** merge, squash, rebase or close a PR without leaving gitura ([#31](https://github.com/viicslen/gitura/issues/31)) ([f3e4cda](https://github.com/viicslen/gitura/commit/f3e4cda25da66e7f9e22a7a8be147b503af714d6))

## [0.12.1](https://github.com/viicslen/gitura/compare/v0.12.0...v0.12.1) (2026-11-09)


### Bug Fixes

* **nix:** add git to nativeCheckInputs ([d98befb](https://github.com/viicslen/gitura/commit/d98befbb000d0efeed7bd23b6ccfde75b32f8d6e))

## [0.12.0](https://github.com/viicslen/gitura/compare/v0.11.0...v0.12.0) (2026-11-09)


### Features

* **frontend:** review local changes and send comments to a command ([e040de5](https://github.com/viicslen/gitura/commit/e040de55207be276599229bc829db19d0d614e6d))
* **local-review:** review local changes before they're a PR and send comments to your agent ([#28](https://github.com/viicslen/gitura/issues/28)) ([fd83267](https://github.com/viicslen/gitura/commit/fd83267a4f9ca220a74e33e677c9bacc0b1abd98))
* **local-review:** serve local git changes through the PR file and draft APIs ([85bad9a](https://github.com/viicslen/gitura/commit/85bad9ab864f544788c7faeebaf0246e8ab99d9b))

## [0.11.0](https://github.com/viicslen/gitura/compare/v0.10.0...v0.11.0) (2026-11-09)


### Features

* **frontend:** improve PR list page and exact org/repo filtering ([1211816](https://github.com/viicslen/gitura/commit/12118160ffd8d26376e781a28a33373c8ba71dd1))
* **pr-list:** exact org/repo filtering and a denser, scannable PR list ([#26](https://github.com/viicslen/gitura/issues/26)) ([7e451e8](https://github.com/viicslen/gitura/commit/7e451e8f445c2b30352b7a857f2dc22dd3ec2cee))

## [0.10.0](https://github.com/viicslen/gitura/compare/v0.9.1...v0.10.0) (2026-11-09)


### Features

* **settings:** allow choosing installed system fonts ([b4dd028](https://github.com/viicslen/gitura/commit/b4dd0282666ef45f10c686f9f315589c00389c64))

## [0.9.1](https://github.com/viicslen/gitura/compare/v0.9.0...v0.9.1) (2026-11-09)


### Bug Fixes

* **markdown:** proxy private repo images through the GitHub API ([2833bc5](https://github.com/viicslen/gitura/commit/2833bc56dc9fa7120bb1d8c2988126b0ca8da5cd))

## [0.9.0](https://github.com/viicslen/gitura/compare/v0.8.0...v0.9.0) (2026-11-09)


### Features

* **settings:** sidebar layout with card rows in a smaller dialog ([f42f3fb](https://github.com/viicslen/gitura/commit/f42f3fb8131266a59245b2ff79ae1951b7e6fded))

## [0.8.0](https://github.com/viicslen/gitura/compare/v0.7.0...v0.8.0) (2026-11-09)


### Features

* **files:** leave left/right arrows to the page in the file tree ([76df86a](https://github.com/viicslen/gitura/commit/76df86a42feff287623503644251a24c5295f09b))
* **settings:** rebind file and thread navigation keys ([c91db38](https://github.com/viicslen/gitura/commit/c91db386fa05808b6e8766cede77f6e7854f8dda))
* **settings:** rebind the keys that move between files and threads ([#22](https://github.com/viicslen/gitura/issues/22)) ([bf1b133](https://github.com/viicslen/gitura/commit/bf1b133dbd71d81cec2c3bf09056690b6eabbc1f))
* **ui:** back arrow in the title strip while reviewing a PR ([eb21d07](https://github.com/viicslen/gitura/commit/eb21d072a0cb713ed09de69d26267b4ca11643eb))
* **ui:** count badges on the review view buttons in the side rail ([a7089bc](https://github.com/viicslen/gitura/commit/a7089bcd2b44f4a3f7e9d10af95e257d11748d14))
* **ui:** edit and delete pending draft comments in place ([ba09af3](https://github.com/viicslen/gitura/commit/ba09af38726fcd3af57a9e5a60d449abc25f46ef))
* **ui:** readable default fonts and an Appearance setting ([56eb6e6](https://github.com/viicslen/gitura/commit/56eb6e6cd13333f41535cb86689051fac9db2bc2))

## [0.7.0](https://github.com/viicslen/gitura/compare/v0.6.1...v0.7.0) (2026-11-09)


### Features

* **api:** PR labels, viewed files, guarded body edits and stable review numbers ([efe17de](https://github.com/viicslen/gitura/commit/efe17dec589ba8e398d1f70054111a9249c6c712))
* **comments:** GitHub-style markdown, clickable task lists, labels and tables ([4f24c2c](https://github.com/viicslen/gitura/commit/4f24c2c4f33200acffb2a2f83137ffe4b543e9df))
* **files:** viewed files, filters, line wrap, Vue highlighting and safer drafts ([5ffcce7](https://github.com/viicslen/gitura/commit/5ffcce7ba44b9bd88e9d6c823334b96bac35270e))
* give the app its own icon and show it in the side rail ([408672a](https://github.com/viicslen/gitura/commit/408672a4119b8c9f239e54cf2a7ef1f849ab920b))
* **ui:** edit and delete your own comments in place ([1724908](https://github.com/viicslen/gitura/commit/1724908f189e2b9c31adb63311070717574f4d61))
* **ui:** frameless window with a side rail and an in-app title strip ([d2926f7](https://github.com/viicslen/gitura/commit/d2926f72a0bf3eda3aaa3efe78f4cb339ee0d17b))
* **ui:** review a PR end to end from a side rail, with viewed files and GitHub-style comments ([#19](https://github.com/viicslen/gitura/issues/19)) ([d1134e6](https://github.com/viicslen/gitura/commit/d1134e6414723eb33e32bee8c51b2419e9e5e30a))


### Bug Fixes

* **ui:** let the window grow past the monitor it opened on ([1b1e629](https://github.com/viicslen/gitura/commit/1b1e6291ee9061d0755d05d82916a9581f050057))

## [0.6.1](https://github.com/viicslen/gitura/compare/v0.6.0...v0.6.1) (2026-11-09)


### Bug Fixes

* **nix:** pass desktop and production build tags required by Wails ([e8dfbe4](https://github.com/viicslen/gitura/commit/e8dfbe41c76a8bd6d7959db107ccda36e6022498))

## [0.6.0](https://github.com/viicslen/gitura/compare/v0.5.1...v0.6.0) (2026-11-06)


### Features

* command output streaming ([dddbf6d](https://github.com/viicslen/gitura/commit/dddbf6d688ce0c74fde03b87d53d06adc30947f6))
* **review:** add a PR overview tab with reviews and general comments ([f9de0eb](https://github.com/viicslen/gitura/commit/f9de0eba09401999dea6bdec097c6f64cbb0b83b))
* **review:** JetBrains-style side-by-side diff with inline threads and reviewing ([cfdc876](https://github.com/viicslen/gitura/commit/cfdc8764cd5676f212b77a206e2eef5051ff08cb))
* **review:** review PRs in a JetBrains-style split diff with threads inline ([#16](https://github.com/viicslen/gitura/issues/16)) ([801039e](https://github.com/viicslen/gitura/commit/801039e5f46664aa8fc7b6c4fd003829bc77d331))
* **review:** scroll split diff panes in sync through change blocks ([35b5f43](https://github.com/viicslen/gitura/commit/35b5f435a4097ce0213560e281101b807d875f49))
* **review:** show changed files as a folder tree in a resizable sidebar ([70feea2](https://github.com/viicslen/gitura/commit/70feea2996467f958cba05b5857ab9a463c6cbce))


### Bug Fixes

* handle avatars correctly ([4603bfd](https://github.com/viicslen/gitura/commit/4603bfd445711c6469179b77a3a8e94c54fa3751))
* **nix:** build the dev shell with the current Go toolchain ([f9a1d06](https://github.com/viicslen/gitura/commit/f9a1d06a66bfcb0762775841e3c0b646a2a75a9d))
* **nix:** update stale flake hashes and compute them in dependency order ([6756ecd](https://github.com/viicslen/gitura/commit/6756ecd9904562423467d78920a03fc3f161eddf))
* **pr-list:** show a retryable error when GitHub search is unavailable ([8ffd31e](https://github.com/viicslen/gitura/commit/8ffd31e88c9ed520c699843e7f239a6c6c64e4c0))
* **review:** stop the shorter diff pane bouncing while scrolling ([20a71cf](https://github.com/viicslen/gitura/commit/20a71cf89c1936e875a04e54d01567faa1666a49))

## [0.5.1](https://github.com/viicslen/gitura/compare/v0.5.0...v0.5.1) (2026-09-29)


### Bug Fixes

* **nix:** make the frontend build work in the sandbox ([501ca0e](https://github.com/viicslen/gitura/commit/501ca0e1aeaa69f6b25ecc6a7ba1d62cfef2feff))
* **runner:** put the gosec suppression in a form gosec reads ([4d547a4](https://github.com/viicslen/gitura/commit/4d547a48d4d93c61a37650b8f1d6b0468354f967))
* **runner:** substitute command placeholders per argument ([6dd4a04](https://github.com/viicslen/gitura/commit/6dd4a041ecf1f7f4904d5ffe4fb640ef5db2bbdd))

## [0.5.0](https://github.com/viicslen/gitura/compare/v0.4.0...v0.5.0) (2026-04-14)


### Features

* add refresh button to pr page ([90fd59f](https://github.com/viicslen/gitura/commit/90fd59f6a5ec8a2f0fcf0330a6c3d7063b38085a))

## [0.4.0](https://github.com/viicslen/gitura/compare/v0.3.0...v0.4.0) (2026-04-07)


### Features

* add option to run commands based on the PR comments and code blocks ([6bd93d6](https://github.com/viicslen/gitura/commit/6bd93d6eb71999962f7e0ccbbf42bcdf8f83b87c))
* add per pr local path ([f70d25b](https://github.com/viicslen/gitura/commit/f70d25b6c280bda080511e661472ef31e6388481))
* improve command running ([eea62ba](https://github.com/viicslen/gitura/commit/eea62baf256503c0cdc5df85fa2aee73d9a8d611))

## [0.3.0](https://github.com/viicslen/gitura/compare/v0.2.1...v0.3.0) (2026-04-03)


### Features

* add syntax highlighting and single-side view for added/removed files ([115674b](https://github.com/viicslen/gitura/commit/115674bf5c46bbb0a7f62c95731b5e1448308c28))

## [0.2.1](https://github.com/viicslen/gitura/compare/v0.2.0...v0.2.1) (2026-04-03)


### Bug Fixes

* **nix:** move CGO_ENABLED into env to fix nixpkgs conflict ([a8eb452](https://github.com/viicslen/gitura/commit/a8eb452751571317dc3c5958fdff410ef214bb71))

## [0.2.0](https://github.com/viicslen/gitura/compare/v0.1.0...v0.2.0) (2026-04-03)


### Features

* add Nix flake with versioned package definition and release-please integration ([5e90729](https://github.com/viicslen/gitura/commit/5e907293927d9d78c48115dd5e30cbc0e9f5d160))
* add Nix flake with versioned package definition and release-please integration ([#8](https://github.com/viicslen/gitura/issues/8)) ([7d3e739](https://github.com/viicslen/gitura/commit/7d3e73967b09ac57133883f41ab3e5e01c27871a))


### Bug Fixes

* general issues with file review comments ([999e201](https://github.com/viicslen/gitura/commit/999e20172ad2e6c3576dec19a29b6ec06eda78a1))
* remove vendor/ from git and restore placeholder vendorHash ([c0d08dd](https://github.com/viicslen/gitura/commit/c0d08dd940dff3cbf1027a4c4a623f9bbbd22087))
* replace placeholder hashes - vendor Go modules and use importNpmLock for frontend ([f9990e7](https://github.com/viicslen/gitura/commit/f9990e74a0decb02ca0ba46cd36900164faa726a))
* restore GitHub sync for pending review on PR load ([77e7221](https://github.com/viicslen/gitura/commit/77e72211a472e27d983c2b99ab36487f3ab4291f))

## [0.1.0](https://github.com/viicslen/gitura/compare/v0.0.1...v0.1.0) (2026-04-01)


### Features

* changed files view ([05cccdd](https://github.com/viicslen/gitura/commit/05cccddd97b10ee8892d16cb10cf2d1cee22f781))


### Bug Fixes

* resolve 404 and button label bugs in PR review flow ([c58d5cf](https://github.com/viicslen/gitura/commit/c58d5cfd39c618003309635cbf21178d0bdd81dc))
