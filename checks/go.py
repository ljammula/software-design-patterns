"""Go checks: gofmt, go vet, go test and cmd/simlint, run through a runner interface."""
from checks.runner import Runner, SubprocessRunner  # noqa: F401  (Runner re-exported)

COMMANDS = (
    ["go", "vet", "./..."],
    ["go", "test", "./..."],
    ["go", "run", "./cmd/simlint", "."],
)
OUTPUT_LINES = 40


GOFMT = ["gofmt", "-l", "."]


def gofmt_problems(runner, root):
    """gofmt -l lists unformatted files and still exits 0, so a listed file is a problem too."""
    code, output = runner.run(GOFMT, root)
    files = [line for line in output.splitlines() if line.strip()]
    if code != 0 or files:
        return [f"`{' '.join(GOFMT)}` exited {code}; unformatted: {', '.join(files[:OUTPUT_LINES]) or 'none listed'}"]
    return []


def run(root, env, runner=None):
    runner = runner or SubprocessRunner()
    problems = gofmt_problems(runner, root)
    for args in COMMANDS:
        code, output = runner.run(args, root)
        if code != 0:
            head = "\n     ".join(output.splitlines()[:OUTPUT_LINES])
            problems.append(f"`{' '.join(args)}` exited {code}\n     {head}")
    return problems
