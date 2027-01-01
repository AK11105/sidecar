#!/usr/bin/env python3
"""Runs public benchmarks through Sidecar, so your results can sit next to
the published API results for the same tests.

    python bench/run.py check             a one-minute check that it all works
    python bench/run.py gpqa              GPQA Diamond: 198 science questions
    python bench/run.py aime              AIME 2026: 30 math problems, 4 runs each
    python bench/run.py aider             Aider Polyglot: 225 coding exercises (needs Docker)
    python bench/run.py compare           a table of your results and the published ones

Options for the runs:
    --model M       the Sidecar model, default claude-code/sonnet
    --limit N       run only the first N questions or exercises
    --resume        carry on a run that stopped, for example at a usage limit
    --epochs N      (gpqa, aime) how many times to run each question
    --threads N     (aider) exercises at a time, default 2
    --languages L   (aider) only these languages, like python,go

GPQA Diamond and AIME 2026 run with Inspect's own evals (inspect_evals), the
same code behind many published results. Aider Polyglot runs with aider's own
benchmark script, in its Docker image, as aider's leaderboard does. Each talks
to Sidecar's OpenAI-compatible API on 127.0.0.1, with your Sidecar token.

Results go to bench/results/. See bench/README.md.
"""

import argparse
import datetime
import glob
import json
import os
import platform
import re
import shutil
import subprocess
import sys
from pathlib import Path
from urllib.parse import urlsplit

HERE = Path(__file__).resolve().parent
RESULTS = HERE / "results"
WORK = HERE / ".work"

AIDER_VERSION = "v0.86.2"
AIDER_IMAGE = "sidecar-aider-benchmark"
POLYGLOT_REPO = "https://github.com/Aider-AI/polyglot-benchmark"
POLYGLOT_COMMIT = "7e0611e77b54e2dea774cdc0aa00cf9f7ed6144f"


def die(msg):
    print(f"bench: {msg}", file=sys.stderr)
    sys.exit(1)


def run(cmd, **kw):
    print("+ " + " ".join(str(c) for c in cmd), flush=True)
    return subprocess.run([str(c) for c in cmd], **kw)


def sidecar_cmd():
    exe = shutil.which("sidecar")
    if not exe:
        die("the sidecar command isn't on your PATH. Install Sidecar first, or set SIDECAR_URL and SIDECAR_TOKEN.")
    return exe


def connection():
    """Sidecar's base URL and token. `sidecar app --print-url` starts Sidecar
    if it isn't running and prints the app's address with the token."""
    url, token = os.environ.get("SIDECAR_URL"), os.environ.get("SIDECAR_TOKEN")
    if url and token:
        return url.rstrip("/"), token
    out = subprocess.run([sidecar_cmd(), "app", "--print-url"], capture_output=True, text=True)
    if out.returncode != 0:
        die("Sidecar didn't start: " + (out.stderr.strip() or out.stdout.strip()))
    addr = out.stdout.strip()
    m = re.search(r"#token=(\S+)$", addr)
    if not m:
        die(f"unexpected answer from `sidecar app --print-url`: {addr!r}")
    parts = urlsplit(addr)
    return f"{parts.scheme}://{parts.netloc}", m.group(1)


def sidecar_version():
    try:
        return subprocess.run([sidecar_cmd(), "version"], capture_output=True, text=True).stdout.strip()
    except SystemExit:
        return "unknown"


def slug(model):
    return re.sub(r"[^A-Za-z0-9.]+", "-", model).strip("-")


