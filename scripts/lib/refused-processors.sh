#!/usr/bin/env bash
# The processors a speed job never measures on, one a line, each matched as part of the model
# lscpu names. Sourced by scripts/runner-processor.sh.

# refused_processors names the processors no speed job measures on.
refused_processors() {
  echo "AMD EPYC 7763"
}

# speed_spec_refused_processors names the processors the browser speed specs refuse: the agent's
# Direct download spends more of a core there and falls under the line's floor.
speed_spec_refused_processors() {
  refused_processors
  echo "AMD EPYC 9V74"
  echo "PLATINUM 8573C"
}
