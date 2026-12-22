# bash completion for zaslon. The candidates come from `zaslon __complete`, so
# this script does not change when a command or a flag is added.

_zaslon() {
  local line cur name dir=0 prefix=
  local -a words
  line=${COMP_LINE:0:COMP_POINT}
  IFS=' ' read -r -a words <<< "$line"
  [[ $line == *[[:space:]] ]] && words[${#words[@]}]=""
  cur=${words[${#words[@]}-1]}
  COMPREPLY=()
  # Readline treats "=" as a word break, so it wants the part after it.
  [[ $cur == --*=* ]] && prefix=${cur%%=*}=
  while IFS= read -r line; do
    if [[ $line == :[0-9]* ]]; then
      dir=${line#:}
      continue
    fi
    [[ -n $line ]] || continue
    name=${line%%$'\t'*}
    COMPREPLY[${#COMPREPLY[@]}]=${name#"$prefix"}
  done < <("${words[0]}" __complete "${words[@]:1}" 2>/dev/null)
  case $dir in
    1) while IFS= read -r line; do COMPREPLY[${#COMPREPLY[@]}]=$line; done < <(compgen -f -- "$cur") ;;
    2) while IFS= read -r line; do COMPREPLY[${#COMPREPLY[@]}]=$line; done < <(compgen -d -- "$cur") ;;
  esac
  (( dir )) && compopt -o filenames 2>/dev/null
  return 0
}

complete -F _zaslon zaslon
