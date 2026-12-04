class Skip(Exception):
    """Raised by a check's run() when it cannot run here; verify.py prints `skip <name>`."""
