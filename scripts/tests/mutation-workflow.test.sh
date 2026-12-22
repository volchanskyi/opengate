#!/usr/bin/env bash
# Holds the mutation workflow to its shard partition, its merges and the order of its publish steps.

set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
REPO_ROOT="$(cd "$SCRIPT_DIR/../.." && pwd)"
WORKFLOW="$REPO_ROOT/.github/workflows/mutation.yml"
SHARDS_LIB="$REPO_ROOT/scripts/lib/mutation-shards.sh"
STRYKER_CONFIG="$REPO_ROOT/web/stryker.config.json"

PASS=0
FAIL=0
FAILURES=()

pass() {
  PASS=$((PASS + 1))
  printf '  ok   %s\n' "$1"
}

fail() {
  FAIL=$((FAIL + 1))
  FAILURES+=("$1")
  printf '  FAIL %s\n' "$1" >&2
}

echo "mutation-workflow:"

if [ ! -f "$WORKFLOW" ]; then
  echo "FAIL: $WORKFLOW not found" >&2
  exit 1
fi

# The 90-minute ceiling sits above the widest measured shard, since a shard cut at the ceiling
# reports nothing.
if grep -qE "^[[:space:]]*timeout-minutes:[[:space:]]*90[[:space:]]*$" "$WORKFLOW"; then
  pass "mutation job timeout is a flat 90 minutes (every sharded leg fits under it)"
else
  fail "mutation job must set timeout-minutes: 90"
fi

if grep -qE 'mutation_rust_shard_args' "$WORKFLOW"; then
  pass "rust step selects its mutants through the shard map"
else
  fail "rust step must select mutants via mutation_rust_shard_args"
fi

# cargo-mutants runs the package's whole suite once per mutant, so the config skips the
# multi-second reach measurement in mesh-agent-core.
MUTANTS_TOML="$REPO_ROOT/agent/.cargo/mutants.toml"
if [ -f "$MUTANTS_TOML" ] \
  && grep -q 'additional_cargo_test_args' "$MUTANTS_TOML" \
  && grep -q -- '--skip' "$MUTANTS_TOML" \
  && grep -q 'the_minute_tier_reaches_back_far_enough_to_be_worth_scanning' "$MUTANTS_TOML"; then
  pass "cargo-mutants config keeps the multi-second reach measurement out of every mutant's test run"
else
  fail "agent/.cargo/mutants.toml must skip the reach measurement via additional_cargo_test_args"
fi

REACH_TEST="$REPO_ROOT/agent/crates/mesh-agent-core/tests/reach_test.rs"
if [ -f "$REACH_TEST" ] \
  && grep -q 'fn the_minute_tier_reaches_back_far_enough_to_be_worth_scanning' "$REACH_TEST"; then
  pass "the reach measurement still runs in the normal test suite"
else
  fail "reach_test.rs must keep the_minute_tier_reaches_back_far_enough_to_be_worth_scanning"
fi

if grep -q 'SUMMARY_STATUS=' "$WORKFLOW" \
  && grep -q 'Mutation summary input missing or invalid' "$WORKFLOW" \
  && grep -qE '^[[:space:]]*2\)' "$WORKFLOW"; then
  pass "summarize exit 2 is classified as incomplete input"
else
  fail "summarize exit 2 must fail as incomplete input, not regression"
fi

if grep -qE '^[[:space:]]*0\)[[:space:]]*REGRESSION=0[[:space:]]*;;' "$WORKFLOW" \
  && grep -qE '^[[:space:]]*1\)[[:space:]]*REGRESSION=1[[:space:]]*;;' "$WORKFLOW"; then
  pass "summarize exit 0/1 preserve clean/regression semantics"
else
  fail "summarize exit 0/1 must preserve clean/regression semantics"
fi

