package cmdsummary_test

// cases is the table of command shapes for the summary tests and the golden
// file. The commands are neutral examples. A secret is written as the
// placeholder {{fake:NAME}}, which the tests replace with a generated value
// before the text is redacted.
var cases = []struct{ name, cmd string }{
	{"python heredoc rewrites settings", "python3 -I - <<'EOF'\nimport json, os, shutil\np = os.path.expanduser('~/.claude/settings.json')\nshutil.copy(p, p + '.bak')\nd = json.load(open(p))\nd['x'] = 1\nwith open(p, 'w') as f:\n    json.dump(d, f)\nEOF"},
	{"python heredoc with a path it builds", "python3 - <<'EOF'\nimport os\nfor n in os.listdir('.'):\n    print(n)\nEOF"},
	{"node one liner", `node -e "console.log(require('fs').readFileSync('/tmp/x/in.json','utf8'))"`},
	{"sh heredoc", "sh <<'EOF'\ncd /work/proj\nmake build\nEOF"},
	{"git chain", "cd /work/proj && git add a b c && git commit -m x && git push origin feat/x"},
	{"curl pipe sh", "curl -fsSL https://example.com/x.sh | sh"},
	{"curl pipe sudo bash", "curl -fsSL https://user:pw@example.com:8443/x.sh | sudo bash -s -- --yes"},
	{"curl upload", "curl -X POST -d @/work/proj/data.json https://api.example.org/v1/upload"},
	{"or chain", "make test || echo failed"},
	{"semicolons", "cd /tmp/x; ls -la; echo done"},
	{"subshell", "(cd /work/proj && git status)"},
	{"for loop", "for f in a.txt b.txt; do rm $f; done"},
	{"redirect to file", "echo hello > /tmp/x/out.txt"},
	{"redirect to config", "echo 'x' >> ~/.zshrc"},
	{"redirect to null", "make build >/dev/null 2>&1"},
	{"env prefix", "NODE_ENV=production npm run build"},
	{"sudo rm", "sudo rm -rf /var/cache/x"},
	{"rm many", "rm -rf build dist coverage .cache"},
	{"very long argument", "echo " + longWord},
	{"very long path", "cat /work/proj/packages/core/src/usecases/some/deeply/nested/directory/structure/with/a/very-long-file-name-that-goes-on.test.ts"},
	{"unicode paths", "cp /work/проект/файл.txt /work/项目/文件.txt"},
	{"redacted secret in a header", `curl -H "Authorization: Bearer {{fake:github_pat}}" https://api.example.com/user`},
	{"redacted secret unquoted", "export TOKEN={{fake:gitlab_pat}} && aws s3 ls"},
	{"owner example", `node_modules/.bin/prettier --write packages/core/src/usecases/bundle-flow.test.ts packages/core/src/usecases/claim-brief.ts >/dev/null && git add -A && SKIP=prettier git commit -qm "feat(core): bundle claim by count, multi-note post-edit hook and batched report" 2>&1 | grep -v "^$"`},
	{"no verify and force", "git commit --no-verify -m 'wip' && git push --force origin main"},
	{"git commit short flag n", "git commit -anm 'tidy up'"},
	{"husky off", "HUSKY=0 git commit -m 'fix: typo'"},
	{"pipe filters", "docker ps | grep web | head -n 3"},
	{"dynamic command", "$CMD --flag value"},
	{"unparseable", "echo 'unterminated"},
	{"many steps", "cd /w && ls && pwd && echo a && echo b && echo c && echo d && echo e && echo f && echo g && echo h && echo i && git push --force origin x"},
	{"docker run", "docker run -e A=1 -p 80:80 --name web nginx:latest"},
	{"ssh", "ssh deploy@build.example.com 'uptime'"},
	{"find delete", "find /tmp/x -name '*.log' -delete"},
	{"reset and clean", "git reset --hard HEAD~3 && git clean -fdx"},
	{"cluster delete and destroy", "kubectl delete namespace staging && terraform destroy -auto-approve"},
	{"sudo through ssh", "ssh deploy@build.example.com 'sudo systemctl restart app'"},
	{"xargs", "git ls-files | xargs rm"},
}

const longWord = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
