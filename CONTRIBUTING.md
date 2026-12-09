# Contributing

Contributions are welcome, especially:

- adapters for implementations that aren't covered yet,
- cross-check runs (`crosscheck/`) against newer versions of an
  implementation,
- vectors for parts of the spec that aren't covered,
- reports of places where the vectors and the spec disagree.

These vectors are only useful if they come from the spec alone. If they
copied an implementation, they would be testing that implementation against
itself, and projects under other licenses could not use them safely. The
rules below keep it that way. Please read them before you send a change.

## The generator is written from the spec only

These rules apply to everything that produces expected values:
`internal/m17/`, `cmd/m17gen/` and `vectors/`.

- **The pinned spec is the only source.** `spec/PIN` names the version and
  the `M17_spec` commit. Work from that text, its tables and its equations.
- **Don't read implementation source** while you work on the generator. That
  means libm17, OpenRTX, Codec 2, pyM17, m17rt, MMDVMHost, go-m17 or any
  other M17 implementation. Don't search for it or ask for snippets of it
  either. If you have worked on one of those projects, say so in your pull
  request.
- **Don't copy the spec's code listings.** The spec's prose is GFDL 1.3, but
  its code listings are GPLv2:
  - the address encoder and decoder examples,
  - the MATLAB Golay snippet,
  - the `PRBS9` C++ class.

  Don't paste or translate them into this repo. Write the code from the
  prose and the equations. Data tables (puncture patterns, Golay matrices,
  sync words) are facts, and you may encode them with a section reference.
- **Cite the section.** Every constant, table and algorithm gets a comment
  `// spec <version> §<section>`. Every vector carries `spec_version` and
  `spec_sections`.
- **Check against the spec's own examples first.** These are values the spec
  publishes, such as CRC check values and callsign encodings. Add them as
  unit tests before anything else. If one fails, that is something to
  report, not something to tune toward.
- **Quote the spec.** A commit that adds or changes an algorithm or an
  expected value quotes the relevant spec text, with its section, in the
  commit message.

## Disagreements are reported, not fixed by matching

If an implementation and the vectors disagree, **don't change either one to
make them agree**. Open an issue instead, with:

- the vector id,
- both outputs,
- the spec text and section,
- which reading of the spec looks right, and why.

The maintainer records it in `FINDINGS.md`. If the spec doesn't say what a
receiver should do, the vector is marked `decoder_expectation:
"unspecified"`: every implementation's output is recorded, and none of them
is judged.

## Vectors are generated, never edited

- Don't edit files under `vectors/` by hand. Change the generator, then run
  `make vectors`.
- Output must be deterministic. Use sorted map keys and stable ids, and
  record any random seed in the vector.
- `make check` must pass before you send a pull request. It runs `go vet`,
  the unit tests and schema validation, and it fails if the committed
  `vectors/` differ from a fresh generation.

## Adapters

An adapter is a separate program that the harness starts. It speaks JSON on
stdin and stdout, as described in [README.md](README.md#writing-an-adapter).

- **Put each adapter in its own directory under `adapters/`, with its own
  license.** If it links copyleft code, it takes that license. The adapters
  for libm17 and MMDVMHost are GPL-2.0, the one for OpenRTX is GPL-3.0, and
  the one for pyM17 is AGPL-3.0.
  Nothing outside the adapter's directory may link or import the
  implementation. That keeps the harness and the generator MIT.
- **Read only what you need for the interface:** the implementation's README,
  its public API headers or generated API docs, signatures and data layouts.
  Read them to call the library, never to settle a disagreement.
- **Return outputs only from the implementation.** If it has no function for
  an operation, reply `unsupported`. Don't reimplement the step in the
  adapter, or a pass says nothing about the implementation.
- **Record your sources in `PROVENANCE.md`.** List the files you read, with
  the commit or version, and add the cross-check run's results to its table.

## Licenses of contributions

By contributing, you agree to these licenses:

- code in the generator, the harness and `internal/`: [MIT](LICENSE),
- vector data: [CC0](vectors/LICENSE),
- an adapter: the license in its own directory.
