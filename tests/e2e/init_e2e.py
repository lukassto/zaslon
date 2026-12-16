"""End to end checks of init, doctor and uninstall. Runs inside the container.

Every scenario gets a clean HOME. The confirmation prompt needs a terminal, so
zaslon runs on a pty and the script types the answer like a person would.
"""
import json
import os
import pty
import subprocess
import sys
import tempfile

BIN = "/opt/zaslon"
# The two prompts: "[y/N]" of init, "Type y to continue:" of every command that
# weakens protection (config set, uninstall, trust).
PROMPT_ENDINGS = (b"[y/N]", b"continue:")
FAILS = []


def check(name, cond, detail=""):
    print(("ok   " if cond else "FAIL ") + name + ("" if cond else "  " + detail))
    if not cond:
        FAILS.append(name)


def fresh_home(initial=None):
    home = tempfile.mkdtemp(prefix="home")
    cfg = os.path.join(home, ".claude")
    os.makedirs(cfg)
    path = os.path.join(cfg, "settings.json")
    if initial is not None:
        with open(path, "w") as f:
            json.dump(initial, f)
    env = {"HOME": home, "PATH": "/fakebin:" + os.environ["PATH"], "TERM": "dumb"}
    return env, path


def run_pty(args, env, answer=None):
    """Runs zaslon on a pty, types answer after the prompt, returns (code, output)."""
    pid, fd = pty.fork()
    if pid == 0:
        os.execve(BIN, [BIN] + args, env)
    out = b""
    sent = answer is None
    while True:
        try:
            data = os.read(fd, 4096)
        except OSError:
            break
        if not data:
            break
        out += data
        if not sent and out.rstrip().endswith(PROMPT_ENDINGS):
            os.write(fd, answer.encode() + b"\n")
            sent = True
    _, status = os.waitpid(pid, 0)
    return os.waitstatus_to_exitcode(status), out.decode(errors="replace")


def run(args, env):
    p = subprocess.run([BIN] + args, env=env, capture_output=True, text=True, timeout=60)
    return p.returncode, p.stdout + p.stderr


def run_hook(event, payload, env):
    """Feeds one hook input to the real binary and returns (code, stdout, stderr)."""
    p = subprocess.run([BIN, "hook", event], env=env, input=json.dumps(payload), capture_output=True, text=True, timeout=60)
    return p.returncode, p.stdout, p.stderr


def files_under(root):
    for base, _, names in os.walk(root):
        for n in names:
            yield os.path.join(base, n)


def hooks_of(path):
    with open(path) as f:
        data = json.load(f)
    found = []
    for event, groups in data.get("hooks", {}).items():
        for g in groups:
            for h in g.get("hooks", []):
                if "zaslon" in h.get("command", ""):
                    found.append((event, h))
    return data, found