if [ -f "$SHARDS_LIB" ]; then
  # shellcheck source=/dev/null
  . "$SHARDS_LIB"
  pass "scripts/lib/mutation-shards.sh exists and sources cleanly"

  want_ids="$(mutation_go_shards | tr ' ' '\n' | sort | tr '\n' ' ')"
  have_ids="$(grep -oE 'shard:[[:space:]]*go-[a-z0-9-]+' "$WORKFLOW" \
    | sed -E 's/shard:[[:space:]]*//' | sort -u | tr '\n' ' ')"
  if [ "$want_ids" = "$have_ids" ]; then
    pass "workflow matrix Go shard ids match the shard map"
  else
    fail "workflow shard ids drifted from map: map='$want_ids' wf='$have_ids'"
  fi

  have_rust="$(mutation_rust_shards | tr ' ' '\n' | sort | tr '\n' ' ')"
  meaningful_rust="rust-agent-host rust-agent-logs rust-agent-loops rust-core-alerts-conditions rust-core-alerts-evaluator rust-core-alerts-event rust-core-alerts-retro-plan rust-core-alerts-retro-scan rust-core-alerts-sink rust-core-correlate-divergence rust-core-correlate-ranking rust-core-discovery rust-core-identity rust-core-ml-analysis rust-core-ml-backfill-drain rust-core-ml-backfill-reads rust-core-ml-backfill-tiers rust-core-ml-host-sources rust-core-ml-redaction rust-core-ml-sampling rust-core-ml-store-sink rust-core-runtime rust-core-runtime-lifecycle rust-core-session-dispatch rust-core-session-link rust-core-session-sending rust-core-session-terminal rust-protocol-wire rust-tsdb-blocks rust-tsdb-encoding rust-tsdb-surface "
  if [ "$have_rust" = "$meaningful_rust" ]; then
    pass "Rust shard ids describe their owned behavior"
  else
    fail "Rust shard ids must describe behavior (got='$have_rust')"
  fi

  workflow_rust="$({ grep -oE 'shard:[[:space:]]*rust-[a-z0-9-]+' "$WORKFLOW" || true; } \
    | sed -E 's/shard:[[:space:]]*//' | sort -u | tr '\n' ' ')"
  if [ "$have_rust" = "$workflow_rust" ]; then
    pass "workflow matrix rust legs match the shard map"
  else
    fail "rust matrix drifted from map (want='$have_rust' got='$workflow_rust')"
  fi

  read -r -a rust_shards <<<"$(mutation_rust_shards)"

  rust_pkg_bad=""
  declare -A rust_catchall=()
  declare -A rust_pkg_seen=()
  for shard in "${rust_shards[@]}"; do
    pkg="$(mutation_rust_shard_package "$shard")" \
      || {
        rust_pkg_bad="$rust_pkg_bad [$shard:no-package]"
        continue
      }
    [ -d "$REPO_ROOT/agent/crates/$pkg/src" ] \
      || rust_pkg_bad="$rust_pkg_bad [$shard:no-such-package:$pkg]"
    rust_pkg_seen[$pkg]=1
    if [ "$(mutation_rust_shard_units "$shard")" = "rest" ]; then
      [ -n "${rust_catchall[$pkg]:-}" ] \
        && rust_pkg_bad="$rust_pkg_bad [$pkg:two-catch-alls:$shard+${rust_catchall[$pkg]}]"
      rust_catchall[$pkg]="$shard"
    fi
  done
  for pkg in "${!rust_pkg_seen[@]}"; do
    [ -n "${rust_catchall[$pkg]:-}" ] || rust_pkg_bad="$rust_pkg_bad [$pkg:no-catch-all]"
  done
  if [ -z "$rust_pkg_bad" ]; then
    pass "each Rust package has exactly one catch-all shard"
  else
    fail "Rust shard package map is wrong:$rust_pkg_bad"
  fi

  rust_carved="$(sed -n '/^exclude_globs[[:space:]]*=/,/]/p' "$REPO_ROOT/agent/.cargo/mutants.toml" \
    | grep -oE '"[^"]+"' | tr -d '"')"
  rust_is_carved() {
    local source="$1" glob
    for glob in $rust_carved; do
      case "$glob" in
        */\*\*) [[ "$source" == "${glob%/\*\*}/"* ]] && return 0 ;;
        *) [ "$source" = "$glob" ] && return 0 ;;
      esac
    done
    return 1
  }

  rust_partition_bad=""
  while IFS= read -r source; do
    rel="${source#"$REPO_ROOT/agent/"}"
    rust_is_carved "$rel" && continue
    pkg="$(printf '%s\n' "$rel" | cut -d/ -f2)"
    owners=0
    for shard in "${rust_shards[@]}"; do
      [ "$(mutation_rust_shard_package "$shard")" = "$pkg" ] || continue
      units="$(mutation_rust_shard_units "$shard")"
      [ "$units" = "rest" ] && continue
      for unit in $units; do
        mutation_rust_unit_matches "$unit" "$rel" && owners=$((owners + 1))
      done
    done
    [ "$owners" -eq 0 ] && owners=1
    [ "$owners" -eq 1 ] || rust_partition_bad="$rust_partition_bad [$rel:owners=$owners]"
  done < <(find "$REPO_ROOT/agent/crates" -type f -name '*.rs' -path '*/src/*' | sort)
  if [ -z "$rust_partition_bad" ]; then
    pass "every mutable Rust source is assigned to exactly one shard"
  else
    fail "Rust source partition mismatch:$rust_partition_bad"
  fi

  rust_carved_unit_bad=""
  for shard in "${rust_shards[@]}"; do
    units="$(mutation_rust_shard_units "$shard")"
    [ "$units" = "rest" ] && continue
    for unit in $units; do
      case "$unit" in
        file:*) rust_is_carved "${unit#file:}" && rust_carved_unit_bad="$rust_carved_unit_bad [$shard:$unit]" ;;
        dir:*) rust_is_carved "${unit#dir:}/x.rs" && rust_carved_unit_bad="$rust_carved_unit_bad [$shard:$unit]" ;;
        *) ;;
      esac
    done
  done
  if [ -z "$rust_carved_unit_bad" ]; then
    pass "no Rust shard claims a source cargo-mutants carves out"
  else
    fail "Rust shards claim carved-out sources:$rust_carved_unit_bad"
  fi

  rust_unit_bad=""
  for shard in "${rust_shards[@]}"; do
    units="$(mutation_rust_shard_units "$shard")"
    [ "$units" = "rest" ] && continue
    for unit in $units; do
      case "$unit" in
        dir:*) [ -d "$REPO_ROOT/agent/${unit#dir:}" ] || rust_unit_bad="$rust_unit_bad [$shard:$unit:no-such-dir]" ;;
        file:*) [ -f "$REPO_ROOT/agent/${unit#file:}" ] || rust_unit_bad="$rust_unit_bad [$shard:$unit:no-such-file]" ;;
        *) rust_unit_bad="$rust_unit_bad [$shard:$unit:bad-kind]" ;;
      esac
    done
  done
  if [ -z "$rust_unit_bad" ]; then
    pass "all Rust mutation units use valid dir:/file: paths"
  else
    fail "invalid Rust mutation unit declarations:$rust_unit_bad"
  fi

  rust_args_bad=""
  for shard in "${rust_shards[@]}"; do
    mapfile -t shard_args < <(mutation_rust_shard_args "$shard")
    [ "${shard_args[0]}" = "--package" ] \
      || rust_args_bad="$rust_args_bad [$shard:not-package-scoped]"
    [ "${shard_args[1]}" = "$(mutation_rust_shard_package "$shard")" ] \
      || rust_args_bad="$rust_args_bad [$shard:wrong-package]"
    grep -q -- '--workspace' <<<"$(printf '%s\n' "${shard_args[@]}")" \
      && rust_args_bad="$rust_args_bad [$shard:workspace-wide]"
    if [ "$(mutation_rust_shard_units "$shard")" = "rest" ]; then
      for other in "${rust_shards[@]}"; do
        [ "$other" = "$shard" ] && continue
        [ "$(mutation_rust_shard_package "$other")" = "$(mutation_rust_shard_package "$shard")" ] || continue
        other_units="$(mutation_rust_shard_units "$other")"
        [ "$other_units" = "rest" ] && continue
        for unit in $other_units; do
          grep -qxF "$(mutation_rust_shard_glob "$unit")" <<<"$(printf '%s\n' "${shard_args[@]}")" \
            || rust_args_bad="$rust_args_bad [$shard:missing-exclude:$unit]"
        done
      done
    else
      for unit in $(mutation_rust_shard_units "$shard"); do
        grep -qxF "$(mutation_rust_shard_glob "$unit")" <<<"$(printf '%s\n' "${shard_args[@]}")" \
          || rust_args_bad="$rust_args_bad [$shard:missing-file:$unit]"
      done
    fi
  done
  if [ -z "$rust_args_bad" ]; then
    pass "each Rust shard's cargo-mutants args select exactly its own sources"
  else
    fail "Rust shard args are wrong:$rust_args_bad"
  fi

  if [ "$(mutation_all_shards)" = "$(mutation_rust_shards) $(mutation_go_shards) $(mutation_web_shards)" ]; then
    pass "shard library exposes the exact Rust/Go/Web expected set"
  else
    fail "expected shard set drifted (all='$(mutation_all_shards)')"
  fi

  if [ "$(mutation_web_shards)" = "web-devices web-session web-console" ]; then
    pass "web shard ids name the features they mutate"
  else
    fail "web shard ids drifted (got='$(mutation_web_shards)')"
  fi

  web_unit_bad=""
  web_rest=0
  declare -A web_unit_owner=()
  for shard in $(mutation_web_shards); do
    if ! web_units="$(mutation_web_shard_units "$shard" 2>/dev/null)"; then
      web_unit_bad="$web_unit_bad [$shard:unknown]"
      continue
    fi
    if [ "$web_units" = "rest" ]; then
      web_rest=$((web_rest + 1))
      continue
    fi
    for unit in $web_units; do
      [ -z "${web_unit_owner[$unit]:-}" ] || web_unit_bad="$web_unit_bad [$shard:$unit:also-${web_unit_owner[$unit]}]"
      web_unit_owner[$unit]="$shard"
      case "$unit" in
        dir:*) [ -d "$REPO_ROOT/web/${unit#dir:}" ] || web_unit_bad="$web_unit_bad [$shard:$unit:no-such-dir]" ;;
        file:*) [ -f "$REPO_ROOT/web/${unit#file:}" ] || web_unit_bad="$web_unit_bad [$shard:$unit:no-such-file]" ;;
        *) web_unit_bad="$web_unit_bad [$shard:$unit:bad-kind]" ;;
      esac
    done
  done
  if [ -z "$web_unit_bad" ] && [ "$web_rest" -eq 1 ]; then
    pass "each web unit names a real path owned by one shard, and one shard takes the rest"
  else
    fail "web mutation units are wrong:$web_unit_bad (catch-all shards: $web_rest)"
  fi

  # A shard mutates its own globs, or the config's sources less every other shard's; either way
  # the config's exclusions follow, since a command-line --mutate replaces the config's list.
  web_glob_bad=""
  config_sources="$(jq -r '.mutate[] | select(startswith("!") | not)' "$STRYKER_CONFIG")"
  config_excludes="$(jq -r '.mutate[] | select(startswith("!"))' "$STRYKER_CONFIG")"
  for shard in $(mutation_web_shards); do
    globs="$(mutation_web_shard_mutate "$shard" 2>/dev/null || true)"
    [ -n "$globs" ] || web_glob_bad="$web_glob_bad [$shard:no-globs]"
    grep -q ',' <<<"$globs" && web_glob_bad="$web_glob_bad [$shard:comma-in-glob]"
    while IFS= read -r exclude; do
      grep -qxF -- "$exclude" <<<"$globs" || web_glob_bad="$web_glob_bad [$shard:drops:$exclude]"
    done <<<"$config_excludes"
    if [ "$(mutation_web_shard_units "$shard")" = "rest" ]; then
      while IFS= read -r source; do
        grep -qxF -- "$source" <<<"$globs" || web_glob_bad="$web_glob_bad [$shard:drops:$source]"
      done <<<"$config_sources"
      for other in $(mutation_web_shards); do
        [ "$other" = "$shard" ] && continue
        for unit in $(mutation_web_shard_units "$other"); do
          case "$unit" in
            dir:*) want="!${unit#dir:}/**" ;;
            file:*) want="!${unit#file:}" ;;
          esac
          grep -qxF -- "$want" <<<"$globs" || web_glob_bad="$web_glob_bad [$shard:keeps:$unit]"
        done
      done
    else
      for unit in $(mutation_web_shard_units "$shard"); do
        case "$unit" in
          dir:*) wants=("${unit#dir:}/**/*.ts" "${unit#dir:}/**/*.tsx") ;;
          file:*) wants=("${unit#file:}") ;;
        esac
        for want in "${wants[@]}"; do
          grep -qxF -- "$want" <<<"$globs" || web_glob_bad="$web_glob_bad [$shard:misses:$want]"
        done
      done
    fi
  done
  if [ -z "$web_glob_bad" ]; then
    pass "each web shard's Stryker globs select its own sources and keep the config's exclusions"
  else
    fail "web shard globs are wrong:$web_glob_bad"
  fi

  web_matrix_bad=""
  for shard in $(mutation_web_shards); do
    grep -qE "^[[:space:]]*- \{ language: web, shard: $shard \}" "$WORKFLOW" \
      || web_matrix_bad="$web_matrix_bad [$shard]"
  done
  if [ -z "$web_matrix_bad" ] && ! grep -qE '^[[:space:]]*- \{ language: web \}' "$WORKFLOW"; then
    pass "the matrix runs every web shard and no whole-leg web job"
  else
    fail "the matrix's web entries disagree with the shard library:$web_matrix_bad"
  fi

  stryker_step="$(sed -n '/Run stryker/,/^      - /p' "$WORKFLOW")"
  if grep -q 'mutation_web_shard_mutate' <<<"$stryker_step" \
    && grep -q -- '--mutate' <<<"$stryker_step"; then
    pass "the stryker step mutates the globs the shard library names"
  else
    fail "the stryker step must pass --mutate from mutation_web_shard_mutate"
  fi

  # A mutant whose test queues without end fills the runner, so the cap sits on the tool's process
  # tree; systemd stops the whole scope on a kill unless told to continue.
  as_invoker="setpriv --reuid=\"\$(id -u)\" --regid=\"\$(id -g)\" --init-groups env PATH=\"\$PATH\""
  for capped in 'Run stryker|stryker run --mutate' "Run cargo-mutants (shard|cargo mutants \"\${shard_args[@]}\""; do
    step_name="${capped%%|*}" tool="${capped#*|}"
    tool_step="$(sed -n "/${step_name}/,/^      - /p" "$WORKFLOW")"
    tool_joined="$(sed -e ':a' -e '/\\$/N; s/\\\n[[:space:]]*/ /; ta' <<<"$tool_step")"
    tool_scoped="$(grep -E 'systemd-run --scope' <<<"$tool_joined" || true)"
    ceiling_gb="$(grep -oE 'MemoryMax=[0-9]+G' <<<"$tool_scoped" | grep -oE '[0-9]+' || true)"
    if grep -q 'sudo -n --preserve-env systemd-run --scope' <<<"$tool_scoped" \
      && grep -q -- '-p MemorySwapMax=0' <<<"$tool_scoped" \
      && grep -q -- '-p OOMPolicy=continue' <<<"$tool_scoped" \
      && grep -qF -- "$as_invoker" <<<"$tool_scoped" \
      && grep -qF -- "$tool" <<<"$tool_scoped" \
      && [ -n "$ceiling_gb" ] && [ "$ceiling_gb" -lt 16 ]; then
      pass "'${step_name}' runs its tool under a memory ceiling below the runner's 16 GB, past a kill"
    else
      fail "'${step_name}' must run its tool in a scope with MemoryMax under 16G, no swap, OOMPolicy=continue, as the invoking user"
    fi
  done

  meaningful_go="go-api-runtime go-api-limits go-api-proxytrust go-api-intake go-api-status go-api-metrics-grid go-api-converters go-api-device-page go-api-identity go-api-accounts go-api-console-session go-api-tenancy-admin go-api-tags-limits-push go-api-device-control go-api-device-sessions go-api-device-reads go-api-incidents go-api-rules go-api-rules-rollout go-api-enrollment go-api-updates-purge go-agentapi-connection go-agentapi-sign-in-line go-agentapi-handshake go-agentapi-backfill go-agentapi-edge-telemetry go-agentapi-edge-alerts go-domain-rules go-domain-alerts-room go-domain-alerts-record go-domain-persistence go-amt go-updates-certificates go-protocol-wire go-relay-signaling go-observability go-composition-root"
  if [ "$(mutation_go_shards)" = "$meaningful_go" ]; then
    pass "Go shard ids describe their owned behavior"
  else
    fail "Go shard ids must describe behavior (got='$(mutation_go_shards)')"
  fi

  read -r -a go_shards <<<"$(mutation_go_shards)"
  declare -a all_units=()
  declare -A unit_owner=()
  declare -A shard_regex=()

  unit_bad=""
  for shard in "${go_shards[@]}"; do
    shard_regex[$shard]="$(mutation_go_shard_exclude_regex "$shard")"
    read -r -a shard_units <<<"$(mutation_go_shard_units "$shard")"
    for unit in "${shard_units[@]}"; do
      if [ -n "${unit_owner[$unit]:-}" ]; then
        unit_bad="$unit_bad [$shard:$unit:also-${unit_owner[$unit]}]"
      fi
      unit_owner[$unit]="$shard"
      all_units+=("$unit")
      case "$unit" in
        dir:*)
          [ -d "$REPO_ROOT/server/${unit#dir:}" ] \
            || unit_bad="$unit_bad [$shard:$unit:no-such-dir]"
          ;;
        file:*)
          [ -f "$REPO_ROOT/server/${unit#file:}" ] \
            || unit_bad="$unit_bad [$shard:$unit:no-such-file]"
          ;;
        *) unit_bad="$unit_bad [$shard:$unit:bad-kind]" ;;
      esac
    done
  done
  if [ -z "$unit_bad" ]; then
    pass "all Go mutation units use valid dir:/file: paths"
  else
    fail "invalid Go mutation unit declarations:$unit_bad"
  fi

  partition_bad=""
  mutated_bad=""
  declare -A scan_by_shard=()
  declare -A globals_by_shard=()
  for shard in "${go_shards[@]}"; do
    scan_by_shard[$shard]="$(mutation_go_shard_scan_path "$shard")"
    globals_by_shard[$shard]="$(mutation_go_global_excludes "${scan_by_shard[$shard]}")"
  done

  walk_path() {
    local scan="$1" path="$2"
    case "$scan" in
      ./internal)
        case "$path" in
          internal/*) printf '%s' "${path#internal/}" ;;
          *) return 1 ;;
        esac
        ;;
      *) printf '%s' "$path" ;;
    esac
  }

  while IFS= read -r source; do
    rel="${source#"$REPO_ROOT/server/"}"

    matches=0
    for unit in "${all_units[@]}"; do
      if mutation_go_unit_matches "$unit" "$rel"; then
        matches=$((matches + 1))
      fi
    done

    carved=1
    for shard in "${go_shards[@]}"; do
      seen="$(walk_path "${scan_by_shard[$shard]}" "$rel")" || continue
      grep -qE "${globals_by_shard[$shard]}" <<<"$seen" || carved=0
    done

    if [ "$carved" -eq 0 ] && [ "$matches" -ne 1 ]; then
      partition_bad="$partition_bad [$rel:matches=$matches]"
    fi

    mutators=0
    for shard in "${go_shards[@]}"; do
      seen="$(walk_path "${scan_by_shard[$shard]}" "$rel")" || continue
      grep -qE "${shard_regex[$shard]}" <<<"$seen" && continue
      mutators=$((mutators + 1))
      mutated_by="$shard"
    done

    if [ "$carved" -eq 1 ]; then
      [ "$mutators" -eq 0 ] \
        || mutated_bad="$mutated_bad [$rel:carved-but-mutated-by-${mutated_by:-?}]"
    elif [ "$mutators" -ne 1 ]; then
      mutated_bad="$mutated_bad [$rel:mutated-by=$mutators]"
    fi
  done < <(find "$REPO_ROOT/server" -type f -name '*.go' ! -name '*_test.go' | sort)

  if [ -z "$partition_bad" ]; then
    pass "all non-test server Go sources are assigned once or globally excluded"
  else
    fail "whole-server Go source partition mismatch:$partition_bad"
  fi
  if [ -z "$mutated_bad" ]; then
    pass "every server Go source is mutated by exactly one shard's walk and regex"
  else
    fail "Go shard walk/regex mismatch:$mutated_bad"
  fi

  reach_bad=""
  for shard in "${go_shards[@]}"; do
    for unit in $(mutation_go_shard_units "$shard"); do
      walk_path "${scan_by_shard[$shard]}" "${unit#*:}" >/dev/null \
        || reach_bad="$reach_bad [$shard:$unit:outside-its-own-walk]"
    done
  done
  if [ -z "$reach_bad" ]; then
    pass "every Go shard's walk reaches every unit that shard owns"
  else
    fail "a Go shard is pointed at a path that cannot see its own units:$reach_bad"
  fi

  # Under the narrow walk internal/api and internal/agentapi become api/ and agentapi/, so an
  # unanchored rule for api/ would also drop agentapi/.
  anchor_bad=""
  for shard in "${go_shards[@]}"; do
    while IFS= read -r alternative; do
      [ -n "$alternative" ] || continue
      case "$alternative" in
        '^'*) ;;
        'openapi_gen\.go') ;;
        *) anchor_bad="$anchor_bad [$shard:$alternative]" ;;
      esac
    done <<<"$(tr '|' '\n' <<<"${shard_regex[$shard]}")"
  done
  if [ -z "$anchor_bad" ]; then
    pass "every Go shard exclude alternative is anchored at the path's start"
  else
    fail "unanchored Go shard exclude alternatives:$anchor_bad"
  fi

  # The harness folders hold test code, so no shard owns them and the walk leaves them out.
  # shellcheck source=../lib/harness-dirs.sh
  . "$REPO_ROOT/scripts/lib/harness-dirs.sh"
  harness_bad=""
  for dir in "${HARNESS_GO_DIRS[@]}"; do
    rel="${dir#server/}/any.go"
    for unit in "${all_units[@]}"; do
      if mutation_go_unit_matches "$unit" "$rel"; then
        harness_bad="$harness_bad [$rel:owned by ${unit_owner[$unit]}]"
      fi
    done
    grep -qE "$(mutation_go_global_excludes)" <<<"$rel" || harness_bad="$harness_bad [$rel:walked]"
  done
  if [ -z "$harness_bad" ]; then
    pass "no shard owns a harness folder and the module walk leaves them out"
  else
    fail "harness code is in the mutation walk:$harness_bad"
  fi

  api_bad=""
  while IFS= read -r source; do
    rel="${source#"$REPO_ROOT/server/"}"
    [ "$rel" = "internal/api/openapi_gen.go" ] && continue
    owners=0
    for unit in "${all_units[@]}"; do
      mutation_go_unit_matches "$unit" "$rel" && owners=$((owners + 1))
    done
    [ "$owners" -eq 1 ] || api_bad="$api_bad [$rel:owners=$owners]"
  done < <(find "$REPO_ROOT/server/internal/api" -maxdepth 1 -type f -name '*.go' ! -name '*_test.go' | sort)
  for required in handlers_device_history.go handlers_purge.go; do
    found=0
    for unit in "${all_units[@]}"; do
      mutation_go_unit_matches "$unit" "internal/api/$required" && found=$((found + 1))
    done
    [ "$found" -eq 1 ] || api_bad="$api_bad [$required:owners=$found]"
  done
  if [ -z "$api_bad" ]; then
    pass "every API source, including history and purge, is assigned once"
  else
    fail "API file-unit partition mismatch:$api_bad"
  fi

  agentapi_bad=""
  agentapi_owners=""
  while IFS= read -r source; do
    rel="${source#"$REPO_ROOT/server/"}"
    owners=0
    owner=""
    for unit in "${all_units[@]}"; do
      if mutation_go_unit_matches "$unit" "$rel"; then
        owners=$((owners + 1))
        owner="${unit_owner[$unit]}"
      fi
    done
    case "$owner" in
      go-agentapi-connection | go-agentapi-sign-in-line | go-agentapi-handshake | go-agentapi-backfill | go-agentapi-edge-telemetry | go-agentapi-edge-alerts) : ;;
      *) agentapi_bad="$agentapi_bad [$rel:owner=$owner]" ;;
    esac
    [ "$owners" -eq 1 ] || agentapi_bad="$agentapi_bad [$rel:owners=$owners]"
    agentapi_owners="$agentapi_owners $owner"
  done < <(find "$REPO_ROOT/server/internal/agentapi" -maxdepth 1 -type f -name '*.go' ! -name '*_test.go' | sort)
  for required in go-agentapi-connection go-agentapi-sign-in-line go-agentapi-handshake go-agentapi-backfill go-agentapi-edge-telemetry go-agentapi-edge-alerts; do
    case " $agentapi_owners " in
      *" $required "*) : ;;
      *) agentapi_bad="$agentapi_bad [$required:empty]" ;;
    esac
  done
  if [ -z "$agentapi_bad" ]; then
    pass "agentapi sources are split across six non-empty file-unit shards"
  else
    fail "agentapi file-unit partition mismatch:$agentapi_bad"
  fi

  backfill_unit="file:internal/agentapi/conn_backfill.go"
  handshake_unit="file:internal/agentapi/handshaker.go"
  backfill_owner="${unit_owner[$backfill_unit]:-}"
  handshake_owner="${unit_owner[$handshake_unit]:-}"
  if [ "$backfill_owner" = "go-agentapi-backfill" ] \
    && [ "$handshake_owner" = "go-agentapi-handshake" ] \
    && [ "$backfill_owner" != "$handshake_owner" ]; then
    pass "timeout-heavy agent API backfill and handshake files run in separate shards"
  else
    fail "conn_backfill.go and handshaker.go must be isolated (backfill=$backfill_owner handshake=$handshake_owner)"
  fi

  line_unit="file:internal/agentapi/sign_in_line.go"
  note_unit="file:internal/agentapi/customer_note.go"
  connection_unit="file:internal/agentapi/server_connection.go"
  line_owner="${unit_owner[$line_unit]:-}"
  note_owner="${unit_owner[$note_unit]:-}"
  connection_owner="${unit_owner[$connection_unit]:-}"
  if [ "$line_owner" = "go-agentapi-sign-in-line" ] && [ "$note_owner" = "$line_owner" ] \
    && [ "$connection_owner" = "go-agentapi-connection" ] \
    && [ "$(mutation_go_shard_blocking_mutants go-agentapi-sign-in-line)" = 3 ]; then
    pass "the sign-in line's three blocking mutants run beside the customer note, apart from the connection's two"
  else
    fail "sign_in_line.go and customer_note.go must share a shard declaring 3 blocking mutants (line=$line_owner note=$note_owner connection=$connection_owner)"
  fi

  # The leash is the coverage run's elapsed time times the timeout coefficient, which bounds what
  # a non-terminating mutant costs a shard: the VAPID padding loop and the MPS accept loop.
  baseline_coef="$(sed -nE 's/^[[:space:]]*timeout-coefficient:[[:space:]]*([0-9]+).*/\1/p' "$REPO_ROOT/server/.gremlins.yaml")"
  leash="$(mutation_go_leash_ceiling_seconds)"
  if [ -n "$baseline_coef" ] \
    && [ "$leash" = "$((baseline_coef * $(mutation_go_coverage_elapsed_ceiling_seconds)))" ]; then
    pass "the leash ceiling is the baseline coefficient times the coverage ceiling"
  else
    fail "leash ceiling must derive from server/.gremlins.yaml (coef='$baseline_coef' leash='$leash')"
  fi

  cap_s=$((90 * 60))
  spent=$((cap_s - $(mutation_go_setup_ceiling_seconds) - $(mutation_go_coverage_elapsed_ceiling_seconds) - $(mutation_go_shard_budget_minutes) * 60))
  if [ "$leash" -le "$spent" ]; then
    pass "a non-terminating mutant fits inside the job's remaining headroom"
  else
    fail "leash ceiling ${leash}s exceeds the ${spent}s a fully-spent shard has left"
  fi

  if [ "$leash" -ge $((290 * 2)) ]; then
    pass "the leash leaves a finishing mutant at least twice its measured worst case"
  else
    fail "leash ceiling ${leash}s is too tight for the ~290s slowest finishing mutant"
  fi

  coef_bad=""
  for shard in "${go_shards[@]}"; do
    got="$(mutation_go_shard_timeout_coefficient "$shard")"
    [ -z "$got" ] && continue
    [[ "$got" =~ ^[0-9]+$ ]] && [ "$got" -lt "$baseline_coef" ] && [ "$got" -ge 2 ] \
      || coef_bad="$coef_bad [$shard=$got]"
  done
  if [ -z "$coef_bad" ]; then
    pass "no Go shard overrides the coefficient upward"
  else
    fail "a scoped coefficient must be numeric, >=2 and <baseline($baseline_coef):$coef_bad"
  fi

  if grep -q 'mutation_go_shard_timeout_coefficient' "$WORKFLOW" \
    && grep -q -- '--timeout-coefficient' "$WORKFLOW"; then
    pass "workflow derives --timeout-coefficient from the shard library"
  else
    fail "workflow must derive --timeout-coefficient from mutation_go_shard_timeout_coefficient"
  fi
  if grep -q 'mutation_go_shard_timeout_coefficient' "$REPO_ROOT/Makefile" \
    && grep -q -- '--timeout-coefficient' "$REPO_ROOT/Makefile"; then
    pass "make mutate-go derives --timeout-coefficient from the shard library"
  else
    fail "Makefile mutate-go must derive --timeout-coefficient from the shard library"
  fi

  for caller in "$WORKFLOW" "$REPO_ROOT/Makefile"; do
    name="$(basename "$caller")"
    if grep -q 'mutation_go_shard_scan_path' "$caller" \
      && ! grep -qE 'gremlins unleash (\.|\./internal)[[:space:]]' "$caller"; then
      pass "$name walks the path the shard library names"
    else
      fail "$name must take gremlins' path from mutation_go_shard_scan_path, not spell one out"
    fi
  done

  # The pre-flight output is teed into the step summary, so the step sets pipefail to fail on an
  # OVER shard.
  budget_step="$(sed -n '/Project every shard against the job cap/,/^$/p' "$WORKFLOW")"
  if grep -q 'mutation-shard-budget.sh' <<<"$budget_step" \
    && grep -q 'set -o pipefail' <<<"$budget_step"; then
    pass "the shard-budget step fails when the projection is refused"
  else
    fail "the shard-budget step must set pipefail around mutation-shard-budget.sh"
  fi

  for tool_step in \
    'Run cargo-mutants (shard' \
    'Run gremlins (shard' \
    'Run stryker'; do
    step="$(sed -n "/${tool_step}/,/^      - /p" "$WORKFLOW")"
    if grep -q 'assert-mutation-report.sh' <<<"$step"; then
      pass "the ${tool_step%% (shard*} step reads its own report back"
    else
      fail "the ${tool_step%% (shard*} step must read its report back, not leave it to the upload"
    fi
  done

  budget_job="$(sed -n '/^  shard-budget:/,/^  mutation:/p' "$WORKFLOW")"
  if grep -q 'POSTGRES_TEST_URL' <<<"$budget_job" \
    && grep -q 'gremlins' <<<"$budget_job"; then
    pass "the shard-budget job counts Go mutants against a real Postgres"
  else
    fail "the shard-budget job must install gremlins and give it POSTGRES_TEST_URL"
  fi

  globals="$(mutation_go_global_excludes)"
  sync_bad=""
  while IFS= read -r pat; do
    pat="${pat//\\\\/\\}"
    case "$globals" in
      *"$pat"*) : ;;
      *) sync_bad="$sync_bad [$pat]" ;;
    esac
  done < <(sed -nE 's/^[[:space:]]*-[[:space:]]*"([^"]+)".*/\1/p' "$REPO_ROOT/server/.gremlins.yaml")
  if [ -z "$sync_bad" ]; then
    pass "global excludes mirror server/.gremlins.yaml exclude-files"
  else
    fail "global excludes out of sync with .gremlins.yaml:$sync_bad"
  fi
