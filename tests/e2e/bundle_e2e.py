"""End to end check of the verified audit bundle with the real binary. Runs inside the container.

Real hook calls fill the audit log, a signed anchor covers them, `audit export --out` writes a
bundle and `audit verify-export` checks it offline. Then one byte of the file changes and the
check has to fail.
"""
import json
import os
import pty
import subprocess
import sys
import tempfile

BIN = "/opt/zaslon"
FAILS = []


def check(name, cond, detail=""):
    print(("ok   " if cond else "FAIL ") + name + ("" if cond else "  " + str(detail)[:600]))
    if not cond:
        FAILS.append(name)


def run(args, env, stdin=None):
    p = subprocess.run([BIN] + args, env=env, input=stdin, capture_output=True, text=True, timeout=60)
    return p.returncode, p.stdout, p.stderr


def run_pty(args, env, answer="y"):
    """Runs zaslon on a pty and types the answer to its confirmation prompt."""
    pid, fd = pty.fork()
    if pid == 0:
        os.execve(BIN, [BIN] + args, env)
    out = b""
    sent = False
    while True:
        try:
            data = os.read(fd, 4096)
        except OSError:
            break
        if not data:
            break
        out += data
        if not sent and out.rstrip().endswith(b"continue:"):
            os.write(fd, answer.encode() + b"\n")
            sent = True
    _, status = os.waitpid(pid, 0)
    return os.waitstatus_to_exitcode(status), out.decode(errors="replace")


def hook(env, project, session, command):
    doc = {"hook_event_name": "PreToolUse", "session_id": session, "cwd": project,
           "tool_name": "Bash", "tool_input": {"command": command}}
    p = subprocess.run([BIN, "hook", "pre"], input=json.dumps(doc), env=env, cwd=project, capture_output=True, text=True, timeout=30)
    return p.returncode


def main():
    home = tempfile.mkdtemp(prefix="home")
    project = os.path.join(home, "proj")
    os.makedirs(project)
    env = {"HOME": home, "PATH": os.environ["PATH"], "TERM": "dumb", "NO_COLOR": "1"}
    secret = "ghp_" + "Zx9" * 12
    for i, command in enumerate(["ls", "git status", "rm -rf /", "echo " + secret, "ls -la", "git log"]):
        hook(env, project, "sess%d" % (i % 2), command)
    work = os.path.join(home, "out")
    os.makedirs(work)
    anchors = os.path.join(work, "anchors.jsonl")

    code, out = run_pty(["audit", "keygen"], env)
    check("keygen makes a signing key", code == 0 and "key: created" in out, out)
    code, out = run_pty(["audit", "anchor", "--to-file", anchors], env)
    check("anchor covers the log", code == 0 and '"count":' in out, out)

    bundle = os.path.join(work, "bundle.json")
    code, out, err = run(["audit", "export", "--anchors", anchors, "--out", bundle, "--session", "sess0"], env)
    check("export writes a bundle with commitments between the entries", code == 0 and os.path.exists(bundle) and "only as commitments" in err, out + err)
    raw = open(bundle, "rb").read()
    check("the bundle holds no secret and no command text", secret.encode() not in raw and b"rm -rf" not in raw, raw[:300])
    code, out, err = run(["audit", "export", "--anchors", anchors, "--out", bundle], env)
    check("export never overwrites a bundle", code == 1 and "exists already" in err, out + err)

    pub = os.path.join(home, ".config", "zaslon", "audit-key.pub")
    code, out, err = run(["audit", "verify-export", "--pubkey", pub, bundle], env)
    check("verify-export accepts the bundle with the pinned key", code == 0 and "status: ok" in out and "signed by the pinned key" in out, out + err)
    code, out, err = run(["audit", "verify-export", bundle], env)
    check("without a pinned key it says so", code == 0 and "status: ok" in out and "the key the bundle names" in err, out + err)
    code, out, _ = run(["audit", "verify-export", "-"], env, stdin=raw.decode())
    check("verify-export reads standard input", code == 0 and "status: ok" in out, out)

    # One changed byte, in the middle of the file, must fail.
    bad = bytearray(raw)
    at = len(bad) // 2
    bad[at] = ord("0") if bad[at] != ord("0") else ord("1")
    tampered = os.path.join(work, "tampered.json")
    open(tampered, "wb").write(bytes(bad))
    code, out, _ = run(["audit", "verify-export", "--pubkey", pub, tampered], env)
    check("a changed byte fails the check", code == 1 and "bundle_problem:" in out and "status: broken" in out, out)

    # An edit that keeps the file well formed still fails.
    doc = json.loads(raw)
    first = doc["records"][0]["entry"]
    first["verdict"] = "deny" if first.get("verdict") == "allow" else "allow"
    forged = os.path.join(work, "forged.json")
    open(forged, "w").write(json.dumps(doc, separators=(",", ":")) + "\n")
    code, out, _ = run(["audit", "verify-export", "--pubkey", pub, forged], env)
    check("a rewritten entry fails the check", code == 1 and "status: broken" in out, out)

    # Another key does not pass for the sender.
    other = os.path.join(work, "other.pub")
    open(other, "w").write("ab" * 32 + "\n")
    code, out, _ = run(["audit", "verify-export", "--pubkey", other, bundle], env)
    check("a foreign pinned key fails the check", code == 1 and "other than the pinned one" in out, out)

    print("FAILED: " + ", ".join(FAILS) if FAILS else "all scenarios passed")
    return 1 if FAILS else 0


if __name__ == "__main__":
    sys.exit(main())