def write_meta(d, bench, model, extra):
    d.mkdir(parents=True, exist_ok=True)
    meta_file = d / "meta.json"
    meta = json.loads(meta_file.read_text()) if meta_file.exists() else {}
    meta.setdefault("started", datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"))
    meta.update({
        "benchmark": bench,
        "model": model,
        "sidecar": sidecar_version(),
        "machine": f"{platform.system()} {platform.release()} {platform.machine()}",
        **extra,
    })
    meta_file.write_text(json.dumps(meta, indent=2) + "\n")


# GPQA Diamond, AIME 2026 and the check, with Inspect.

INSPECT_TASKS = {
    "check": (str(HERE / "check.py"), 1),
    "gpqa": ("inspect_evals/gpqa_diamond", 1),
    "aime": ("inspect_evals/aime2026", 4),
}


def inspect_env():
    base, token = connection()
    env = dict(os.environ)
    # Inspect's openai-api/<service>/<model> reads <SERVICE>_BASE_URL and _API_KEY.
    env["SIDECAR_BASE_URL"] = base + "/v1"
    env["SIDECAR_API_KEY"] = token
    return env


def run_inspect(bench, a):
    if not shutil.which("inspect"):
        die("Inspect isn't installed. Run: python -m pip install -r bench/requirements.txt")
    task, default_epochs = INSPECT_TASKS[bench]
    d = RESULTS / f"{bench}-{slug(a.model)}"
    env = inspect_env()
    if a.resume:
        logs = sorted(glob.glob(str(d / "*.eval")), key=os.path.getmtime)
        if not logs:
            die(f"nothing to resume in {d}")
        cmd = ["inspect", "eval-retry", logs[-1], "--log-dir", d, "--max-connections", a.connections]
    else:
        epochs = a.epochs or default_epochs
        cmd = ["inspect", "eval", task, "--model", f"openai-api/sidecar/{a.model}",
               "--epochs", epochs, "--log-dir", d, "--max-connections", a.connections,
               "--max-retries", "20", "--timeout", "900"]
        if a.limit:
            cmd += ["--limit", a.limit]
        write_meta(d, bench, a.model, {"task": task, "epochs": epochs, "limit": a.limit})
    r = run(cmd, env=env)
    if r.returncode != 0:
        print(f"\nThe run stopped; the reason is above. If it was a usage limit, carry on once it resets with:\n"
              f"  python bench/run.py {bench} --model {a.model} --resume", file=sys.stderr)
    return r.returncode


# Aider Polyglot, with aider's own benchmark script in Docker.

def git(*args, cwd=None):
    r = run(["git", *args], cwd=cwd)
    if r.returncode != 0:
        die("git " + " ".join(args) + " failed")


def prepare_aider():
    if not shutil.which("docker"):
        die("Aider Polyglot runs in Docker, and docker isn't on your PATH. Install Docker Desktop (Windows, macOS) or Docker Engine (Linux).")
    if not shutil.which("git"):
        die("git isn't on your PATH.")
    aider = WORK / "aider"
    if not (aider / ".git").exists():
        WORK.mkdir(parents=True, exist_ok=True)
        git("clone", "--depth", "1", "--branch", AIDER_VERSION, "https://github.com/Aider-AI/aider", aider)
    exercises = aider / "tmp.benchmarks" / "polyglot-benchmark"
    if not (exercises / ".git").exists():
        (aider / "tmp.benchmarks").mkdir(exist_ok=True)
        git("clone", POLYGLOT_REPO, exercises)
        git("checkout", "-q", POLYGLOT_COMMIT, cwd=exercises)
    if run(["docker", "image", "inspect", AIDER_IMAGE], capture_output=True).returncode != 0:
        print("Building aider's benchmark image. It holds compilers for six languages, so the first build takes a while.")
        if run(["docker", "build", "--file", "benchmark/Dockerfile", "-t", AIDER_IMAGE, "."], cwd=aider).returncode != 0:
            die("docker build failed")
    return aider


def run_aider(a):
    base, token = connection()
    name = f"sidecar-{slug(a.model)}"
    d = RESULTS / f"aider-{slug(a.model)}"
    aider = prepare_aider() if not a.no_docker else WORK / "aider"

    if a.no_docker:
        # Only for testing this script: runs LLM-written code on this machine.
        env = dict(os.environ, OPENAI_API_BASE=base + "/v1", OPENAI_API_KEY=token, AIDER_DOCKER="1",
                   AIDER_BENCHMARK_DIR=str(aider / "tmp.benchmarks"))
        prefix, bench_dir, net_base = [sys.executable, "benchmark/benchmark.py"], str(aider / "tmp.benchmarks"), None
    else:
        # Sidecar listens only on 127.0.0.1. On Linux the container shares the
        # host's network; Docker Desktop reaches it as host.docker.internal.
        if platform.system() == "Linux":
            net, api = ["--network", "host"], base
        else:
            api = base.replace("127.0.0.1", "host.docker.internal").replace("localhost", "host.docker.internal")
            net = ["--add-host=host.docker.internal:host-gateway"]
        bench_dir = "/benchmarks"
        docker = ["docker", "run", "--rm", "--memory=12g", "--memory-swap=12g", *net,
                  "-v", f"{aider}:/aider", "-v", f"{aider / 'tmp.benchmarks'}:/benchmarks",
                  "-w", "/aider",
                  "-e", "AIDER_DOCKER=1", "-e", "AIDER_BENCHMARK_DIR=/benchmarks",
                  "-e", f"OPENAI_API_BASE={api}/v1", "-e", f"OPENAI_API_KEY={token}",
                  AIDER_IMAGE]
        env = None

    args = [name, "--model", f"openai/{a.model}", "--edit-format", a.edit_format,
            "--threads", a.threads, "--tries", "2", "--exercises-dir", "polyglot-benchmark"]
    if a.limit:
        args += ["--num-tests", a.limit]
    if a.languages:
        args += ["--languages", a.languages]
    if a.resume:
        args += ["--cont"]
    else:
        args += ["--new"]
        write_meta(d, "aider", a.model, {"aider": AIDER_VERSION, "exercises": POLYGLOT_COMMIT,
                                         "edit_format": a.edit_format, "limit": a.limit})

    stats = f"./benchmark/benchmark.py --stats {bench_dir}/*--{name}"
    if a.no_docker:
        r = run(prefix + args, cwd=aider, env=env)
        out = subprocess.run(f"{sys.executable} {stats}", shell=True, cwd=aider, env=env, capture_output=True, text=True)
    else:
        inner = ("pip install -q -e .[dev] >/dev/null && ./benchmark/benchmark.py "
                 + " ".join(f"'{x}'" for x in map(str, args)))
        r = run(docker + ["bash", "-c", inner])
        out = subprocess.run(docker + ["bash", "-c", "pip install -q -e .[dev] >/dev/null && " + stats],
                             capture_output=True, text=True)
    d.mkdir(parents=True, exist_ok=True)
    if out.returncode == 0 and out.stdout.strip():
        (d / "stats.yaml").write_text(out.stdout)
        print(f"Aider's results: {d / 'stats.yaml'}")
    else:
        print(out.stdout + out.stderr, file=sys.stderr)
    if r.returncode != 0:
        print(f"\nThe run stopped; the reason is above. If it was a usage limit, carry on once it resets with:\n"
              f"  python bench/run.py aider --model {a.model} --resume", file=sys.stderr)
    return r.returncode


# The comparison.

def inspect_summary(d):
    from inspect_ai.log import read_eval_log
    logs = sorted(glob.glob(str(d / "*.eval")), key=os.path.getmtime)
    if not logs:
        return None
    log = read_eval_log(logs[-1], header_only=True)
    acc = None
    for s in (log.results.scores if log.results else []):
        m = s.metrics.get("accuracy")
        if m is not None:
            acc = m.value
            break
    tin = tout = 0
    for u in (log.stats.model_usage or {}).values():
        tin += (u.input_tokens or 0) + (u.input_tokens_cache_read or 0) + (u.input_tokens_cache_write or 0)
        tout += (u.output_tokens or 0) + (u.reasoning_tokens or 0)
    return {"score": None if acc is None else round(acc * 100, 1), "input_tokens": tin,
            "output_tokens": tout, "status": log.status,
            "samples": log.results.completed_samples if log.results else 0}


def aider_summary(d):
    import yaml
    f = d / "stats.yaml"
    if not f.exists():
        return None
    # aider prints the YAML between a title line and a cost summary.
    lines, keep = [], False
    for line in f.read_text().splitlines():
        if line.startswith("- dirname:"):
            keep = True
        elif keep and not line.strip():
            break
        if keep:
            lines.append(line)
    s = (yaml.safe_load("\n".join(lines)) or [{}])[0]
    return {"score": s.get("pass_rate_2"), "input_tokens": s.get("prompt_tokens"),
            "output_tokens": s.get("completion_tokens"), "seconds_per_case": s.get("seconds_per_case"),
            "samples": s.get("test_cases")}


def compare(a):
    published = json.loads((HERE / "published.json").read_text())["results"]
    rows = []
    for meta_file in sorted(RESULTS.glob("*/meta.json")):
        meta = json.loads(meta_file.read_text())
        bench, model = meta["benchmark"], meta["model"]
        if bench == "check":
            continue
        mine = aider_summary(meta_file.parent) if bench == "aider" else inspect_summary(meta_file.parent)
        if not mine:
            continue
        model_id = model.split("/")[-1]
        pub = [p for p in published if p["benchmark"] == bench and model_id in p["model_ids"]]
        rows.append((bench, model, meta, mine, pub[0] if pub else None))

    def tok(n):
        return "" if n is None else f"{n / 1e6:.2f}M" if n >= 1e5 else f"{n:,}"

    lines = ["| Benchmark | Model | Through Sidecar | Published (API) | Tokens in / out, Sidecar | Tokens in / out, published | API cost, published |",
             "| --- | --- | --- | --- | --- | --- | --- |"]
    for bench, model, meta, mine, pub in rows:
        lines.append("| {} | {} | {}% ({} done) | {} | {} / {} | {} | {} |".format(
            bench, model, mine["score"], mine["samples"],
            f"{pub['score']}% ({pub['label']})" if pub else "none found for this model yet",
            tok(mine["input_tokens"]), tok(mine["output_tokens"]),
            f"{tok(pub.get('input_tokens'))} / {tok(pub.get('output_tokens'))}" if pub and pub.get("input_tokens") else "",
            f"${pub['cost_usd']:.2f}" if pub and pub.get("cost_usd") is not None else ""))
    table = "\n".join(lines)
    sources = sorted({f"- {p['label']}: {p['source']}" for *_, p in rows if p})
    out = table + ("\n\nPublished numbers:\n" + "\n".join(sources) if sources else "") + "\n"
    print(out)
    RESULTS.mkdir(exist_ok=True)
    (RESULTS / "comparison.md").write_text(out)
    (RESULTS / "comparison.json").write_text(json.dumps(
        [{"benchmark": b, "model": m, "sidecar": mi, "published": p, "meta": me} for b, m, me, mi, p in rows], indent=2) + "\n")
    print(f"Saved to {RESULTS / 'comparison.md'}")
    return 0


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("benchmark", choices=["check", "gpqa", "aime", "aider", "compare"])
    p.add_argument("--model", default="claude-code/sonnet")
    p.add_argument("--limit", type=int)
    p.add_argument("--resume", action="store_true")
    p.add_argument("--epochs", type=int)
    p.add_argument("--connections", type=int, default=2, help="requests at a time, default 2")
    p.add_argument("--threads", type=int, default=2)
    p.add_argument("--edit-format", default="diff")
    p.add_argument("--languages", help="(aider) only these languages, like python,go")
    p.add_argument("--no-docker", action="store_true", help=argparse.SUPPRESS)
    a = p.parse_args()
    if a.benchmark == "compare":
        return compare(a)
    if a.benchmark == "aider":
        return run_aider(a)
    return run_inspect(a.benchmark, a)


if __name__ == "__main__":
    sys.exit(main())
