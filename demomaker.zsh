# demomaker.zsh — Zsh wrapper & aliases for Szmelc-INC/DemoMaker
# Source from ~/.zshrc or ~/.config/msh/user/functions/demomaker.zsh

_DEMOMAKER_BIN="${DEMOMAKER_BIN:-${0:A:h}/demomaker}"

demomaker() {
  local bin="$_DEMOMAKER_BIN"
  if [[ ! -x "$bin" ]]; then
    bin="$(command -v demomaker 2>/dev/null)"
  fi
  if [[ -z "$bin" || ! -x "$bin" ]]; then
    print -u2 "demomaker: binary not found (run 'make install' in DemoMaker)"
    return 1
  fi
  "$bin" "$@"
}

alias autodemo='demomaker'
alias pokaz='demomaker quick'
alias demo-rec='demomaker record'
alias demo-suite='demomaker suite'
alias demo-shot='demomaker shot'
alias demo-list='demomaker list'
alias demo-check='demomaker check'
alias demo-gallery='demomaker gallery'

# Pipe any command straight into a pretty PNG screenshot:
#   szmelc list | demo-pretty list.png --title "szmelc list"
demo-pretty() {
  local out="${1:-shot.png}"
  shift 2>/dev/null || true
  demomaker shot -o "$out" --trim "$@"
}