else
  fail "scripts/lib/mutation-shards.sh must exist (single source of shard split)"
fi

if grep -q 'mutation-merge-web\.sh' "$WORKFLOW" \
  && ! grep -q 'artifacts/mutation-web/' "$WORKFLOW"; then
  pass "publish merges the web shards via mutation-merge-web.sh"
else
  fail "publish must merge the web shards via mutation-merge-web.sh"
fi

if grep -q 'mutation-merge-rust\.sh' "$WORKFLOW"; then
  pass "publish merges the rust shards via mutation-merge-rust.sh"
else
  fail "publish must merge rust shards via mutation-merge-rust.sh"
fi

# line_of prints the first line number matching a pattern, or nothing. It avoids `grep | head`,
# which under pipefail ends the script on no match (.claude/rules/assertion-determinism.md).
line_of() {
  local matches
  matches="$(grep -nE "$1" "$WORKFLOW" || true)"
  [ -n "$matches" ] || return 0
  cut -d: -f1 <<<"${matches%%$'\n'*}"
}
oci_line="$(line_of 'uses:[[:space:]]*\./\.github/actions/oci-kube-setup')"
fetch_line="$(line_of 'mutation-baseline-fetch\.sh')"
summ_line="$(line_of 'mutation-summarize\.sh')"

