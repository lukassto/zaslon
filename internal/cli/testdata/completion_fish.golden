# fish completion for zaslon. The candidates come from `zaslon __complete`, so
# this script does not change when a command or a flag is added.

function __zaslon_complete
    set -l tokens (commandline -opc)
    set -l cur (commandline -ct)
    set -l out (command $tokens[1] __complete $tokens[2..-1] "$cur" 2>/dev/null)
    set -l n (count $out)
    test $n -gt 0; or return
    if string match -qr '^:[0-9]+$' -- $out[$n]
        set -l dir (string sub -s 2 -- $out[$n])
        if test $n -gt 1
            printf '%s\n' $out[1..(math $n - 1)]
        end
        switch $dir
            case 1
                __fish_complete_path "$cur"
            case 2
                __fish_complete_directories "$cur"
        end
    else
        printf '%s\n' $out
    end
end

complete -c zaslon -f -a '(__zaslon_complete)'
