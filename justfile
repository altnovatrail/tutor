# tutor's own recipes: build, test and lint its Go code in the devcontainer, and start the board,
# the check board or its record mode. The ci- ones are what .github's shared go.yml runs, one job
# each, in the toolchain stage of .devcontainer/Dockerfile, from a checkout without the spec
# submodule: their names are the same in every Go repository of NovaTrail, and
# what they run is this repository's own.
# The documents are checked by spec's recipe: just -f spec/justfile docs-check-repo

set shell := ["bash", "-euo", "pipefail", "-c"]

# The tools only the checks need, at exact versions. Each is a Go program run straight from its
# module, as module-kit's justfile runs them, so nothing is installed for it: the Go module proxy
# serves that version and the checksum database vouches for it. Dependabot does not see them,
# so they are raised by hand.
GOVULNCHECK := "golang.org/x/vuln/cmd/govulncheck@v1.9.0"
GO_LICENSES := "github.com/google/go-licenses/v2@v2.0.1"

# Build every package, the eval runner among them.
build:
    go build ./...

# Run every test.
test:
    go test ./...

# Run the linters and check the formatting; nothing is changed.
lint:
    golangci-lint run ./...

# Format the code in place, the way lint checks it.
fmt:
    golangci-lint fmt ./...

# This recipe asks for each eval key that is not set yet, without showing it, so that no key lands
# in the shell's history; Enter skips that model. Its arguments go to tutor-eval board.
# Start the check board on http://127.0.0.1:8080.
board *args:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -z "${TUTOR_ANTHROPIC_API_KEY:-}" ]; then
        read -rsp 'Anthropic key for eval, or Enter to skip: ' TUTOR_ANTHROPIC_API_KEY
        echo >&2
    fi
    if [ -z "${TUTOR_OPENAI_API_KEY:-}" ]; then
        read -rsp 'OpenAI key for eval, or Enter to skip: ' TUTOR_OPENAI_API_KEY
        echo >&2
    fi
    export TUTOR_ANTHROPIC_API_KEY TUTOR_OPENAI_API_KEY
    exec go run ./cmd/tutor-eval board {{ args }}

# This recipe asks for no key: the record mode asks no model. The sheets go to samples/sheets-v1,
# out of git. Its arguments go to tutor-eval board.
# Start the record mode of the board on http://127.0.0.1:8080.
record *args:
    go run ./cmd/tutor-eval board -record {{ args }}

# This recipe asks for no key either. The sheets of the author's free-form plan, three sheets of
# parts, go to samples/free-v1, out of git. Its arguments go to tutor-eval board.
# Start the record mode on the author's free-form sheets.
free-record *args:
    go run ./cmd/tutor-eval board -record -dir samples/free-v1 -bank eval/free-bank.json -plan eval/free-author.json {{ args }}

# This recipe asks for no key either. The author's ten sheets of the extended measurement, solved in
# free form and written messily on purpose, go to samples/free-messy-v1, out of git. Its arguments go
# to tutor-eval board.
# Start the record mode on the author's messy free-form sheets.
messy-record *args:
    go run ./cmd/tutor-eval board -record -dir samples/free-messy-v1 -bank eval/free-bank.json -plan eval/free-messy.json {{ args }}

# This recipe asks for no key either. The author's 54 sheets of lines for the set of admission, of
# nine tasks that gen sheets made, go to samples/author-v1, out of git. Its arguments go to
# tutor-eval board.
# Start the record mode on the author's sheets of the set of admission.
admit-record *args:
    go run ./cmd/tutor-eval board -record -dir samples/author-v1 -bank eval/author-bank.json -plan eval/author-sheets.json {{ args }}

# This recipe asks for the Anthropic key for eval if it is not set yet, without showing it, so that
# no key lands in the shell's history; with -stub the run needs none, and Enter skips it. Its
# arguments go to tutor-eval run: -part dev or -part test, and the rest.
# Run the measurement on a part of the split of the author's sheets, after its estimate and your yes.
measure *args:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -z "${TUTOR_ANTHROPIC_API_KEY:-}" ]; then
        read -rsp 'Anthropic key for eval, or Enter with -stub: ' TUTOR_ANTHROPIC_API_KEY
        echo >&2
    fi
    export TUTOR_ANTHROPIC_API_KEY
    exec go run ./cmd/tutor-eval run {{ args }}

