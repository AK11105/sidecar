# Benchmarks

Public benchmarks publish how each model scores through its paid API, and what the run cost. These scripts run the same benchmarks through Sidecar on your own plan, so your results can sit next to the published ones, with no API spend.

| Benchmark | What it is | Requests per model | Published API results |
| --- | --- | --- | --- |
| **GPQA Diamond** (`gpqa`) | 198 hard multiple-choice science questions | about 200 | accuracy per model, from [Epoch AI](https://epoch.ai/benchmarks/gpqa-diamond) and [Artificial Analysis](https://artificialanalysis.ai/) |
| **AIME 2026** (`aime`) | 30 competition math problems, each run 4 times | about 120, with long answers | accuracy and cost per model, from [MathArena](https://matharena.ai/) |
| **Aider Polyglot** (`aider`) | 225 coding exercises in C++, Go, Java, JavaScript, Python and Rust, 2 tries each | about 500 to 900 | percent solved, tokens and cost per model, from [aider's leaderboard](https://aider.chat/docs/leaderboards/) |

GPQA Diamond and AIME 2026 run with [Inspect](https://inspect.aisi.org.uk/)'s own evals, pinned in `requirements.txt`. Aider Polyglot runs with aider's own benchmark script, in its Docker image, at a pinned version. Each talks to Sidecar's OpenAI-compatible API on 127.0.0.1 with your token.

## What you need

- Sidecar, running and signed in to the provider you want to test, such as Claude Code.
- Python 3.10 or newer: `python -m pip install -r bench/requirements.txt`
- For Aider Polyglot: Docker (Docker Desktop on Windows and macOS) and git.

## Run it

```sh
python bench/run.py check     # a one-minute check that it all works
python bench/run.py gpqa
python bench/run.py aime
python bench/run.py aider     # the long one
python bench/run.py compare   # your results next to the published ones
```

Each run uses `claude-code/sonnet` unless you pass `--model`, such as `--model claude-code/opus`. To match a published result exactly, name the same model version, for example `--model claude-code/claude-sonnet-4-20250514`, if your plan offers it.

- `--limit N` runs only the first N questions or exercises, to try things out.
- `--resume` carries on a run that stopped. If Sidecar pauses at your plan's usage limit, the run stops; resume it once the limit resets.
- `--epochs N` (gpqa, aime) runs each question N times. GPQA runs once by default to save requests; published results often average 4.
- `--threads N` (aider) works on N exercises at a time, default 2. More finishes sooner and reaches a usage limit sooner.

Results go to `bench/results/`: Inspect's logs for GPQA and AIME, aider's statistics for Aider Polyglot, and `comparison.md` from `compare`. Published results live in `bench/published.json`, each with its source.

## Reading the results

The comparison is between the same model reached two ways, so expect small differences:

- Claude Code adds its own instructions to every request, so token counts through Sidecar are higher than the API's, and scores can differ a little.
- Settings like temperature or a thinking budget can't always be set the same way through a CLI.
- A published result counts only for the model version it names.
- A single run of GPQA or AIME moves by a few points from one run to the next. Compare ranges, not the last digit.
