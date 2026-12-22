#compdef zaslon
# zsh completion for zaslon. The candidates come from `zaslon __complete`, so
# this script does not change when a command or a flag is added.

_zaslon() {
  local -a lines cands
  local line name desc dir=0
  lines=("${(@f)$("${words[1]}" __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
  if [[ ${lines[-1]} == :<-> ]]; then
    dir=${lines[-1]#:}
    lines=("${(@)lines[1,-2]}")
  fi
  for line in "${lines[@]}"; do
    [[ -n $line ]] || continue
    name=${line%%$'\t'*}
    desc=
    [[ $line == *$'\t'* ]] && desc=${line#*$'\t'}
    if [[ -n $desc ]]; then
      cands+=("${name//:/\\:}:${desc}")
    else
      cands+=("${name//:/\\:}")
    fi
  done
  (( ${#cands} )) && _describe -t zaslon-candidates 'zaslon' cands
  case $dir in
    1) _files ;;
    2) _files -/ ;;
  esac
  return 0
}

if [[ ${funcstack[1]} == _zaslon ]]; then
  _zaslon "$@"
elif (( $+functions[compdef] )); then
  compdef _zaslon zaslon
fi
