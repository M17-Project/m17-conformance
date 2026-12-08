# Plan: an MMDVMHost adapter, built and run in the bookworm VM

Status: **decided** (N1ADJ, 2026-12-07). Decision 1: the M17-Project fork
at its HEAD, `c6d0a9f7`, not `ef3c6b40`. Decisions 2 to 5 as proposed.
Steps 1 to 3 done (Layer 1 units). Step 4 done for encoding, with the
network layout found by black-box capture rather than a document (N1ADJ,
2026-12-07); receiving cannot be run from the vectors. See FINDINGS.md,
MMDVMHost section.

## Goal

Test MMDVMHost's M17 code against the vectors at Layers 1 to 4, the same
way as OpenRTX: link its code into an adapter, which the harness runs as a
separate program, without reading its `.cpp` files. MMDVMHost has no
baseband code (the modem firmware does the 4FSK), so Layer 5 does not
apply.

The VM matters because MMDVMHost is a Linux program. Its own `Makefile`
and dependencies (`-lutil`, libmosquitto, nlohmann/json) work there
unchanged, so the adapter can link the real `Log`, `CM17Control` and
`CM17Network` rather than stubs. On macOS the survey linked only the unit
classes.

## What was checked (2026-12-07)

- **VM:** `bookworm`, Debian 12.12, aarch64. `ssh -o BatchMode=yes` works
  with the address from `utmctl ip-address bookworm`. `~/projects` is
  mounted at `/home/jim/projects` (9p plus FUSE), so the repository is
  shared, but at a different path from the Mac.
- **Toolchain in the VM:** g++ 12.2, make, git, pkg-config, python3.
  `libmosquitto-dev` and `nlohmann-json3-dev` are installed. Go is **1.19**,
  older than the 1.24 the adapters' `go.mod` files ask for. No cargo.
- **Local clones** (metadata only: remotes and commits, no files read):
  `~/projects/m17-MMDVM-workspace/MMDVMHost` is checked out at upstream
  g4klx `81d32da3`. It has an `m17` remote (`M17-Project/MMDVMHost`), but
  not the commit the survey read (`ef3c6b40`). The workspace also holds
  N1ADJ's own MMDVM work (his forks, PR notes and its own `CLAUDE.md`).
- **The survey** (`~/projects/m17-api-survey.md`, section 2c) lists the
  public entry points used below.

## Decisions for N1ADJ before starting

1. **Which MMDVMHost.** The M17-Project fork at the survey's `ef3c6b40`
   (fetched into the clone from the `m17` remote), or g4klx upstream?
   Proposed: the M17-Project fork, which is what M17 hotspots run, pinned
   by commit.
2. **What may be read.** As for OpenRTX: `README.md`, and these headers at
   the pinned commit with `git show <commit>:<path>`: `M17Control.h`,
   `M17Network.h`, `M17CRC.h`, `M17Convolution.h`, `Golay24128.h`,
   `M17Utils.h`, `M17LSF.h`, and the header that defines the modem tags
   (`TAG_HEADER`, `TAG_DATA`, `TAG_LOST`, `TAG_EOT`) and M17 frame lengths.
   No `.cpp` file. The build compiles named `.cpp` files without reading
   them.
3. **How to see what `CM17Control` decodes.** It returns nothing to the
   caller: decoded frames go to `CM17Network` (UDP), the log, and
   JSON/MQTT. Options:
   - (a) Run the real `CM17Network` and receive its UDP on localhost. This
     needs the M17 network packet format, which spec 2.1.1 does not
     define. It would come from a published M17 document, if there is one,
     or from an exception for the format only.
   - (b) Link a capture class in place of `M17Network.cpp`, with the same
     header. That needs only the header, but the bytes `CM17Control` hands
     it are still in the network layout, so (a)'s question remains for
     reading them.
   - (c) Do Layer 1 units only for now, and leave `CM17Control` until the
     format question is settled.

   Proposed: (c) first, then (a) once there is a documented format. For
   the transmit direction (network to RF through `readModem`), the same
   format is needed as input.
4. **Go in the VM.** The adapter would follow the OpenRTX pattern (a Go
   `main` with a cgo shim), which needs Go 1.24 or newer in the VM.
   Options: install it in the VM (a download from go.dev, or Debian
   backports), or write this adapter in C++ with nlohmann/json, which the
   VM already has. Proposed: install Go, so the adapter shares the other
   adapters' JSON handling and conventions. That download needs your OK.