if [ -n "$fetch_line" ] && [ -n "$summ_line" ] && [ "$fetch_line" -lt "$summ_line" ]; then
  pass "workflow restores the VM baseline before Summarize"
else
  fail "workflow must run mutation-baseline-fetch.sh before mutation-summarize.sh (fetch=$fetch_line summ=$summ_line)"
fi

if [ -n "$oci_line" ] && [ -n "$fetch_line" ] && [ "$oci_line" -lt "$fetch_line" ]; then
  pass "OCI + kube setup precedes the baseline restore (fetch needs kubectl)"
else
  fail "oci-kube-setup must precede the baseline restore (oci=$oci_line fetch=$fetch_line)"
fi

if [ "$(grep -cE 'uses:[[:space:]]*\./\.github/actions/oci-kube-setup' "$WORKFLOW")" = "1" ]; then
  pass "OCI + kube setup is moved, not duplicated"
else
  fail "workflow must contain exactly one oci-kube-setup step (moved ahead of Restore, not duplicated)"
fi

if grep -qE 'VM_RUN_STARTED_AT:[[:space:]]*\$\{\{[[:space:]]*needs\.shard-budget\.outputs\.started_at' "$WORKFLOW" \
  && ! grep -qF 'VM_EXCLUDE_COMMIT' "$WORKFLOW"; then
  pass "baseline restore reads the previous night by date (VM_RUN_STARTED_AT from the first job)"
