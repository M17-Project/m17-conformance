# m17-conformance

Reference test vectors, generator and harness for M17 RF-layer conformance.
`REQUIREMENTS.md` is the brief. Read it before starting a phase. This file
covers how to work here.

## Clean-room rules (these come first)

- **The spec is the only source.** Target: M17 spec **2.2.0**, `M17_spec`
  `main` at commit `02ea095dfb87112cf12aa0a24d6f20b8b8430719`, recorded in
  `spec/PIN`. Cite it as https://spec.m17project.org (built from `main`). The
  local copy is `~/projects/M17SpecWorkspace/M17_spec/M17_spec.tex`. Read the
  pinned commit (`git show <commit>:M17_spec.tex`) and don't change that repo.
  Read `dev` or draft branches only for the V2.x profile.
- **New spec releases:** if `main` moves past the pin, stop and tell N1ADJ.
  Don't re-pin by yourself. Versioning (N1ADJ, 2026-12-09): `vectors/`
  follows the current pin only; the last state generated from each earlier
  spec is tagged `spec-<version>` (e.g. `spec-2.1.1`). See
  `investigations/spec-2.2.0-repin.md`.
- **Never open, grep, read or search these**, even for "just checking":
  `~/projects/libm17`, `~/projects/openrtx`, `~/projects/M17_Implementations`,
  `~/projects/codec2`, `~/projects/m17-fme`, `~/projects/mvoice`,
  `~/projects/mrefd`, `~/projects/pyM17`, `~/projects/m17rt`, Cargo's copy
  of m17rt under `~/.cargo/git`, `~/projects/m17-MMDVM-workspace` (N1ADJ's
  MMDVM work: clones, notes and its own `CLAUDE.md`), the unpacked sources
  under `bin/` (OpenRTX, libm17, pyM17, MMDVMHost), or any other M17/Codec2 implementation. Don't run
  repo-wide `grep`/`find` from `~/projects`. Don't web-search for or fetch
  implementation source (GitHub code, gists, blog posts with code).
- **The spec's prose is GFDL 1.3. Its code listings are GPLv2.** The listings
  are: the address encoder and decoder examples (Address Encoding appendix),
  the MATLAB Golay G/H snippet (Golay Encoder appendix), and the `PRBS9` C++
  class (BERT Details appendix, three listings). Read them to understand the
  algorithm, but don't paste or transliterate them into this repo. Write the
  code from the prose, tables and equations. Data tables (puncture patterns,
  Golay matrices, sync words) are facts you may encode, with a section cite.
- **Exceptions, for adapters only** (N1ADJ, 2026-12-03 and 2026-12-05):
  - **libm17:** its README and its public API header(s), meaning the ones a
    user of the library includes.
  - **OpenRTX:** the M17 headers `openrtx/include/protocols/M17/*.hpp` and
    `openrtx/include/core/crc.h`, at the pinned commit (read with
    `git show <commit>:<path>`), as listed by the interface survey
    (`investigations/survey-baseband-apis.md`). Not `.cpp`/`.c` files, other
    headers, tests (`tests/`) or platform code; the build may compile sources
    named in the survey without them being read.
  - **pyM17** (N1ADJ, 2026-12-05): its README and the output of
    `python -m pydoc` for its public modules (signatures and docstrings, no
    function bodies), at the pinned commit. Not the `.py` files themselves,
    tests or examples.
  - **m17rt** (N1ADJ, 2026-12-05): its README and its generated API docs
    (`cargo doc`, signatures and doc comments, no function bodies), at the
    pinned commit. Not the `.rs` files themselves, tests or examples.
  - **MMDVMHost** (N1ADJ, 2026-12-07): `M17-Project/MMDVMHost` at the pinned
    commit, read with `git show <commit>:<path>` from the clone in
    `~/projects/m17-MMDVM-workspace/MMDVMHost` (never its working tree):
    `README.md`, and the headers `M17Control.h`, `M17Network.h`,
    `M17CRC.h`, `M17Convolution.h`, `Golay24128.h`, `M17Utils.h`,
    `M17LSF.h`, plus `Defines.h` and `M17Defines.h` for the modem tags and
    frame lengths. Not `.cpp` files or other headers; the build may compile
    sources without them being read. Only the clone's remotes and commit
    ids may otherwise be looked at.

  Read them only to learn function signatures and data layouts. Never use a
  header or doc to settle a disagreement. Record in `PROVENANCE.md` which files were
  read and when.
- **Other implementations are black boxes.** Run them only as separate programs
  through an adapter. When outputs disagree, don't read their source to find
  out why. Record it in `FINDINGS.md` and ask N1ADJ.
