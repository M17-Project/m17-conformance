# Move to the M17-Project organization: plan

**Status:** draft for N1ADJ (2026-12-09). Method C is chosen: an org owner
creates an empty repo, and N1ADJ pushes to it. Nothing else has been done.

REQUIREMENTS.md §11.1 says to start at `jancona/m17-conformance` and to "move
to the M17-Project organization at the first release". After the move, the
repo is public at `github.com/M17-Project/m17-conformance`. N1ADJ looks
after it as a repository admin, not as an org owner.

## What exists today

- `jancona/m17-conformance`, **private**. It has no releases and no Actions
  secrets. Issue #1 is closed. Neither the issue nor the four collaborators
  move.
- **Local only:** the tag `spec-2.1.1`. Branch `repin-2.2.0` is 3 commits
  ahead of `main`. Branch `spec-proposals` exists locally and on the old
  remote. The other local branches are merged.
- **History:** 75 commits, all by N1ADJ under his personal commit email,
  about 10 MiB packed. A scan found no secrets. The `~/projects/...` paths in
  CLAUDE.md, the Makefile examples and the prompts are harmless.
- **Owner references to change** (`jancona/m17-conformance`):
  - `go.mod`, and every Go import under `cmd/` and `internal/`
  - the module lines in `adapters/{go-m17,libm17,mmdvmhost,openrtx}/go.mod`
  - the `$id` in both files under `schema/`
  - the clone URL in the README
  - CLAUDE.md (the remote, the module path)

  `vectors/` has no reference to this repo. Its 850 `github.com/jancona/m17`
  strings name the go-m17 library, which is not moving, so they stay. So do
  the `jancona/m17` mentions in PROVENANCE.md, FINDINGS*.md and
  `investigations/`.

## Method: an empty org repo, then a push

An org owner creates `M17-Project/m17-conformance` empty, and N1ADJ pushes
the chosen refs to it. The Git history moves as it is. Issues,
collaborators and settings do not, and there is no redirect from the old
URL. That is fine here, because nobody is meant to follow the old URL.

Because there is no redirect, the rename can land on `main` **before** the
first push. The new repo starts with the right module path, and its first
CI run tests the final state.

## Steps

### 1. Before the push (N1ADJ, everything still private)

1. **Finish in-flight work.** Merge `repin-2.2.0` to `main`.
2. **Decide on `spec-proposals`.** Push it to the new repo as a public
   branch, merge it first, or leave it out.
3. **Findings review gate (REQUIREMENTS §11.5).** The push makes these
   public:
   - `FINDINGS.md` and `FINDINGS-closed.md`
   - `investigations/`: the draft reports to libm17 and OpenRTX (F-204,
     F-206, F-305), and the prompts used to fix go-m17
   - `proposals/`, if `spec-proposals` goes too
   - **every earlier version of those files in the history**

   Editing a file now does not withdraw a finding. To withdraw one, rewrite
   the history (`git filter-repo`) in a fresh clone and push that clone.

   - Recommendation: publish the full history. It is the evidence for the
     clean-room order that PROVENANCE.md claims ("only now was the source
     read …").
   - Decide whether the maintainers named in the findings hear about them
     before they become public. Per CLAUDE.md, any notice goes out only
     with N1ADJ's approval.
4. **Commit email.** All 75 commits carry N1ADJ's personal email, and it
   will be public. Either leave it, or switch future commits to a GitHub
   noreply address. Rewriting the old commits isn't worth it.
5. **Rename, on a local branch `move-to-m17-project`, then merge to
   `main`.** Don't push this to the old remote.
   - `go.mod`: `module github.com/M17-Project/m17-conformance`. Then
     rewrite every import (`gofmt -r` or `sed`, then `goimports`).
   - The module line in each adapter's `go.mod`.
   - `schema/*.json`: `$id` becomes
     `https://github.com/M17-Project/m17-conformance/schema/...`.
   - README: the clone URL, plus a line on who started and maintains the
     project.
   - CLAUDE.md, "Privacy of findings": the new remote, the public status,
     and what may be posted from now on. Also update the module-path line.
   - `FINDINGS.md`: replace the "Not public" header with the agreed status.
   - REQUIREMENTS.md §11.1: add a note that the move is done.
   - Add **CONTRIBUTING.md**. Outside contributors have to follow the
     clean-room rules too, or the generator stops being independent. Cover
     these rules:
     - the generator is written from the spec only;
     - every constant gets a spec cite;
     - disagreements become findings and are never tuned away;
     - adapters keep their own licenses;
     - vectors are never edited by hand.
   - `make check` must pass with **no change under `vectors/`**.

### 2. Org owner (someone with owner rights on M17-Project)

1. Create **`M17-Project/m17-conformance`**, **private**, and **empty**: no
   README, license or .gitignore, so the first push isn't rejected as
   unrelated history.
2. Give N1ADJ the **Admin** role on it (see below).
3. Check that the org's Actions policy lets the repo run GitHub-authored
   actions (`actions/checkout`, `actions/setup-go`,
   `actions/upload-artifact`). The CI needs them.
4. Once N1ADJ says the review gate is passed, **make it public**. If the
   org lets repo admins change visibility, N1ADJ can do this himself.

### 3. Push and publish (N1ADJ)

1. Swap the remotes and push:

   ```
   git remote rename origin jancona
   git remote add origin git@github.com:M17-Project/m17-conformance.git
   git push -u origin main
   git push origin spec-2.1.1        # and spec-proposals, if decided
   ```

   Push named refs only, not `--mirror` or `--all`, so that stale local
   branches stay local.
2. CI (`check` and `libm17`) must pass on the new repo while it is still
   private.
3. Repo settings:
   - description, topics (`m17`, `conformance`, `test-vectors`), and a
     homepage link to the spec
   - wiki off
   - a ruleset on `main` that requires the `check` job and blocks force
     pushes
4. Go public (N1ADJ, or the org owner as in step 2.4).
5. **First release.** Tag `v0.1.0` (or whichever version is chosen) on
   `main` and write GitHub release notes. Say which spec the vectors follow,
   and point to `spec-2.1.1` for the earlier set. Then check from a clean
   module cache:
   `go install github.com/M17-Project/m17-conformance/cmd/m17harness@v0.1.0`.
   pkg.go.dev picks the module up after the first fetch.
6. **The old repo.** Keep `jancona/m17-conformance` private, and archive it
   or delete it. It holds the full pre-public state. To contribute through
   pull requests, delete it and fork the org repo under the same name.
   GitHub cannot turn an existing repo into a fork. Deleting is
   irreversible, so do it only after the new repo is verified.
7. Update the links that N1ADJ controls (notes to reviewers, his projects'
   READMEs), and update CLAUDE.md and the project memory with the new
   remote. `git remote remove jancona` once the old repo is gone.

## Permissions to ask for

Ask an M17-Project owner for:

- **The repo created** as in step 2.1. N1ADJ can't create repos in the org.
- **Admin on `M17-Project/m17-conformance`.** Maintain isn't enough: it
  can't manage branch protection or rulesets, collaborators, webhooks or
  visibility, and it can't archive. Admin is GitHub's role for one person
  who runs a project, and it gives no rights on any other M17-Project repo.
- **Optional:** the right to change the repo's visibility. If the org
  limits that to owners, they do the flip at step 2.4.
- **Optional:** a team (for example `m17-conformance-maintainers`) with
  Admin on the repo, so access doesn't depend on one person. Co-maintainers
  can be added to it later.

Org membership isn't needed: an outside collaborator with Admin works the
same for this repo.
