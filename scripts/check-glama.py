"""Exercise the local synthetic image twice with no network or persistent storage."""

import datetime
import json
import signal
import uuid
import subprocess
import sys


def session(image, change):
    name = "things-demo-" + uuid.uuid4().hex
    command = [
        "docker", "run", "--name", name, "--rm", "-i", "--network", "none", "--read-only",
        "--tmpfs", "/tmp:rw,noexec,nosuid,size=64m", "--cap-drop=ALL",
        "--security-opt=no-new-privileges", image,
    ]
    proc = subprocess.Popen(command, stdin=subprocess.PIPE, stdout=subprocess.PIPE,
                            text=True)
    signal.alarm(45)
    try:
        def request(method, params, number=None):
            message = {"jsonrpc": "2.0", "method": method, "params": params}
            if number is not None:
                message["id"] = number
            print(json.dumps(message), file=proc.stdin, flush=True)
            if number is None:
                return
            reply = json.loads(proc.stdout.readline())
            if reply.get("id") != number or "error" in reply:
                raise RuntimeError(f"{method} failed")
            return reply["result"]

        def call(name, args, number):
            result = request("tools/call", {"name": name, "arguments": args}, number)
            if result.get("isError"):
                raise RuntimeError(f"{name} failed")
            return json.loads(result["content"][0]["text"])

        info = request("initialize", {
            "protocolVersion": "2025-03-26", "capabilities": {},
            "clientInfo": {"name": "offline-check", "version": "1"},
        }, 1)
        if "offline demo" not in info["serverInfo"]["name"]:
            raise RuntimeError("expected an offline demo")
        request("notifications/initialized", {})
        tools = request("tools/list", {}, 2)["tools"]
        names = {tool["name"] for tool in tools}
        if len(names) != len(tools) or not {"things_list_projects", "things_update_project"} <= names:
            raise RuntimeError("unexpected tool registry")
        projects = call("things_list_projects", {}, 3)["items"]
        if len(projects) != 1 or projects[0]["title"] != "Demo project" or projects[0].get("deadline"):
            raise RuntimeError("expected a fresh synthetic project")
        project = projects[0]["uuid"]
        if change:
            day = datetime.datetime.now(datetime.timezone.utc).date() + datetime.timedelta(days=7)
            later = day + datetime.timedelta(days=1)
            cases = [
                (day.isoformat(), "updated"),
                (later.isoformat(), "updated"),
                (later.isoformat(), "unchanged"),
                ("none", "updated"),
                ("none", "unchanged"),
            ]
            for index, (deadline, status) in enumerate(cases):
                number = 4 + 2 * index
                result = call("things_update_project", {
                    "project_uuid": project, "deadline": deadline,
                }, number)
                after = call("things_get_task", {"uuid": project}, number + 1)
                expected = "" if deadline == "none" else deadline
                if result["status"] != status or after.get("deadline", "") != expected:
                    raise RuntimeError(f"deadline check failed at step {index + 1}")
        proc.stdin.close()
        if proc.wait(timeout=10):
            raise RuntimeError("container exited unsuccessfully")
        return project, names
    finally:
        signal.alarm(0)
        if proc.poll() is None:
            proc.kill()
            proc.wait(timeout=5)
            subprocess.run(["docker", "stop", "--time", "1", name],
                           timeout=10, check=False)
        proc.stdin.close()
        proc.stdout.close()


def timeout(signum, frame):
    raise TimeoutError("offline container exceeded 45 seconds")



if __name__ == "__main__":
    signal.signal(signal.SIGALRM, timeout)
    image = sys.argv[1]
    first, names = session(image, True)
    second, again = session(image, False)
    if first == second or names != again:
        raise RuntimeError("expected fresh data and stable tools on restart")
    print(f"OK: {len(names)} tools, synthetic deadline verified, restart reset the data")