- **Never make outputs agree by changing them.** Don't change the generator to
  match an implementation, or an expected value to match the generator. A
  disagreement becomes a `FINDINGS.md` entry: the vector, both outputs, the spec
  text with section, and which reading looks right.
- **REQUIREMENTS.md numbers are hints.** When one disagrees with the spec, the
  spec wins. Add a finding.
- **Provenance:** every constant, table and algorithm in the generator carries
  a comment `// spec <version> §<section>`. Every vector carries
  `spec_version` and `spec_sections`. Append to `PROVENANCE.md` (feeds the
  README section) whenever you use a new source or run a new implementation.

## Layout

```
spec/PIN            spec version and commit the vectors follow
internal/m17/       clean-room algorithms written from the spec (MIT)
internal/vector/    vector format; schema and consistency tests
cmd/m17gen/         generator (layer1.go, layer2.go, ...)
cmd/m17harness/     CLI that runs adapters against vectors (MIT)
adapters/go-m17/    adapter for github.com/jancona/m17 (its own Go module)
adapters/libm17/    (Phase 2) adapter for libm17. It links libm17, so it is
                    GPL-2.0-or-later with its own LICENSE. Nothing outside
                    this dir links it.
adapters/pym17/     adapter for pyM17. It imports pyM17, so it is
                    AGPL-3.0-or-later with its own LICENSE.
adapters/m17rt/     adapter for m17rt (its own Cargo crate, MIT)
adapters/mmdvmhost/ adapter for MMDVMHost. It links MMDVMHost, so it is
                    GPL-2.0-only with its own LICENSE. Built and run in the
                    bookworm VM (investigations/mmdvmhost-adapter-plan.md).
crosscheck/         harness -record output; the generator reads it to fill
                    cross_checked_with
schema/             JSON Schemas for vectors and manifest
vectors/            generated data (CC0); manifest.json at top
FINDINGS.md  FINDINGS-closed.md  PROVENANCE.md  README.md
LICENSE (MIT)  vectors/LICENSE (CC0)
```

## Generator

- Go module path `github.com/M17-Project/m17-conformance`. Keep the owner in
  `go.mod` and a single README constant. Don't hard-code it elsewhere.
- The generator has its own clean-room implementation and does not import
  `github.com/jancona/m17`. That library is tested only through its adapter.
  Sharing code would make its pass prove nothing.
- Adapters are separate executables. The harness only starts them as
  processes (JSON on stdin, JSON on stdout) and never links or imports
  implementation code. That keeps the harness MIT whatever an adapter's licence.
- Deterministic output: sorted map keys, stable ids, fixed seeds recorded in the
  vector. `make vectors` regenerates everything; `make check` fails if
  `vectors/` differs from a fresh generation.
- Bit arrays are `{"hex": ..., "bits": N}`: lowercase hex, MSB first, zero
  padded on the right. Symbols are integer arrays of −3/−1/+1/+3.
- Never edit files in `vectors/` by hand. Change the generator and run
  `make vectors`.

## Commands

```
make vectors     # regenerate vectors/
make check       # go vet, go test, schema validation, regeneration diff
make harness     # build bin/m17harness and bin/adapter-go-m17
./bin/m17harness run -adapter ./bin/adapter-go-m17 -layer 1
./bin/m17harness run -adapter ./bin/adapter-go-m17 -record crosscheck/go-m17.json   # then make vectors
```

## Working practice

- Work in phases (REQUIREMENTS.md §10). Stop for N1ADJ's review at the end of
  each phase. Don't start the next one.
- Before writing an algorithm, quote the spec section in the commit or PR
  description. Test it first against the spec's own published examples (e.g. CRC
  check values). A published example that fails is a finding, not something to
  tune toward.
- When the spec is silent or ambiguous about decoder behaviour, set
  `decoder_expectation: "unspecified"`, write a finding, and keep going.
- Commit in small steps on a branch. Changes reach `main` only through a
  pull request to `M17-Project/m17-conformance`, and CI (`check`,
  `libm17`) must pass first. Don't push to `main` directly.

## Remotes, pull requests and other projects

- Push, and open or update pull requests, only when the person you are
  working with asks. Before pushing, check `git remote -v` and push only to
  the remote they named. Don't add remotes.
- Don't open issues, pull requests or comments on other projects
  (implementations or the spec) on anyone's behalf. A disagreement with
  another implementation goes into `FINDINGS.md` in a pull request here. The
  maintainer (N1ADJ) decides whether and how to report it upstream.
