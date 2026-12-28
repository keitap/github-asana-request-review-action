# Changelog

## [2.1.1](https://github.com/keitap/github-asana-request-review-action/compare/v2.1.0...v2.1.1) (2026-12-28)


### CI

* Bump actions/checkout from 7.0.0 to 7.0.1 ([#62](https://github.com/keitap/github-asana-request-review-action/issues/62)) ([58a7ae5](https://github.com/keitap/github-asana-request-review-action/commit/58a7ae51f7f2dd51d2621fe85d58961d29dd7552))
* Bump docker/build-push-action from 7.3.0 to 7.4.0 ([#61](https://github.com/keitap/github-asana-request-review-action/issues/61)) ([8931bb3](https://github.com/keitap/github-asana-request-review-action/commit/8931bb382d10c8f505050c21380d012c19bbede4))
* Bump trufflesecurity/trufflehog from 3.100.1 to 3.100.2 ([#60](https://github.com/keitap/github-asana-request-review-action/issues/60)) ([5022a1c](https://github.com/keitap/github-asana-request-review-action/commit/5022a1c4b5bf14e31236aabbd736883951412472))

## [2.1.0](https://github.com/keitap/github-asana-request-review-action/compare/v2.0.0...v2.1.0) (2026-12-28)


### Features

* take a shared config as an input and merge the repository file over it ([#58](https://github.com/keitap/github-asana-request-review-action/issues/58)) ([be96dd4](https://github.com/keitap/github-asana-request-review-action/commit/be96dd409b6f9d47eb68bcef19e38ded677259cd))


### Bug Fixes

* ignore config keys without a value instead of reading them as 0, false or empty ([#58](https://github.com/keitap/github-asana-request-review-action/issues/58)) ([be96dd4](https://github.com/keitap/github-asana-request-review-action/commit/be96dd409b6f9d47eb68bcef19e38ded677259cd))
* keep a stale review run from overwriting a newer state in Asana ([#63](https://github.com/keitap/github-asana-request-review-action/issues/63)) ([f90b2aa](https://github.com/keitap/github-asana-request-review-action/commit/f90b2aa197cbc4bcefebe76725e720d9ab398370))
* report a config key written twice as an error instead of using the last one ([#58](https://github.com/keitap/github-asana-request-review-action/issues/58)) ([be96dd4](https://github.com/keitap/github-asana-request-review-action/commit/be96dd409b6f9d47eb68bcef19e38ded677259cd))


### Miscellaneous

* set up the repository for contributors and coding agents ([#64](https://github.com/keitap/github-asana-request-review-action/issues/64)) ([def4da6](https://github.com/keitap/github-asana-request-review-action/commit/def4da6e7f1bc0192ebc247547e7a618fed8d685))

## [2.0.0](https://github.com/keitap/github-asana-request-review-action/compare/v1.1.8...v2.0.0) (2026-12-21)


### ⚠ BREAKING CHANGES

* an approval without a review body or line comments now completes the reviewer's review subtask in Asana. Set `complete_subtask_on_approve: false` in the config to keep subtasks open. Each pull request also keeps its own pinned post on the Asana task, and the pull request and review posts have a new layout.

### Features

* complete the review subtask on an approval without comments ([#56](https://github.com/keitap/github-asana-request-review-action/issues/56)) ([76e9a0b](https://github.com/keitap/github-asana-request-review-action/commit/76e9a0bb40fd39a74a7f9473cb0094bbe99ac055))
* keep a pinned Asana comment for each pull request ([289d66f](https://github.com/keitap/github-asana-request-review-action/commit/289d66fc82079479d4d2898f8643d0a57b821327))
* keep a pinned Asana comment for each pull request ([2869d44](https://github.com/keitap/github-asana-request-review-action/commit/2869d44db88bf3b04412d79a77329a1e1e8dde98))
* reassign review subtask to reviewer when review is re-requested ([28cabf1](https://github.com/keitap/github-asana-request-review-action/commit/28cabf1b9ba336665ca211ab51fa82a0391b399b))
* reassign review subtask to reviewer when review is re-requested ([8d2f05f](https://github.com/keitap/github-asana-request-review-action/commit/8d2f05f485b8b8697e752cc2277f2b9040e72456))
* release as v2, because approvals now complete review subtasks by default ([#57](https://github.com/keitap/github-asana-request-review-action/issues/57)) ([d2a7bbd](https://github.com/keitap/github-asana-request-review-action/commit/d2a7bbd6671f1e5b132b24fb799ea8545b7599a9))
* show the pull request state and review comments at a glance in Asana ([#55](https://github.com/keitap/github-asana-request-review-action/issues/55)) ([4ebd3ce](https://github.com/keitap/github-asana-request-review-action/commit/4ebd3ce36dd79a49004a4d70871e813268c4570b))


### Bug Fixes

* find review subtask by pull request number and GitHub login ([8c99b71](https://github.com/keitap/github-asana-request-review-action/commit/8c99b71c96947f273e15c63a493ee26d385a2820))
* keep quotes in Asana posts as typed ([4ebd3ce](https://github.com/keitap/github-asana-request-review-action/commit/4ebd3ce36dd79a49004a4d70871e813268c4570b))
* reassign the subtask only while the review is still requested ([b54a603](https://github.com/keitap/github-asana-request-review-action/commit/b54a6034edad8af7255537f7e95d9525023a1ba5))


### Dependencies

* bump github.com/stretchr/testify from 1.11.1 to 1.12.1 ([0f3e68c](https://github.com/keitap/github-asana-request-review-action/commit/0f3e68caf36fb6fef722a418b3c3721e2b4d9178))
* bump Go from 1.26 to 1.27 ([#48](https://github.com/keitap/github-asana-request-review-action/issues/48)) ([7155a5b](https://github.com/keitap/github-asana-request-review-action/commit/7155a5bfc28a84c75fbe39dd49548f19094e2142))
* bump golang from 1.26 to 1.27 ([d1898a9](https://github.com/keitap/github-asana-request-review-action/commit/d1898a9e0e4b32c1bb6aa51ee2003adb5ab59cfd))
* Bump golang.org/x/oauth2 from 0.36.0 to 0.38.0 ([#51](https://github.com/keitap/github-asana-request-review-action/issues/51)) ([b1b1c87](https://github.com/keitap/github-asana-request-review-action/commit/b1b1c875dc4dbc55b13d19a5af24ac239bcac1e4))


### CI

* add Dependabot cooldown and silence zizmor self-repository finding ([#50](https://github.com/keitap/github-asana-request-review-action/issues/50)) ([3009af6](https://github.com/keitap/github-asana-request-review-action/commit/3009af63f1dcd2d93c4fa8d70edbcfdc43ffd01e))
* bump actions/setup-go from 6.5.0 to 7.0.0 ([e550a12](https://github.com/keitap/github-asana-request-review-action/commit/e550a12946187e60b672bac770dd7bf6672e4950))
* bump actions/setup-go from 6.5.0 to 7.0.0 ([4e9aff2](https://github.com/keitap/github-asana-request-review-action/commit/4e9aff2e39c645a78ed3d54423a39790b80c372a))
* Bump actions/setup-go from 7.0.0 to 7.1.0 ([#54](https://github.com/keitap/github-asana-request-review-action/issues/54)) ([0c78a94](https://github.com/keitap/github-asana-request-review-action/commit/0c78a943d874cb632cf57c864a83651794d8f79c))
* bump docker/login-action from 4.2.0 to 4.4.0 ([7d439a3](https://github.com/keitap/github-asana-request-review-action/commit/7d439a3a313f802e9e559e4a2b435719dd221e0a))
* bump docker/login-action from 4.2.0 to 4.4.0 ([c03774e](https://github.com/keitap/github-asana-request-review-action/commit/c03774e6c04c2f3fc1b716a483eddcb12b01b4a6))
* bump docker/setup-qemu-action from 4.1.0 to 4.2.0 ([667789c](https://github.com/keitap/github-asana-request-review-action/commit/667789c21e7f34eeef351d43f32ef64139dcee87))
* bump docker/setup-qemu-action from 4.1.0 to 4.2.0 ([d539523](https://github.com/keitap/github-asana-request-review-action/commit/d5395239c252ee99af587259b8b4862c581655f5))
* Bump docker/setup-qemu-action from 4.2.0 to 4.4.0 ([#52](https://github.com/keitap/github-asana-request-review-action/issues/52)) ([c86c614](https://github.com/keitap/github-asana-request-review-action/commit/c86c6147964caebe51697940318c8a5d3ec91cf7))
* bump trufflesecurity/trufflehog from 3.95.8 to 3.95.9 ([1ea5690](https://github.com/keitap/github-asana-request-review-action/commit/1ea56906da60e1961d3d092727931b9bafcca3d7))
* bump trufflesecurity/trufflehog from 3.95.8 to 3.95.9 ([0e29b1e](https://github.com/keitap/github-asana-request-review-action/commit/0e29b1e9d1eea069df752e86d370f7f71aa5a60e))
* Bump trufflesecurity/trufflehog from 3.95.9 to 3.100.1 ([#53](https://github.com/keitap/github-asana-request-review-action/issues/53)) ([d4559ff](https://github.com/keitap/github-asana-request-review-action/commit/d4559ff1c207b15dc387dfb86f6d7e7db99ee6a7))
* bump zizmorcore/zizmor-action from 0.5.7 to 0.6.0 ([4a53418](https://github.com/keitap/github-asana-request-review-action/commit/4a53418556f1e6160d9be62fbee0bbffc78f1a58))
* bump zizmorcore/zizmor-action from 0.5.7 to 0.6.0 ([487ffa6](https://github.com/keitap/github-asana-request-review-action/commit/487ffa63a0c3e6852311f19577f363d75cd8c0f0))
* lock workflow dependencies with actions.lock ([#49](https://github.com/keitap/github-asana-request-review-action/issues/49)) ([8c1c61b](https://github.com/keitap/github-asana-request-review-action/commit/8c1c61b76e9a0a2a191c2a13f79113665fc7f4da))

## [1.1.8](https://github.com/keitap/github-asana-request-review-action/compare/v1.1.7...v1.1.8) (2026-07-08)


### Bug Fixes

* paginate story and subtask search to prevent duplicate comments ([f1ec388](https://github.com/keitap/github-asana-request-review-action/commit/f1ec388f9007fe56f7f24d77e347766d21ec46f8))
* paginate story and subtask search to prevent duplicate comments ([08b5123](https://github.com/keitap/github-asana-request-review-action/commit/08b512326f80037c224690805c6d7201c7380c61))


### CI

* bump actions/setup-go from 6.4.0 to 6.5.0 ([a7e0b3d](https://github.com/keitap/github-asana-request-review-action/commit/a7e0b3d0020b92e6256d41a3f01dc2d1099b266a))
* bump actions/setup-go from 6.4.0 to 6.5.0 ([a042140](https://github.com/keitap/github-asana-request-review-action/commit/a0421406a7f15004214898bd50c4fac39c1d03f5))
* bump docker/build-push-action from 7.2.0 to 7.3.0 ([1e72d42](https://github.com/keitap/github-asana-request-review-action/commit/1e72d4293233fba322a600a9cf240c9a2261f9f4))
* bump docker/build-push-action from 7.2.0 to 7.3.0 ([6c89f7c](https://github.com/keitap/github-asana-request-review-action/commit/6c89f7c548f9dc9f599cce36055be76ef2e86c5f))
* bump docker/setup-buildx-action from 4.1.0 to 4.2.0 ([e77a0a2](https://github.com/keitap/github-asana-request-review-action/commit/e77a0a25aef8017e64adfce476d399fc0a26aa9a))
* bump docker/setup-buildx-action from 4.1.0 to 4.2.0 ([738793c](https://github.com/keitap/github-asana-request-review-action/commit/738793c47f6de7a7f074ab08053aedc861acf566))
* bump golangci/golangci-lint-action from 9.2.1 to 9.3.0 ([e665952](https://github.com/keitap/github-asana-request-review-action/commit/e6659524f919da5f0caa317f84e037a9b4dc7dc8))
* bump golangci/golangci-lint-action from 9.2.1 to 9.3.0 ([0323285](https://github.com/keitap/github-asana-request-review-action/commit/03232856423c897b8a9f735a9971963b38dd48f4))
* bump trufflesecurity/trufflehog from 3.95.6 to 3.95.8 ([00f3fbc](https://github.com/keitap/github-asana-request-review-action/commit/00f3fbc8a88eb38819f9dce48a4f0320c4c8b2bf))
* bump trufflesecurity/trufflehog from 3.95.6 to 3.95.8 ([7fb9149](https://github.com/keitap/github-asana-request-review-action/commit/7fb914986edfe587eb3d497689b7505cdb84f6d2))

## [1.1.7](https://github.com/keitap/github-asana-request-review-action/compare/v1.1.6...v1.1.7) (2026-06-23)


### Bug Fixes

* escape Asana html_text and dedupe comment emoji ([520ebe7](https://github.com/keitap/github-asana-request-review-action/commit/520ebe7c5a3c06817cdd8694fbb98b70fe271b26))
* escape dynamic values in Asana html_text and dedupe comment emoji ([d80072b](https://github.com/keitap/github-asana-request-review-action/commit/d80072bd0a3d7a6e35367443c8917cf788840a27))
* use github.Ptr instead of deprecated github.String in test ([96f48f8](https://github.com/keitap/github-asana-request-review-action/commit/96f48f8abef9e9e8a0a2b858d51063f56d0aa37f))


### Dependencies

* bump golang.org/x/oauth2 from 0.35.0 to 0.36.0 ([eacc5f6](https://github.com/keitap/github-asana-request-review-action/commit/eacc5f61024e29ac0786d50eb1cf1b970f08e874))


### CI

* add Dependabot config for gomod, github-actions and docker ([d703b50](https://github.com/keitap/github-asana-request-review-action/commit/d703b507993d74668a638e1a6755093386923758))
* add govulncheck workflow ([6752728](https://github.com/keitap/github-asana-request-review-action/commit/6752728cd7acffd3ab0a67da939c7ed72ecca846))
* add govulncheck workflow ([923e605](https://github.com/keitap/github-asana-request-review-action/commit/923e605a95b24fe06063dac83d3fea6ea28c48a7))
* add security scanning (zizmor + trufflehog) and harden workflows ([90c1484](https://github.com/keitap/github-asana-request-review-action/commit/90c1484db08a248db30b1023568647dc5179267d))
* add security workflow with zizmor and trufflehog ([c41a10f](https://github.com/keitap/github-asana-request-review-action/commit/c41a10f48be47aa964f0a68807112aa1464a775d))
* bump actions/checkout to v7 and release-please-action to v5 ([dac09d6](https://github.com/keitap/github-asana-request-review-action/commit/dac09d6a4dcb197cfe80c052d8cf0218985239db))
* bump docker actions and golangci-lint-action ([b01928f](https://github.com/keitap/github-asana-request-review-action/commit/b01928f90720eaaa491a06fa321ad95f95a2b274))
* bump Go to 1.26 ([7c33bbc](https://github.com/keitap/github-asana-request-review-action/commit/7c33bbcc781852ee6f87ac8be1d3cf3f476a297f))
* bump Go to 1.26 and update GitHub Actions ([f6d1093](https://github.com/keitap/github-asana-request-review-action/commit/f6d1093f3328c28211f5a301a46c8eb1db9a945d))
* bump golangci-lint to v2.12.2 and ignore tests for goconst ([9155da8](https://github.com/keitap/github-asana-request-review-action/commit/9155da86398926e585d93f5829ec0d431f9cd781))
* harden the go-test job after rebase ([ff0732f](https://github.com/keitap/github-asana-request-review-action/commit/ff0732f30159704c86dd276d9462ae97bea91a31))
* pin actions to commit SHA and harden workflow permissions ([46941c9](https://github.com/keitap/github-asana-request-review-action/commit/46941c98284d7419ce9fb93968a34115f189e85b))
* run go test in the test workflow ([7ad13d3](https://github.com/keitap/github-asana-request-review-action/commit/7ad13d3dc2a77735cee2fa0ea44f5f7da6e9b32d))
* run go test in the test workflow ([4a09b10](https://github.com/keitap/github-asana-request-review-action/commit/4a09b10b1d250607319fd79aae286e1cfd63a92e))


### Tests

* add E2E coverage for blockquote review body ([8a30671](https://github.com/keitap/github-asana-request-review-action/commit/8a306711ee69b9c93b661959e360d43a2dfda6d5))
* skip Asana integration tests only when explicitly requested ([0b652b5](https://github.com/keitap/github-asana-request-review-action/commit/0b652b590c30c2070a03ecc75b5c041bb751641f))
* skip Asana integration tests only when explicitly requested ([bf28535](https://github.com/keitap/github-asana-request-review-action/commit/bf28535dc06ee8ae5e8f7881268b32a6d64048a0))

## [1.1.6](https://github.com/keitap/github-asana-request-review-action/compare/v1.1.5...v1.1.6) (2026-03-17)


### Bug Fixes

* fail action on error & add release-please ([4fd0c9e](https://github.com/keitap/github-asana-request-review-action/commit/4fd0c9e311af7fe8a5dc7d68b04256c8b7ffb7db))
* fail GitHub Action when Handle() returns an error ([ddcdafc](https://github.com/keitap/github-asana-request-review-action/commit/ddcdafc4e5922682fe85ec48bec8194dec3c9d69))


### Miscellaneous

* unhide all changelog sections ([18e30e2](https://github.com/keitap/github-asana-request-review-action/commit/18e30e268ad2f2ab1563cf5bbbbb600db95715c3))
* unhide all changelog sections in release-please config ([8c9ad21](https://github.com/keitap/github-asana-request-review-action/commit/8c9ad21647647903e18c454665512d776cbf7b55))


### CI

* add release-please for automated versioning and releases ([7a980ed](https://github.com/keitap/github-asana-request-review-action/commit/7a980ed404099fba8d80c961ca1d67c8acab803c))
* use local Dockerfile for e2e testing ([7c8b5a0](https://github.com/keitap/github-asana-request-review-action/commit/7c8b5a0a109dd7e3542455de0971d2707347a3e8))
* use local Dockerfile for e2e testing ([1548f44](https://github.com/keitap/github-asana-request-review-action/commit/1548f441e56768c4af0afd168b8a6fec101d28d4))