else
  fail "the publish job must hand the reader VM_RUN_STARTED_AT from shard-budget, and exclude nothing by commit"
fi

status_build_line="$(line_of 'mutation-status-build\.sh')"
status_upload_line="$(line_of 'name:[[:space:]]*Upload mutation run status')"
status_push_line="$(line_of 'mutation-status-vm-push\.sh')"
incomplete_line="$(line_of 'name:[[:space:]]*Fail a mutation run with no complete leg')"

# The step's following lines go into variables so `grep -q` cannot lose a match to a failed pipe.
upload_next5="$(grep -A5 -E 'name:[[:space:]]*Upload mutation run status' "$WORKFLOW" || true)"
upload_next8="$(grep -A8 -E 'name:[[:space:]]*Upload mutation run status' "$WORKFLOW" || true)"

if [ -n "$status_build_line" ] && [ -n "$status_upload_line" ] \
  && [ "$status_build_line" -lt "$status_upload_line" ] \
  && grep -qE 'if:[[:space:]]*always\(\)' <<<"$upload_next5" \
  && grep -qE 'name:[[:space:]]*mutation-run-status' <<<"$upload_next8"; then
  pass "workflow builds then always uploads mutation-run-status"
else
  fail "workflow must build status before an if:always mutation-run-status upload"
