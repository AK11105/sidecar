#!/usr/bin/env python3
"""Runs Terminal-Bench 4.1 through Sidecar, so your results can sit next to
the published API results for the same models.

    python bench/run.py check              a quick check that Sidecar answers
    python bench/run.py terminal-bench     Terminal-Bench 4.1: 66 tasks in a terminal
    python bench/run.py compare            a table of your results and the published ones

Options:
    --model M       the Sidecar model, default claude-code/claude-sonnet-5-6
    --runs N        (terminal-bench) how many times to run each task, default 1;
                    published results average 3
    --limit N       (terminal-bench) run only the first N tasks
    --parallel N    (terminal-bench) tasks at a time, default 2
    --resume        (terminal-bench) carry on a run that stopped
    --dataset-version V  (terminal-bench) a Terminal-Bench version in Harbor; default the latest

Terminal-Bench runs with Harbor, the benchmark's own runner, and
mini-swe-agent, the agent behind Vals AI's published results. Each task runs
in a Docker container, and the agent in it reaches Sidecar's OpenAI-compatible
API on your computer with your Sidecar token.

Results go to bench/results/. See bench/README.md.
"""

import argparse
import datetime
import json
import os
import platform
import re
import shutil
import subprocess
import sys
import urllib.error
import urllib.request
from pathlib import Path
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
RESULTS = HERE / "results"
# Terminal-Bench on Harbor's registry. With no version, Harbor runs the
# latest release, which on Jan 1, 2027 is 4.1.1: Terminal-Bench 4.1's 66
# tasks. This is the command the registry's own page gives.
DATASET = "terminal-bench/terminal-bench"
DEFAULT_MODEL = "claude-code/claude-sonnet-5-6"


def die(msg):
    print(f"bench: {msg}", file=sys.stderr)
    sys.exit(1)


def run(cmd, **kw):
    shown = [re.sub(r"(sc-)[0-9a-f]+", r"\1...", str(c)) for c in cmd]
    print("+ " + " ".join(shown), flush=True)
    return subprocess.run([str(c) for c in cmd], **kw)


def sidecar_cmd():
    exe = shutil.which("sidecar")
    if not exe:
        die("the sidecar command isn't on your PATH. Install Sidecar first, or set SIDECAR_URL and SIDECAR_TOKEN.")
    return exe


def connection():
    """Sidecar's base URL and token. `sidecar start` starts Sidecar in the
    background if it isn't running, and says where it is; `sidecar token`
    prints the token. Both work the same in every Sidecar version."""
    url, token = os.environ.get("SIDECAR_URL"), os.environ.get("SIDECAR_TOKEN")
    if url and token:
        return url.rstrip("/"), token
    started = subprocess.run([sidecar_cmd(), "start"], capture_output=True, text=True)
    m = re.search(r"https?://[^\s/]+", started.stdout)
    if started.returncode != 0 or not m:
        die("Sidecar didn't start: " + (started.stderr.strip() or started.stdout.strip()))
    tok = subprocess.run([sidecar_cmd(), "token"], capture_output=True, text=True)
    token = tok.stdout.strip().splitlines()[-1] if tok.stdout.strip() else ""
    if tok.returncode != 0 or not token:
        die("couldn't read your Sidecar token: " + (tok.stderr.strip() or "no output from `sidecar token`"))
    return m.group(0).rstrip(".,"), token


def sidecar_version():
    try:
        return subprocess.run([sidecar_cmd(), "version"], capture_output=True, text=True).stdout.strip()
    except SystemExit:
        return "unknown"


def slug(model):
    return re.sub(r"[^A-Za-z0-9.]+", "-", model).strip("-")


def check(a):
    """Asks the model one short question through Sidecar."""
    base, token = connection()
    body = json.dumps({"model": a.model, "max_tokens": 20,
                       "messages": [{"role": "user", "content": "Reply with the single word: ready"}]}).encode()
    req = urllib.request.Request(base + "/v1/chat/completions", data=body, method="POST",
                                 headers={"Authorization": f"Bearer {token}", "Content-Type": "application/json"})
    try:
        with urllib.request.urlopen(req, timeout=300) as r:
            reply = json.load(r)
    except urllib.error.HTTPError as e:
        die(f"Sidecar answered {e.code}: {e.read().decode(errors='replace')[:300]}")
    except OSError as e:
        die(f"couldn't reach Sidecar at {base}: {e}")
    text = reply["choices"][0]["message"]["content"].strip()
    print(f"{a.model} answered through Sidecar: {text!r}")
    if not shutil.which("docker"):
        print("Docker isn't on your PATH. Terminal-Bench needs it: install Docker Desktop.")
    if not shutil.which("harbor"):
        print("Harbor isn't installed. Run: python -m pip install -r bench/requirements.txt")
    return 0