5. **Never-read list.** Add `~/projects/m17-MMDVM-workspace` to the
   CLAUDE.md never-read list, apart from the files granted in 2, which are
   read from the pinned commit, never from the working tree.

## Design

- **Directory:** `adapters/mmdvmhost/`, its own Go module, GPL-2.0-only
  with its own `LICENSE`. Some MMDVMHost files are "version 2" only, per
  the survey (for example `M17Control.cpp`), so "or later" is not
  available.
- **Sources:** `git archive <commit>` into `bin/mmdvmhost/<commit>/src`, as
  for OpenRTX and pyM17. Never the working tree, which holds N1ADJ's own
  changes.
- **Build:** `make adapter-mmdvmhost` on the Mac runs the build in the VM
  over ssh: compile the named sources with the VM's g++, then `go build`
  the adapter to `bin/linux-arm64/adapter-mmdvmhost`. It also writes
  `bin/adapter-mmdvmhost` on the Mac, a wrapper script that runs that
  binary in the VM with `ssh` (with `ControlMaster`, so that one process
  per vector stays fast), passing stdin and stdout through. The harness
  stays on the Mac and still only starts a process.
- **VM address:** looked up with `utmctl ip-address bookworm | head -n 1`
  when the wrapper is written, and the repository path mapped from
  `/Users/jim/projects` to `/home/jim/projects`.
- **`-info`:** `{"implementation": "github.com/M17-Project/MMDVMHost",
  "version": "<commit>"}`.

## Coverage

From the survey's entry points. "Unsupported" means MMDVMHost has no public
function for it, so the adapter reports it, as for the other libraries.

| Op | Entry point | Notes |
|---|---|---|
| `crc16` | `CM17CRC::encodeCRC16`, `checkCRC16` | |
| `callsign_encode`, `callsign_decode` | `CM17Utils::encodeCallsign`, `decodeCallsign` | |
| `golay24_encode`, `golay24_decode` | `CGolay24128::encode24128`, `decode24128` | `decode24128` returns a bool, so uncorrectable words can be flagged |
| `conv_encode`, `viterbi_decode` | `CM17Convolution::encode*`, `decode*` | Only with puncturing included (LSF, stream and packet patterns): vectors with other puncture settings are unsupported |
| `lsf_*`, `stream_*`, `packet_frame_*`, `tx_*` (Layers 2 to 4) | `CM17Control::writeModem`, `readModem` | Decision 3. Interleaver and randomizer are private, so only whole frames |
| `interleave`, `randomize` and their inverses, `puncture`, `bits_to_symbols`, `symbols_to_bits`, `prbs9`, BERT, `data_type_specifier`, `sms_encode` | none | unsupported |
| Layer 5 | none | no baseband in MMDVMHost |

`CM17Control` is configured to accept everything (`selfOnly` false,
`allowEncryption` true). If it filters on the CAN, the adapter sets the
CAN from the vector's LSF; that is configuration, not processing.

## Steps

Each ends with a commit on a local branch. Stop after step 4 for review.

1. Settle decisions 1 to 5; record the read exception in CLAUDE.md and
   PROVENANCE.md.
2. Fetch the pinned commit into the local clone; install Go in the VM if
   agreed; read the granted headers; record them in PROVENANCE.md.
3. Units adapter (Layer 1): build in the VM, wrapper on the Mac, run the
   harness, record `crosscheck/mmdvmhost.json`, `make vectors`
   (`cross_checked_with` only). Disagreements become F-6xx findings.
4. If decision 3 allows: `CM17Control` for Layers 2 to 4, in both
   directions. Results, findings, README section, provenance.

## Later, if wanted

- **The whole daemon as a black box.** Run the unmodified `MMDVMHost`
  binary with a pseudo-terminal as its modem and capture its network
  output. This is the most faithful test, but the fake modem has to answer
  MMDVMHost's start-up handshake, so it needs the MMDVM serial protocol as
  well as the network format. Only worth it if both are documented or
  granted.
- **MMDVM_HS** (hotspot firmware): symbol level only, and it builds on
  macOS already (survey 2b). The VM adds nothing.
- **M17Client:** builds in the VM, but its receiver outputs decoded audio,
  not frames or payload bits, so the vectors cannot judge it. Its M17 units
  are copies of MMDVMHost's.
- **MMDVM** (modem firmware): still needs a host port of its IO layer and
  CMSIS-DSP. The VM does not change that.
