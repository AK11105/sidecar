"""A one-minute check that the benchmarks can reach your model through
Sidecar: three short questions, scored like GPQA's multiple choice."""

from inspect_ai import Task, task
from inspect_ai.dataset import MemoryDataset, Sample
from inspect_ai.scorer import choice
from inspect_ai.solver import multiple_choice


@task
def sidecar_check() -> Task:
    return Task(
        dataset=MemoryDataset(
            [
                Sample(input="What is 7 times 8?", choices=["54", "56", "64", "48"], target="B"),
                Sample(input="Which planet is closest to the Sun?", choices=["Venus", "Earth", "Mercury", "Mars"], target="C"),
                Sample(input="What is the chemical symbol for sodium?", choices=["Na", "So", "S", "Sd"], target="A"),
            ]
        ),
        solver=multiple_choice(),
        scorer=choice(),
    )
