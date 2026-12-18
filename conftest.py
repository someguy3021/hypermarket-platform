# conftest.py — создано `devst test wire` (фича 29, ADR-049): блок ниже управляется devst.

# devst:test-wire:start
# Блок управляется `devst test wire` (фича 29, ADR-049) — правки затираются регенерацией.
import shutil
import subprocess
import sys

import pytest


@pytest.hookimpl(hookwrapper=True, trylast=True)
def pytest_sessionfinish(session, exitstatus):
    """Запись прогона в тест-память devst; сбои записи не ломают тесты."""
    yield
    try:
        exe = shutil.which("devst") or "D:\\()Store\\_tools\\devst\\devst.exe"
        subprocess.run(
            [exe] + []
            + ["test", "record", "--from", ".devst/junit.xml", "--exit", str(int(exitstatus)),
               "--command", "pytest " + " ".join(sys.argv[1:])],
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, timeout=20,
        )
    except Exception:
        pass
# devst:test-wire:end