def terminal_bench(a):
    if not shutil.which("harbor"):
        die("Harbor isn't installed. Run: python -m pip install -r bench/requirements.txt")
    if not shutil.which("docker"):
        die("Terminal-Bench runs each task in Docker, and docker isn't on your PATH. Install Docker Desktop.")
    d = RESULTS / f"terminal-bench-{slug(a.model)}"
    job = d / "job"
    base, token = connection()
    env = dict(os.environ, SIDECAR_TOKEN=token)

    if a.resume:
        if not (job / "config.json").exists():
            die(f"nothing to resume in {job}")
        r = run(["harbor", "job", "resume", "--job-path", job], env=env)
    else:
        if job.exists() and not (job / "result.json").exists() and not any(p.is_dir() for p in job.iterdir()):
            shutil.rmtree(job)  # left by a run that stopped before any task started
        if job.exists():
            die(f"{job} already holds a run. Carry it on with --resume, or move it aside to start again.")
        # The agent runs inside each task's container. Sidecar listens only on
        # 127.0.0.1, which Docker Desktop reaches from a container as
        # host.docker.internal.
        api = base.replace("127.0.0.1", "host.docker.internal").replace("localhost", "host.docker.internal")
        dataset = f"{DATASET}@{a.dataset_version}" if a.dataset_version else DATASET
        cmd = ["harbor", "run", "-d", dataset,
               "-a", "mini-swe-agent", "-m", f"openai/{a.model}",
               "--base-url", api + "/v1", "--api-key-name", "SIDECAR_TOKEN",
               "--api-format", "openai_chat_completions",
               "--allow-agent-host", "host.docker.internal",
               # Sidecar's models have no API price for mini-swe-agent to add up.
               "--ae", "MSWEA_COST_TRACKING=ignore_errors",
               "-k", a.runs, "-n", a.parallel, "--max-retries", "2",
               "-o", d, "--job-name", "job", "--yes"]
        if a.limit:
            cmd += ["-l", a.limit]
        d.mkdir(parents=True, exist_ok=True)
        (d / "meta.json").write_text(json.dumps({
            "benchmark": "terminal-bench",
            "dataset": dataset,
            "agent": "mini-swe-agent",
            "model": a.model,
            "runs": a.runs,
            "limit": a.limit,
            "started": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
            "sidecar": sidecar_version(),
            "machine": f"{platform.system()} {platform.release()} {platform.machine()}",
        }, indent=2) + "\n")
        r = run(cmd, env=env)
    if r.returncode != 0:
        print(f"\nThe run stopped; the reason is above. If it was a usage limit, carry on once it resets with:\n"
              f"  python bench/run.py terminal-bench --model {a.model} --resume", file=sys.stderr)
    return r.returncode


def tb_summary(d):
    f = d / "job" / "result.json"
    if not f.exists():
        return None
    res = json.loads(f.read_text())
    stats = res.get("stats", {})
    score = None
    for ev in (stats.get("evals") or {}).values():
        for m in ev.get("metrics") or []:
            if "mean" in m:
                score = round(m["mean"] * 100, 2)
                break
    return {"score": score, "trials": stats.get("n_completed_trials", 0), "total": res.get("n_total_trials"),
            "errors": stats.get("n_errored_trials", 0),
            "input_tokens": stats.get("n_input_tokens"), "output_tokens": stats.get("n_output_tokens")}


def compare(a):
    published = json.loads((HERE / "published.json").read_text())["results"]
    rows = []
    for meta_file in sorted(RESULTS.glob("*/meta.json")):
        meta = json.loads(meta_file.read_text())
        mine = tb_summary(meta_file.parent)
        if not mine:
            continue
        model_id = meta["model"].split("/")[-1]
        pub = next((p for p in published if p["benchmark"] == meta["benchmark"] and model_id in p["model_ids"]), None)
        rows.append((meta, mine, pub))

    def tok(n):
        return "" if not n else f"{n / 1e6:.2f}M" if n >= 1e5 else f"{n:,}"

    lines = ["| Model | Through Sidecar | Published (API) | Cost | Tokens in / out, Sidecar |",
             "| --- | --- | --- | --- | --- |"]
    for meta, mine, pub in rows:
        done = f"{mine['trials']} of {mine['total']} task runs"
        pub_text = f"{pub['score']}% ({pub['runs']} runs, {pub['harness']})" if pub else "none found for this model"
        cost = "$0 on your plan"
        if pub:
            api_cost = pub["cost_per_task_usd"] * (mine["total"] or 0)
            cost += f"; ${pub['cost_per_task_usd']:.2f} a task on the API, about ${api_cost:.0f} for these {mine['total']}"
        lines.append(f"| {meta['model']} | {mine['score']}% ({done}) | {pub_text} | {cost} | "
                     f"{tok(mine['input_tokens'])} / {tok(mine['output_tokens'])} |")
    sources = sorted({f"- {p['label']}: {p['source']}" for *_, p in rows if p})
    out = ("Terminal-Bench 4.1\n\n" + "\n".join(lines)
           + ("\n\nPublished results:\n" + "\n".join(sources) if sources else "") + "\n")
    print(out)
    RESULTS.mkdir(exist_ok=True)
    (RESULTS / "comparison.md").write_text(out)
    (RESULTS / "comparison.json").write_text(json.dumps(
        [{"meta": m, "sidecar": mi, "published": p} for m, mi, p in rows], indent=2) + "\n")
    print(f"Saved to {RESULTS / 'comparison.md'}")
    return 0


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("command", choices=["check", "terminal-bench", "compare"])
    p.add_argument("--model", default=DEFAULT_MODEL)
    p.add_argument("--runs", type=int, default=1)
    p.add_argument("--limit", type=int)
    p.add_argument("--parallel", type=int, default=2)
    p.add_argument("--resume", action="store_true")
    p.add_argument("--dataset-version",
                   help="(terminal-bench) a Terminal-Bench version in Harbor's registry; default the latest")
    a = p.parse_args()
    return {"check": check, "terminal-bench": terminal_bench, "compare": compare}[a.command](a)


if __name__ == "__main__":
    sys.exit(main())
