# Executed by python3 -I over one SSH channel. Only the app supplies argv.
import base64
import json
import subprocess
import sys


def git(args):
    return subprocess.check_output(args, stdin=subprocess.DEVNULL)


def encode(data):
    return base64.b64encode(data).decode("ascii")


def snapshot():
    status_args, diff_args = json.load(sys.stdin.buffer)
    branch = git(["git", "symbolic-ref", "--quiet", "--short", "HEAD"]).rstrip(b"\n")
    head = git(["git", "rev-parse", "--verify", "HEAD"]).rstrip(b"\n")
    upstream = git(["git", "for-each-ref", sys.argv[1], b"refs/heads/" + branch])
    unmerged = git(["git", "ls-files", "-u", "-z"])
    status = git(status_args)
    # Each rename has an extra record. A conservative overcount here only
    # defers numstat to the Go reader, which checks the exact file count.
    numstat = None
    if diff_args and status.count(b"\0") <= int(sys.argv[2]):
        if any(entry and not entry.startswith(b"?? ") for entry in status.split(b"\0")):
            numstat = encode(git(diff_args))
    return dict(branch=encode(branch), head=encode(head), upstream=encode(upstream),
                unmerged=encode(unmerged), status=encode(status), numstat=numstat)


try:
    json.dump(snapshot(), sys.stdout)
except (OSError, subprocess.CalledProcessError):
    sys.exit(1)