fi

if [ -n "$oci_line" ] && [ -n "$status_push_line" ] \
  && [ "$oci_line" -lt "$status_push_line" ] && [ "$status_push_line" -lt "$summ_line" ]; then
  pass "workflow pushes completion metrics after OCI setup and before Summarize"
else
  fail "status VM push order is wrong (oci=$oci_line push=$status_push_line summarize=$summ_line)"
fi

incomplete_step="$(sed -n "/name:[[:space:]]*Fail a mutation run with no complete leg/,+5p" "$WORKFLOW")"
if [ -n "$incomplete_line" ] && [ -n "$summ_line" ] && [ "$incomplete_line" -lt "$summ_line" ] \
  && grep -q "steps.status.outputs.complete-legs == ''" <<<"$incomplete_step"; then
  pass "workflow fails a run with no complete leg before canonical summarization"
else
  fail "workflow needs an explicit failure when no leg completed"
fi

canonical_guards=0
for step_name in 'Upload canonical row as artifact' 'Push to VictoriaMetrics'; do
  step="$(sed -n "/name:[[:space:]]*$step_name/,+4p" "$WORKFLOW")"
  if grep -q "steps.status.outputs.complete-legs != ''" <<<"$step"; then
    canonical_guards=$((canonical_guards + 1))
  fi