# This recipe asks for the Anthropic key for eval if it is not set yet, as measure does; with -stub it
# needs none. It runs every set that admits an entry of the library's list, stage by stage, each into
# a log of its own in synthetic/admission, out of git, and says at the end what the rules of admission
# say of each entry. It prints what each stage is expected to cost and starts after your yes; the
# whole run, with what its logs spent already, stays within $30, and stopped, it goes on by the same
# command. Its arguments go to tutor-eval admission, such as -stub or a lower -max-usd.
# Run every set that admits an entry of the library's list, after its estimate and your yes.
admission *args:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -z "${TUTOR_ANTHROPIC_API_KEY:-}" ]; then
        read -rsp 'Anthropic key for eval, or Enter with -stub: ' TUTOR_ANTHROPIC_API_KEY
        echo >&2
    fi
    export TUTOR_ANTHROPIC_API_KEY
    exec go run ./cmd/tutor-eval admission {{ args }}

# This recipe is measure on the 40 sheets that code draws for free writing, in synthetic/free-v1, out
# of git, and it asks for the key as measure does; the run logs in synthetic/runs. Its arguments go
# to tutor-eval run: -part dev, -part test or -part all, and the rest.
# Run the measurement of free writing on the 40 sheets code draws, after its estimate and your yes.
free *args:
    just measure -dir synthetic/free-v1 -bank eval/free-bank.json -plan eval/free-sheets.json {{ args }}

# This recipe asks for the Anthropic key for eval if it is not set yet, as measure does; with -stub
# the runs need none. It runs the judge and the reading — without a key, with the right and the
# false keys, at the other heights of digits and on the states — over all the author's three sheets
# of free writing in samples/free-v1, each after its estimate and your yes, and prints each report
# on the terminal. The logs and the reports go to samples/runs, out of git, and the reports hold no
# handwriting. Each run is capped at $1, so that both stay within $2. Its arguments go to both runs,
# such as -stub or another -max-usd. A run you say no to, or one that stops short, does not keep the
# other from running, and the report is of the logs there are.
# Run the judge and the reading on the author's three free-form sheets.
live *args:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -z "${TUTOR_ANTHROPIC_API_KEY:-}" ]; then
        read -rsp 'Anthropic key for eval, or Enter with -stub: ' TUTOR_ANTHROPIC_API_KEY
        echo >&2
    fi
    export TUTOR_ANTHROPIC_API_KEY
    stamp="$(date -u +%Y%m%d-%H%M%S)"
    judge="samples/runs/${stamp}-live-judge.jsonl"
    reading="samples/runs/${stamp}-live-reading.jsonl"
    status=0
    go run ./cmd/tutor-eval run -part all -max-usd 1 -dir samples/free-v1 -bank eval/free-bank.json -plan eval/free-author.json -log "$judge" {{ args }} || status=1
    go run ./cmd/tutor-eval run -kind reading -part all -max-usd 1 -reads keys,heights,states -set samples/free-v1,eval/free-bank.json,eval/free-author.json -log "$reading" {{ args }} || status=1
    for log in "$judge" "$reading"; do
        if [ -f "$log" ]; then
            go run ./cmd/tutor-eval report "$log" || status=1
            if [ -f "${log%.jsonl}.md" ]; then cat "${log%.jsonl}.md"; fi
        fi
    done
    exit "$status"

