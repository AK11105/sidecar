# Benchmarks

Public benchmarks publish how each model scores through its paid API, and what the run cost. These scripts run the same benchmark through Sidecar on your own plan, so your results can sit next to the published ones, with no API spend.

## Terminal-Bench 4.1

[Terminal-Bench](https://www.tbench.ai/) gives an agent 66 real tasks to do in a Linux terminal, like building a project, fixing a server or training a small model, and checks the result. [Vals AI](https://www.vals.ai/benchmarks/terminal-bench-4-1) publishes API results for the Claude 5.6 models:

| Model | Published score | API cost per task |
| --- | --- | --- |
| Claude Sonnet 5.6 | 62.63% (±5.17) | $1.85 |
| Claude Opus 5.6 | 67.17% | $2.56 |

Vals runs each task 3 times with [mini-swe-agent](https://mini-swe-agent.com/), a small agent that works only through shell commands. These scripts use the same agent and the same tasks, run by [Harbor](https://harborframework.com/), Terminal-Bench's own runner, with the agent talking to Sidecar instead of the API.

## What you need

- Sidecar, running and signed in to Claude Code.
- Docker Desktop (Windows, macOS, or Linux). Each task runs in its own container, and Docker Desktop lets those containers reach Sidecar, which listens only on your computer.
- Python 3.12 or newer: `python -m pip install -r bench/requirements.txt`

## Run it

```sh
python bench/run.py check                  # Sidecar answers, and Docker and Harbor are there
python bench/run.py terminal-bench --limit 3   # a short try
python bench/run.py terminal-bench         # all 66 tasks, once each
python bench/run.py compare                # your results next to the published ones
```

- `--model` picks the model, default `claude-code/claude-sonnet-5-6`. Use `claude-code/claude-opus-5-6` for Opus.
- `--runs 3` runs each task three times, like the published results. One run is the default, to save plan usage.
- `--parallel N` runs N tasks at a time, default 2. More finishes sooner and reaches a usage limit sooner.
- `--resume` carries on a run that stopped, for example when Sidecar paused at your plan's usage limit.
- `--dataset-version` pins a Terminal-Bench release in Harbor's registry. By default Harbor runs the latest, which is 4.1.1, the current release of Terminal-Bench 4.1, as of January 2027. `harbor dataset list` shows what's there.

Each task takes dozens of requests, so a full run uses a lot of plan usage and can take a day or more with breaks at usage limits. Results go to `bench/results/`, with Harbor's job folder and `comparison.md` from `compare`. Published results live in `bench/published.json`, each with its source.

## Reading the results

The comparison is between the same model reached two ways, so expect small differences:

- Claude Code adds its own instructions to every request, so token counts through Sidecar are higher than the API's, and scores can differ a little.
- Vals sets each model's reasoning effort through the API; through Claude Code, the model uses Claude Code's setting.
- One run of 66 tasks moves by several points from run to run. Vals' ±5 points shows how much. Compare ranges, not the last digit.
