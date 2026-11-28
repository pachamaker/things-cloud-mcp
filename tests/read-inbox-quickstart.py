"""Run the two README blocks verbatim and report only aggregate Inbox counts."""

import json
import os
from pathlib import Path
import re
import signal
import socket
import subprocess
import sys
import time


def main():
    section = Path("README.md").read_text().split(
        "## Quickstart: read your sandbox Inbox", 1
    )[1].split("\n## ", 1)[0]
    start, read = re.findall(r"```bash\n(.*?)\n```", section, re.S)
    credentials = [os.environ[k] for k in (
        "THINGS_SANDBOX_USERNAME", "THINGS_SANDBOX_PASSWORD"
    )]
    if any(not value or "\n" in value or "\r" in value for value in credentials):
        raise ValueError("Invalid prompt input")
    with subprocess.Popen(
        ["bash", "--noprofile", "--norc", "-c", start],
        stdin=subprocess.PIPE,
        stdout=subprocess.DEVNULL,
        stderr=subprocess.DEVNULL,
        start_new_session=True,
    ) as server:
        try:
            server.stdin.write(("\n".join(credentials) + "\n").encode())
            server.stdin.close()
            deadline = time.monotonic() + 240
            while True:
                if server.poll() is not None or time.monotonic() >= deadline:
                    raise RuntimeError("Server did not become ready")
                try:
                    with socket.create_connection(("127.0.0.1", 8080), timeout=1):
                        break
                except OSError:
                    time.sleep(1)
            result = subprocess.run(
                ["bash", "--noprofile", "--norc", "-c", read],
                check=True, capture_output=True, text=True, timeout=60,
            )
            events = [
                line[6:] for line in result.stdout.splitlines()
                if line.startswith("data: ")
            ]
            reply = json.loads(events[-1] if events else result.stdout)["result"]
            page = json.loads(reply["content"][0]["text"])
            returned, total = page["returned"], page["total"]
            if (reply.get("isError") or type(returned) is not int or
                    type(total) is not int or not isinstance(page["items"], list) or
                    returned != len(page["items"]) or not 0 <= returned <= min(5, total)):
                raise ValueError("Invalid Inbox response")
            print(f"QUICKSTART_OK returned={returned} total={total}")
        finally:
            try:
                os.killpg(server.pid, signal.SIGTERM)
            except ProcessLookupError:
                pass
            server.wait(timeout=15)


if __name__ == "__main__":
    try:
        main()
    except Exception:
        # Exceptions from subprocesses and JSON parsers can embed account data.
        sys.exit("README Inbox quickstart failed; raw output withheld.")