# The file of the open views of the measurement's tasks, which tutor's release carries for canvas's
# sample page: what the learner sees of each task of the banks, and none of its key, solution,
# traps or checks. A change to one of those files fails the tests until this recipe writes the file
# anew. The new file takes the old one's place only once it is written whole.
# Write eval/open-tasks.json anew from the files of the measurement's tasks.
open-tasks:
    #!/usr/bin/env bash
    set -euo pipefail
    new="$(mktemp -u eval/open-tasks.XXXXXX.json)"
    trap 'rm -f "$new"' EXIT
    go run ./cmd/tutor-eval open -file "$new" eval/bank.json eval/free-bank.json
    mv "$new" eval/open-tasks.json

# What .github's shared release.yml runs to build a release, in the toolchain-core stage of the
# commit it releases, from that commit's tree as git archive writes it, and then signs every file.
# The release is the Go module's tag, which api builds from, and its files are
# the source of that commit, tutor_<version>_source.tar.gz; the open views of the measurement's
# tasks, tutor_<version>_open-tasks.json, a copy of eval/open-tasks.json, which canvas's CI puts
# into its sample page; and SHA256SUMS over both. dist/ is made afresh and holds plain files
# alone.
# Build a release's files into dist/, for a version such as v0.1.0.
release-files version:
    #!/usr/bin/env bash
    set -euo pipefail
    version={{ quote(version) }}
    if ! [[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
        echo "release-files: the version is v<major>.<minor>.<patch>, as v0.1.0, not ${version}" >&2
        exit 1
    fi
    # Only a tree that git archive wrote holds a commit's files and nothing else. A working copy
    # also holds what git does not track, samples/ among it, the author's handwriting, which never
    # leaves it. So the recipe refuses a folder with .git, and one that holds a folder
    # .gitignore names at the top, dist/ aside: no commit's tree has one.
    if [ -e .git ]; then
        echo "release-files: this folder has .git; run it in a tree that git archive wrote, as release.yml does: git archive HEAD | tar -x -C <folder>" >&2
        exit 1
    fi
    while IFS= read -r line; do
        folder="${line#/}"
        folder="${folder%/}"
        if [[ "$line" =~ ^/[^/*?]+/$ ]] && [ "$folder" != dist ] && [ -e "$folder" ]; then
            echo "release-files: ${folder}/ is here, and git ignores it, so this is no tree that git archive wrote" >&2
            exit 1
        fi
    done < .gitignore
    if [ ! -f eval/open-tasks.json ]; then
        echo "release-files: eval/open-tasks.json, the open views a release carries, is not here" >&2
        exit 1
    fi
    rm -rf dist
    mkdir dist
    name="tutor_${version}"
    # The same tree gives the same bytes: names sorted, no owner, one time for every entry, the
    # one git archive gave each file, and no name or time in the gzip header. The spec submodule
    # is an empty folder in such a tree and stays out by name.
    tar --create --format=gnu --sort=name --owner=0 --group=0 --numeric-owner --mode=go-w \
        --mtime="@$(stat -c %Y justfile)" --exclude=./dist --exclude=./spec \
        --transform="s,^\.,${name},S" --file=- . | gzip -n -9 > "dist/${name}_source.tar.gz"
    cp eval/open-tasks.json "dist/${name}_open-tasks.json"
    (cd dist && sha256sum -- "${name}_open-tasks.json" "${name}_source.tar.gz" > SHA256SUMS)

# Every file the code embeds with //go:embed is in the paths of release.yml, and so is the file of
# open views, so that a change to it gives a release. Then release-files on a small tree of its
# own: it refuses, each for its reason, a version without v, a folder with .git, a tree with a folder
# git ignores and one without the file of open views, leaving dist/ as it was, writes three files with names .github's release takes and sums
# that check, the file of open views as it is, leaves dist/ and spec/ at the top out of the archive
# but not a nested folder named spec, and gives the same bytes twice, a second apart.
# Check release.yml's paths against what the code embeds, and release-files in a temporary folder.
release-files-test:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    fail() {
        echo "release-files-test: $*" >&2
        if [ -s "$tmp/out" ]; then
            echo "release-files said last:" >&2
            cat "$tmp/out" >&2
        fi
        exit 1
    }
    while IFS=: read -r file directive; do
        read -ra patterns <<< "${directive#//go:embed }"
        for pattern in "${patterns[@]}"; do
            embedded="$(dirname "${file#./}")/${pattern#all:}"
            grep -qxF "        ${embedded}" .github/workflows/release.yml || fail "${embedded}, which ${file#./} embeds, is not in the paths of .github/workflows/release.yml"
        done
    done < <(grep -r --include='*.go' --exclude='*_test.go' --exclude-dir=spec --exclude-dir=testdata '^//go:embed ' . || true)
    grep -qxF "        eval/open-tasks.json" .github/workflows/release.yml || fail "eval/open-tasks.json, which a release carries, is not in the paths of .github/workflows/release.yml"
    tree="$tmp/tree"
    mkdir -p "$tree/dist" "$tree/spec" "$tree/internal/spec" "$tree/eval"
    cp justfile LICENSE .gitignore "$tree/"
    cp eval/open-tasks.json "$tree/eval/"
    echo old > "$tree/dist/old"
    echo kept > "$tree/internal/spec/kept.txt"
    run() { (cd "$tree" && just release-files "$1") > "$tmp/out" 2>&1; }
    # A refusal counts only for its own reason: the run fails, and says why.
    refused() { ! run "$1" && grep -qF -- "$2" "$tmp/out"; }
    refused 0.1.0 "the version is v<major>" || fail "it took a version without v"
    mkdir "$tree/.git"
    refused v0.0.0 "this folder has .git" || fail "it ran in a folder with .git"
    rmdir "$tree/.git"
    for ignored in samples synthetic; do
        mkdir "$tree/$ignored"
        refused v0.0.0 "${ignored}/ is here, and git ignores it" || fail "it ran in a tree with ${ignored}/, which git ignores"
        rmdir "$tree/$ignored"
    done
    mv "$tree/eval/open-tasks.json" "$tmp/open-tasks.json"
    refused v0.0.0 "eval/open-tasks.json, the open views a release carries, is not here" || fail "it ran in a tree without eval/open-tasks.json"
    [ -f "$tree/dist/old" ] || fail "it emptied dist/ before it refused"
    mv "$tmp/open-tasks.json" "$tree/eval/"
    run v0.0.0 || fail "it failed on a tree that git archive could write"
    archive="$tree/dist/tutor_v0.0.0_source.tar.gz"
    [ "$(ls "$tree/dist" | tr '\n' ' ')" = "SHA256SUMS tutor_v0.0.0_open-tasks.json tutor_v0.0.0_source.tar.gz " ] || fail "dist/ holds $(ls "$tree/dist" | tr '\n' ' ')"
    cmp -s "$tree/dist/tutor_v0.0.0_open-tasks.json" eval/open-tasks.json || fail "the file of open views in dist/ is not eval/open-tasks.json"
    for file in "$tree"/dist/*; do
        [[ "$(basename "$file")" =~ ^[A-Za-z0-9_+][A-Za-z0-9._+-]*$ ]] || fail "$(basename "$file") is not a name release.yml takes"
    done
    (cd "$tree/dist" && sha256sum --quiet --check SHA256SUMS) || fail "SHA256SUMS does not check"
    [ "$(wc -l < "$tree/dist/SHA256SUMS")" -eq 2 ] || fail "SHA256SUMS does not sum both files"
    entries="$(tar --list --gzip --file="$archive")"
    grep -qx 'tutor_v0.0.0/LICENSE' <<< "$entries" || fail "LICENSE is not in the archive"
    grep -qx 'tutor_v0.0.0/eval/open-tasks.json' <<< "$entries" || fail "eval/open-tasks.json is not in the archive"
    grep -qx 'tutor_v0.0.0/internal/spec/kept.txt' <<< "$entries" || fail "a nested folder named spec is not in the archive"
    ! grep -qv '^tutor_v0.0.0/' <<< "$entries" || fail "an entry is outside tutor_v0.0.0/"
    ! grep -qE '^tutor_v0.0.0/(dist|spec)(/|$)' <<< "$entries" || fail "dist/ or spec/ is in the archive"
    first="$(sha256sum < "$archive")"
    sleep 1
    run v0.0.0 || fail "it failed the second time"
    [ "$(sha256sum < "$archive")" = "$first" ] || fail "the same tree gave other bytes"
    echo "release-files-test: ok"

# The golden log of the reading names the version of module-kit its build held, so a raise of
# module-kit in go.mod leaves it behind. spec's xrepo ship runs this by .github/pins.json once go.mod
# requires the release; the folder, for the files of the release, is empty, since the pin names none.
# Only the version is written: a release that changes anything else of the log fails the test, and
# go test ./internal/report -update writes the golden files anew, for a reader to look at. xrepo gate
# plays the pin before the release is out, under a go.work that replaces module-kit while go.mod keeps
# the version before: the version is written then too, and the test, which that build cannot pass, is
# left to ship.
# Write the version of module-kit that go.mod requires into the golden log of the reading.
pin-module-kit tag folder="":
    #!/usr/bin/env bash
    set -euo pipefail
    work="$(go env GOWORK)"
    export GOWORK=off
    tag={{ quote(tag) }}
    golden=internal/report/testdata/reading-stub.jsonl
    if ! [[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
        echo "pin-module-kit: ${tag} is no tag vX.Y.Z of a release of module-kit" >&2
        exit 1
    fi
    required="$(go list -m -f '{{ "{{" }}.Version{{ "}}" }}' github.com/altnovatrail/module-kit)"
    played=false
    if [ "$required" != "$tag" ]; then
        if ! grep -qE '^replace github\.com/altnovatrail/module-kit =>' "$work" 2>/dev/null; then
            echo "pin-module-kit: go.mod requires module-kit ${required}, not ${tag}" >&2
            exit 1
        fi
        played=true
    fi
    sed -i -E "1s/\"module_kit\":\"[^\"]*\"/\"module_kit\":\"${tag}\"/" "$golden"
    if $played; then
        echo "pin-module-kit: ${golden} names module-kit ${tag}, unchecked: go.mod requires ${required}, and go.work replaces it"
        exit 0
    fi
    # GOFLAGS may skip that very test, as xrepo gate's does.
    if ! GOFLAGS='' go test -count=1 -run '^TestReadingLogOfTheStub$' ./internal/report; then
        echo "pin-module-kit: module-kit ${tag} changes more of the golden files than its version: write them by go test ./internal/report -update, and read what changed" >&2
        exit 1
    fi
    echo "pin-module-kit: ${golden} names module-kit ${tag}"

# pin-module-kit on a copy of the tree, whose golden log names another version: it writes the one
# go.mod requires and nothing else, and refuses, writing nothing, a tag go.mod does not require and
# one that is no tag; a golden file that differs in more than the version fails it; and under a
# go.work that replaces module-kit it writes a tag go.mod does not require. Code written for the next
# module-kit does not build on the release go.mod still requires: then, and only under such a go.work,
# the two checks that build are left to ship's gate, which runs them at the release, as CI does.
# Check pin-module-kit in a temporary folder.
pin-module-kit-test:
    #!/usr/bin/env bash
    set -euo pipefail
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    fail() { echo "pin-module-kit-test: $*" >&2; cat "$tmp/out" >&2; exit 1; }
    : > "$tmp/out"
    tree="$tmp/tree"
    mkdir "$tree"
    cp -r go.mod go.sum justfile ./*.go admission eval internal provider words "$tree/"
    golden=internal/report/testdata/reading-stub.jsonl
    tag="$(GOWORK=off go list -m -f '{{ "{{" }}.Version{{ "}}" }}' github.com/altnovatrail/module-kit)"
    run() { (cd "$tree" && env -u GOWORK just pin-module-kit "$1" "$tmp") > "$tmp/out" 2>&1; }
    # The golden log as a release of module-kit leaves it, by the tag.
    of() { sed -E "1s/\"module_kit\":\"[^\"]*\"/\"module_kit\":\"$1\"/" "$golden"; }
    of v0.0.1 > "$tmp/stale"
    of "$tag" > "$tmp/want"
    ! cmp -s "$tmp/stale" "$tmp/want" || fail "the golden log names no version of module-kit"
    cp "$tmp/stale" "$tree/$golden"
    for wrong in v0.0.2 main; do
        ! run "$wrong" || fail "it took ${wrong}, which go.mod does not require"
        cmp -s "$tmp/stale" "$tree/$golden" || fail "it wrote the golden log before it refused ${wrong}"
    done
    left=""
    if grep -qE '^replace github\.com/altnovatrail/module-kit =>' "$(go env GOWORK)" 2>/dev/null \
        && ! (cd "$tree" && GOWORK=off go build ./...) > "$tmp/out" 2>&1; then
        left=", but for the checks that build: the code is ahead of module-kit ${tag}, which go.mod requires"
    else
        run "$tag" || fail "it failed on ${tag}, which go.mod requires"
        cmp -s "$tmp/want" "$tree/$golden" || fail "the golden log is not the one of ${tag}"
        echo >> "$tree/internal/report/testdata/reading-stub.md"
        ! run "$tag" || fail "it passed golden files that differ in more than the version"
        grep -qF "changes more of the golden files" "$tmp/out" || fail "it failed for another reason"
    fi
    printf 'go 1.27.0\n\nuse .\n\nreplace github.com/altnovatrail/module-kit => ../module-kit\n' > "$tree/go.work"
    run v0.0.1 || fail "it failed under a go.work that replaces module-kit"
    cmp -s "$tmp/stale" "$tree/$golden" || fail "under the go.work the golden log is not the one of v0.0.1"
    echo "pin-module-kit-test: ok${left}"

# Run lint, the linters and the formatting check, under the name go.yml runs.
ci-lint: lint

# The packages whose code or tests start goroutines, which ci-test runs with the race detector: the
# library's calls to the models, the board's checks, and the adapters' tests on servers of
# httptest. The rest start none, but for the runner's parallel tests, which share nothing they
# write, and run without the detector, which would take most of the job's time on them.
# TestRaceStartsGoroutines, in tutor_test.go, holds this list to the code both ways.
RACE := ". ./internal/board ./provider/claude ./provider/gpt"

# Run every test, without the test cache, and the checks of the release recipe and of the pin of
# module-kit, which are shell and not Go: the packages of RACE with the race detector, then the rest without it. The coverage of
# both runs goes to coverage/go.out, one Go profile in one mode, which the coverage job of .github's
# shared go.yml sends to Codecov. A package's lines count by its own tests: -coverpkg=./... would
# make the profile far larger and the run twice as long for little more coverage. -timeout 15m
# leaves the race detector its margin, and the job's own timeout
# of 20 still stops a test that hangs. Both runs go to the end, so that a failure of the first does
# not hide one of the second.
ci-test: release-files-test pin-module-kit-test
    #!/usr/bin/env bash
    set -euo pipefail
    mkdir -p coverage
    rm -f coverage/go.out coverage/race.out coverage/rest.out
    race="$(go list {{ RACE }})"
    rest="$(go list ./... | grep -vxF -e "$race" || true)"
    if [ -z "$rest" ]; then
        echo "ci-test: RACE names every package, and the run without the detector would have none" >&2
        exit 1
    fi
    status=0
    # shellcheck disable=SC2086 # the lists are import paths, one word each
    go test -race -count=1 -timeout 15m -covermode=atomic -coverprofile=coverage/race.out $race || status=1
    # shellcheck disable=SC2086
    go test -count=1 -timeout 15m -covermode=atomic -coverprofile=coverage/rest.out $rest || status=1
    if [ "$status" -ne 0 ]; then
        exit "$status"
    fi
    { cat coverage/race.out; tail -n +2 coverage/rest.out; } > coverage/go.out
    rm -f coverage/race.out coverage/rest.out

# The drawn samples of spec's eval protocol that the tests hold to what tutor-eval draw writes,
# one of each kind it draws (internal/evalsample's testdata), checked against spec's rules of a
# sample by spec's own recipe, with the buf of the toolchain stage. go test -update in
# internal/evalsample writes them anew.
# Check the drawn samples of testdata with spec's sample-check.
sample-check:
    just -f spec/justfile sample-check internal/evalsample/testdata/*.json

# Run sample-check under the name the repository's own job Samples in ci.yml runs; it needs the
# spec submodule, which go.yml does not check out.
ci-sample-check: sample-check

# canvas's synthetic samples, which tutor's runner must read: the release of canvas
# by its exact tag, and the SHA-256 of its archive of the samples. The archive's signature was
# verified once, when the tag was pinned, by just -f spec/justfile release-verify canvas <tag>
# synthetic-samples_<tag>.tar.gz; from then on this sum holds the file. A new tag of
# canvas is pinned so again: both lines, the signature of its archive verified, and just
# canvas-check green.
CANVAS_TAG := "v0.1.6"
CANVAS_SYNTHETIC_SHA256 := "c538462f4a25274de49da6412b10ffaf163ce8a851222697e3aa954073c0166a"

# Download the samples of the pinned release of canvas into synthetic/canvas-<tag>, checked against
# their sum, with nothing in the archive but its samples, and write the tree of eval/ at each tag
# of tutor they name into synthetic/tutor-trees/<tag>, by git archive: the runner reads a sample's
# task with the bank at that tag, so a bank changed since takes nothing from the samples. A tag
# the clone lacks is fetched without --depth, so a full clone stays full. Both are written anew.
# The archive of the pinned tag also holds pages of boxes, the surface workbook, which the format no
# longer has and the runner does not read: they are left out, and this step goes with a pin of a
# release without them.
# Fetch canvas's synthetic samples and the trees of tutor's tags they name.
canvas-fetch:
    #!/usr/bin/env bash
    set -euo pipefail
    tag={{ quote(CANVAS_TAG) }}
    file="synthetic-samples_${tag}.tar.gz"
    dir="synthetic/canvas-${tag}"
    trees=synthetic/tutor-trees
    tmp="$(mktemp -d)"
    trap 'rm -rf "$tmp"' EXIT
    curl -fsSL --proto '=https' --proto-redir '=https' --retry 3 --retry-all-errors \
        -o "$tmp/$file" "https://github.com/altnovatrail/canvas/releases/download/${tag}/${file}"
    (cd "$tmp" && echo {{ quote(CANVAS_SYNTHETIC_SHA256) }}"  $file" | sha256sum --check --strict --quiet) \
        || { echo "canvas-fetch: $file is not the file its pinned SHA-256 holds" >&2; exit 1; }
    if tar -tzf "$tmp/$file" | grep -qvE '^synthetic-[0-9]+\.json$'; then
        echo "canvas-fetch: $file holds more than synthetic-NNN.json" >&2
        exit 1
    fi
    rm -rf -- "$dir"
    mkdir -p "$dir"
    tar -xzf "$tmp/$file" -C "$dir" --no-same-owner --no-same-permissions
    node -e 'const fs = require("fs"); const dir = process.argv[1];
        for (const f of fs.readdirSync(dir)) { if (JSON.parse(fs.readFileSync(dir + "/" + f, "utf8")).workbook) fs.rmSync(dir + "/" + f); }' "$dir"
    # The tags of tutor the samples name, each a version, as the runner takes one.
    tags="$(node -e 'const fs = require("fs"); const dir = process.argv[1]; const tags = new Set();
        for (const f of fs.readdirSync(dir)) { const t = JSON.parse(fs.readFileSync(dir + "/" + f, "utf8")).task?.tutor?.tag; if (/^v[0-9]+\.[0-9]+\.[0-9]+$/.test(t ?? "")) tags.add(t); }
        console.log([...tags].sort().join("\n"));' "$dir")"
    while read -r t; do
        [ -n "$t" ] || continue
        git rev-parse -q --verify "refs/tags/${t}^{commit}" >/dev/null \
            || git fetch --quiet --no-tags origin "refs/tags/${t}:refs/tags/${t}"
        rm -rf -- "${trees:?}/$t"
        mkdir -p "$trees/$t"
        git archive "$t" eval | tar -x -C "$trees/$t"
    done <<< "$tags"

# Check that the runner reads canvas's synthetic samples: each held to spec's rules, read by the
# task it names at its tag of tutor, and run on the stub, with no key and no cost (tutor-eval
# canvas). Then the runner's reports it wrote are held to spec's rules of a report by spec's recipe
# report-check, without a check of tutor's own, with all the samples of the set after --samples.
# The runs log in a folder of their own, written anew.
# Check that the runner reads the samples of the pinned release of canvas, and spec's check of its reports.
canvas-check: canvas-fetch
    #!/usr/bin/env bash
    set -euo pipefail
    runs=synthetic/runs/canvas-check
    rm -rf -- "$runs"
    go run ./cmd/tutor-eval canvas -dir synthetic/canvas-{{ CANVAS_TAG }} -at synthetic/tutor-trees -runs "$runs"
    shopt -s nullglob
    reports=("$runs"/*-canvas-{{ CANVAS_TAG }}.*.report.json)
    if [ "${#reports[@]}" -eq 0 ]; then
        echo "canvas-check: the run wrote no runner's report of the set" >&2
        exit 1
    fi
    just -f spec/justfile report-check "${reports[@]}" --samples synthetic/canvas-{{ CANVAS_TAG }}/*.json

# The check fails on a spoiled sample: in a copy of the samples, the first names an open view of
# another digest, which sample-check still passes, and the check refuses it as another task.
# Check that tutor-eval canvas fails on a spoiled sample of canvas.
canvas-check-test: canvas-fetch
    #!/usr/bin/env bash
    set -euo pipefail
    src="synthetic/canvas-{{ CANVAS_TAG }}"
    bad="${src}-spoiled"
    out="$(mktemp)"
    trap 'rm -f "$out"; rm -rf -- "$bad" "$bad-runs"' EXIT
    rm -rf -- "$bad" "$bad-runs"
    cp -r "$src" "$bad"
    first="$(find "$bad" -maxdepth 1 -name '*.json' -printf '%f\n' | sort | head -n 1)"
    zeros="$(printf '0%.0s' {1..64})"
    sed -i -E "s/(\"open_view_digest\": \"sha256:)[0-9a-f]{64}\"/\1${zeros}\"/" "$bad/$first"
    grep -qF "sha256:${zeros}" "$bad/$first" || { echo "canvas-check-test: the spoil did not take in $first" >&2; exit 1; }
    if go run ./cmd/tutor-eval canvas -dir "$bad" -at synthetic/tutor-trees -runs "$bad-runs" >"$out" 2>&1; then
        echo "canvas-check-test: the check passed a spoiled sample" >&2
        exit 1
    fi
    grep -F "$first: " "$out" | grep -qF "refused as another task" \
        || { echo "canvas-check-test: the check failed for another reason:" >&2; tail -n 5 "$out" >&2; exit 1; }
    echo "canvas-check-test: ok"

# Run the check of canvas's synthetic samples, and its test on a spoiled one, as the repository's
# own job Canvas in ci.yml runs them: they need the spec submodule and the network.
# Run canvas-check and canvas-check-test, as CI does.
ci-canvas-check: canvas-check canvas-check-test

# Fail on a known vulnerability in code this module reaches.
ci-vuln:
    go run {{ GOVULNCHECK }} ./...

# The list is ALLOWED_LICENSES, SPDX identifiers separated by commas, which .github's go.yml sets.
# Fail if a package this module is built from carries a license outside that list.
ci-licenses:
    @[ -n "${ALLOWED_LICENSES:-}" ] || { echo "ci-licenses: ALLOWED_LICENSES is empty or not set. CI takes it from .github's go.yml; to run this here, set it to the list there." >&2; exit 1; }
    go run {{ GO_LICENSES }} check ./... --allowed_licenses="$ALLOWED_LICENSES"
