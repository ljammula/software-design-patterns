"""Subprocess access behind an interface, shared by the go check and DiskTree."""
import subprocess
from typing import Protocol

TIMEOUT_SECONDS = 600
NOT_FOUND = 127
TIMED_OUT = 124


class Runner(Protocol):
    def run(self, args: list[str], cwd) -> tuple[int, str]: ...

    def run_split(self, args: list[str], cwd) -> tuple[int, str, str]: ...


class SubprocessRunner:
    def run(self, args: list[str], cwd) -> tuple[int, str]:
        code, out, err = self.run_split(args, cwd)
        return code, out + err

    def run_split(self, args: list[str], cwd) -> tuple[int, str, str]:
        """Exit code, stdout and stderr kept apart; a failure to start or a timeout is reported on stderr."""
        try:
            proc = subprocess.run(
                args, cwd=cwd, capture_output=True, text=True, check=False, timeout=TIMEOUT_SECONDS
            )
        except OSError as e:
            return NOT_FOUND, "", f"cannot run {args[0]}: {e}"
        except subprocess.TimeoutExpired:
            return TIMED_OUT, "", f"timed out after {TIMEOUT_SECONDS}s"
        return proc.returncode, proc.stdout, proc.stderr