done
if [ "$canonical_guards" -eq 2 ]; then
  pass "canonical artifact and VM score push publish whatever legs completed"
else
  fail "canonical upload/push must be gated on the complete legs, not the whole set (found=$canonical_guards)"
fi

summarize_step="$(sed -n "/name:[[:space:]]*Summarize + regression check/,+8p" "$WORKFLOW")"
if grep -qE 'MUTATION_LANGUAGES: .*steps\.status\.outputs\.complete-legs' <<<"$summarize_step"; then
  pass "the summarizer is handed the legs that completed"
else
  fail "the summarize step must hand mutation-summarize.sh the complete legs"
fi

gate_step="$(sed -n "/name:[[:space:]]*Fail workflow red on regression/,/^  [a-z-]*:$/p" "$WORKFLOW")"
if grep -q 'needs.publish.outputs.complete' <<<"$gate_step" \
  && grep -q 'needs.publish.outputs.regression' <<<"$gate_step"; then
  pass "the gate still fails a night any leg missed, and a night any leg regressed"
else
  fail "the gate must fail on an incomplete run as well as on a regression"
fi

echo
echo "Summary: $PASS passed, $FAIL failed"
if [ "$FAIL" -gt 0 ]; then
  printf '  - %s\n' "${FAILURES[@]}" >&2
  exit 1
fi
exit 0