def main():
    # init --scope user: diff, confirmation y, hooks written with onFailure block.
    env, path = fresh_home({"theme": "dark"})
    code, out = run_pty(["init", "--scope", "user"], env, "y")
    check("init user exits 0", code == 0, out)
    check("init shows a diff", "+" in out and "settings.json" in out, out)
    data, found = hooks_of(path)
    events = {e for e, _ in found}
    check("init registers pre, post and prompt hooks", {"PreToolUse", "PostToolUse", "UserPromptSubmit"} <= events, str(events))
    check("tool hooks carry onFailure block", found and all(h.get("onFailure") == "block" for e, h in found if e != "UserPromptSubmit"), str(found))
    check("prompt hook never blocks", all("onFailure" not in h for e, h in found if e == "UserPromptSubmit"), str(found))
    check("init keeps foreign settings", data.get("theme") == "dark")
    after_init = open(path).read()

    # doctor passes, including the host self test.
    code, out = run(["doctor"], env)
    # The container runs as root, which doctor reports as the one warning (exit 1).
    check("doctor reports no failure", code in (0, 1) and ", 0 failures" in out, out)
    check("doctor ran the host self test", "[ ok ] The registered hook answers a self test" in out, out)

    # init is idempotent.
    code, out = run_pty(["init", "--scope", "user"], env, "y")
    check("second init exits 0", code == 0, out)
    check("second init leaves the file unchanged", open(path).read() == after_init)
    _, found2 = hooks_of(path)
    check("second init adds no duplicate hooks", len(found2) == len(found), str(len(found2)))

    # uninstall restores the original file content.
    code, out = run_pty(["uninstall", "--scope", "user"], env, "y")
    check("uninstall exits 0", code == 0, out)
    data, found3 = hooks_of(path)
    check("uninstall removes every zaslon hook", not found3, str(found3))
    check("uninstall restores the original content", {k: v for k, v in data.items() if k != "hooks"} == {"theme": "dark"} and not data.get("hooks"), str(data))

    # init refused on n.
    env, path = fresh_home({"theme": "dark"})
    before = open(path).read()
    code, out = run_pty(["init", "--scope", "user"], env, "n")
    check("init with n exits non-zero", code != 0, out)
    check("init with n leaves the file untouched", open(path).read() == before)

    # managed dry-run prints the target path and writes nothing.
    env, _ = fresh_home()
    code, out = run(["init", "--scope", "managed", "--dry-run"], env)
    check("managed dry-run exits 0", code == 0, out)
    check("managed dry-run prints the target", "managed-settings.d/50-zaslon.json" in out, out)
    check("managed dry-run writes nothing", not os.path.exists("/etc/claude-code/managed-settings.d/50-zaslon.json"))

    # config set asks on /dev/tty: n changes nothing, y writes config.yml.
    env, _ = fresh_home()
    cfg_file = os.path.join(env["HOME"], ".config", "zaslon", "config.yml")
    code, out = run_pty(["config", "set", "mode", "monitor"], env, "n")
    check("config set with n exits non-zero", code != 0, out)
    check("config set with n changes nothing", not os.path.exists(cfg_file))
    code, out = run_pty(["config", "set", "mode", "monitor"], env, "y")
    check("config set with y exits 0", code == 0, out)
    check("config set with y writes the value", os.path.exists(cfg_file) and "monitor" in open(cfg_file).read())

    # uninstall asks on /dev/tty too: n keeps the hooks, y removes them.
    env, path = fresh_home({"theme": "dark"})
    run_pty(["init", "--scope", "user"], env, "y")
    installed = open(path).read()
    code, out = run_pty(["uninstall", "--scope", "user"], env, "n")
    check("uninstall with n exits non-zero", code != 0, out)
    check("uninstall with n keeps the hooks", open(path).read() == installed)
    code, out = run_pty(["uninstall", "--scope", "user"], env, "y")
    check("uninstall with y exits 0", code == 0, out)
    check("uninstall with y removes the hooks", not hooks_of(path)[1])

    # test --rules over a temporary pack directory: a failing example exits 1,
    # a passing pack exits 0.
    env, _ = fresh_home()
    packs = tempfile.mkdtemp(prefix="packs")
    good = """version: 1
rules:
  - id: user.deploy-prod
    verdict: ask
    commands: [deployctl]
    words: [prod]
    reason: "{cmd} would deploy to production."
    examples:
      match: ["deployctl prod"]
      not_match: ["deployctl staging"]
"""
    with open(os.path.join(packs, "good.yml"), "w") as f:
        f.write(good)
    code, out = run(["test", "--rules", packs], env)
    check("test --rules passes a correct pack", code == 0 and "PASS user.deploy-prod" in out, out)
    with open(os.path.join(packs, "bad.yml"), "w") as f:
        f.write(good.replace("user.deploy-prod", "user.deploy-bad").replace('"deployctl staging"', '"deployctl prod"'))
    code, out = run(["test", "--rules", packs], env)
    check("test --rules fails on a wrong example", code == 1 and "FAIL user.deploy-bad" in out, out)

    # remote notifications: off without notify.yml, a local command channel is tested without any network
    # (the container has none), the JSON form names the result, and an agent session cannot test.
    env, _ = fresh_home()
    code, out = run(["notify", "status"], env)
    check("notify status without notify.yml says it is off", code == 0 and "remote notifications are off" in out, out)
    conf = os.path.join(env["HOME"], ".config", "zaslon")
    os.makedirs(conf, exist_ok=True)
    with open(os.path.join(conf, "notify.yml"), "w") as f:
        f.write("version: 1\nchannels:\n  local:\n    type: command\n    enabled: true\n    command: /bin/true\n"
                "    digest: {enabled: true, weekday: sun, hour: 18}\n"
                "  off:\n    type: command\n    enabled: false\n    command: /bin/true\nroutes:\n  ask_waiting: {to: [local], min_wait: 1m}\n")
    code, out = run(["notify", "test", "local", "--format", "json"], env)
    check("notify test --format json reports the channel as accepted", code == 0 and '"ok":true' in out and '"channel":"local"' in out, out)
    code, out = run(["notify", "test", "off"], env)
    check("notify test refuses a channel that is off", code == 1 and "disabled" in out, out)
    code, out = run(["notify", "status"], env)
    check("notify status lists the channels", code == 0 and "local (command)" in out and "off (command)" in out, out)
    agent = dict(env, CLAUDECODE="1")
    code, out = run(["notify", "test", "local"], agent)
    check("notify test is refused inside an agent session", code != 0 and "agent" in out.lower(), out)

    # weekly digest: the preview prints counts only and needs no log, the channel with the digest on says so
    # in the status, and the digest goes through the same test path as the test message.
    code, out = run(["notify", "digest", "--preview"], env)
    check("notify digest --preview prints the digest without a log", code == 0 and "Zaslon: weekly digest" in out
          and "Last 7 days: 0 allowed, 0 asked, 0 denied" in out and "Top rules that asked or denied: none" in out, out)
    code, out = run(["notify", "digest"], env)
    check("notify digest without --preview is a usage error", code == 2, out)
    code, out = run(["notify", "status"], env)
    check("notify status names the digest of a channel", code == 0 and "weekly_digest" in out, out)
    code, out = run(["notify", "test", "local", "--digest", "--format", "json"], env)
    check("notify test --digest reports the channel as accepted", code == 0 and '"ok":true' in out, out)
    code, out = run(["notify", "test", "local", "--digest"], agent)
    check("notify test --digest is refused inside an agent session", code != 0 and "agent" in out.lower(), out)

    # A broken config: a pre call still asks, and tool output is still redacted
    # with the built-in defaults, in the reply and in the audit log.
    env, _ = fresh_home()
    cfg_dir = os.path.join(env["HOME"], ".config", "zaslon")
    os.makedirs(cfg_dir)
    with open(os.path.join(cfg_dir, "config.yml"), "w") as f:
        f.write("bogus: 1\n")
    # Built at run time so the script holds no token-shaped literal.
    secret = "AKIA" + "QWERTYUIOP" + "ASDFGH"
    base = {"session_id": "e2e", "tool_name": "Bash", "tool_input": {"command": "env"}}
    code, out, err = run_hook("pre", dict(base, hook_event_name="PreToolUse"), env)
    check("pre with a broken config asks", code == 0 and '"permissionDecision":"ask"' in out.replace(" ", ""), out + err)
    post = dict(base, hook_event_name="PostToolUse", tool_response={"stdout": "k=" + secret, "stderr": "", "interrupted": False, "isImage": False})
    code, out, err = run_hook("post", post, env)
    check("post with a broken config exits 0", code == 0, out + err)
    check("post with a broken config redacts the output", "updatedToolOutput" in out and "[REDACTED:" in out and secret not in out, out)
    check("post with a broken config still reports the config", "bogus" in err and secret not in err, err)
    logs = [f for f in files_under(env["HOME"]) if f.endswith("audit.jsonl")]
    check("post with a broken config writes an audit entry", bool(logs), str(logs))
    leaked = [f for f in files_under(env["HOME"]) if not f.endswith("config.yml") and secret in open(f, errors="replace").read()]
    check("no file under HOME holds the secret", not leaked, str(leaked))

    # refused inside an agent session.
    env, path = fresh_home({"theme": "dark"})
    before = open(path).read()
    env["CLAUDECODE"] = "1"
    code, out = run(["init", "--scope", "user", "--yes"], env)
    check("init refused with CLAUDECODE set", code != 0 and "agent" in out.lower(), out)
    check("refused init leaves the file untouched", open(path).read() == before)

    print("FAILED: " + ", ".join(FAILS) if FAILS else "all scenarios passed")
    return 1 if FAILS else 0


if __name__ == "__main__":
    sys.exit(main())
