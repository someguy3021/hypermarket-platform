"""The shared contract: this file runs the SAME fixture as the Go validator
(services/assistant/internal/usecase/assistant/testdata/build_cases.json),
so the two implementations cannot drift apart silently."""

import json
import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

from assistant_py.validator import BROKEN_KINDS, validate_pc_build  # noqa: E402

FIXTURE = Path(__file__).resolve().parents[2] / "services" / "assistant" / "internal" / "usecase" / "assistant" / "testdata" / "build_cases.json"


def _fixture_cases() -> list[dict]:
    with FIXTURE.open(encoding="utf-8") as f:
        return json.load(f)["cases"]


def test_fixture_is_substantial():
    assert len(_fixture_cases()) >= 10, "fixture must stay substantial"


def test_shared_contract_cases():
    for case in _fixture_cases():
        parts = {}
        for role, product in case["parts"].items():
            parts[role] = {"sku": product["sku"], "attributes": product["attributes"]}
        report = validate_pc_build(parts)

        assert report.compatible == case["expect_compatible"], (
            f"{case['name']}: compatible={report.compatible}, "
            f"issues={[i.detail for i in report.issues]}"
        )
        present = {issue.kind for issue in report.issues}
        for kind in case["expect_kinds"]:
            assert kind in present, f"{case['name']}: kind {kind} missing, got {present}"
        if case["expect_compatible"]:
            for issue in report.issues:
                assert issue.kind not in BROKEN_KINDS, (
                    f"{case['name']}: compatible report must not carry broken kinds"
                )


def test_go_and_py_summaries_match():
    """The summary phrases are part of the model-facing contract."""
    parts = {}
    report = validate_pc_build(parts)
    assert report.summary == "Сборка соберётся, но есть замечания."
    assert [i.detail for i in report.issues].count("не выбран компонент: процессор") == 1
    assert report.compatible is True
