"""PC-build validator — the Python mirror of the Go rules engine
(services/assistant/internal/usecase/assistant/pcbuild.go).

The contract is the shared fixture
services/assistant/internal/usecase/assistant/testdata/build_cases.json:
both implementations run it in their tests, so the two validators cannot
drift apart silently. Same inputs → same verdict.
"""

from __future__ import annotations

from dataclasses import dataclass, field
from pathlib import Path

# Build roles (the tool argument keys) and their RU titles.
ROLE_TITLES = {
    "cpu": "процессор",
    "gpu": "видеокарта",
    "motherboard": "материнская плата",
    "ram": "оперативная память",
    "psu": "блок питания",
    "ssd": "накопитель",
    "case": "корпус",
}

# Core roles whose absence is reported (GPU/SSD/case are optional).
CORE_ROLES = ("cpu", "motherboard", "ram", "psu")

# PSU capacity rules: CPU TDP + GPU TDP + base system overhead; below
# required → insufficient; under 20% headroom → warning.
PSU_BASE_WATTAGE = 150
PSU_HEADROOM_RATIO = 1.2

# A case form factor accepts these motherboard form factors.
CASE_COMPATIBILITY = {
    "ATX": ["ATX", "mATX", "Mini-ITX"],
    "mATX": ["mATX", "Mini-ITX"],
    "Mini-ITX": ["Mini-ITX"],
}

BROKEN_KINDS = {"incompatible", "insufficient"}

# The shared fixture lives in the Go service's testdata (the monorepo is
# one checkout; tests never run inside the Docker image).
FIXTURE_PATH = (
    Path(__file__).resolve().parents[2]
    / "services" / "assistant" / "internal" / "usecase" / "assistant"
    / "testdata" / "build_cases.json"
)


@dataclass
class BuildIssue:
    kind: str  # incompatible | insufficient | warning | missing
    detail: str


@dataclass
class BuildReport:
    compatible: bool
    issues: list[BuildIssue] = field(default_factory=list)
    summary: str = ""


def _attr_str(product: dict, key: str) -> str:
    value = product.get("attributes", {}).get(key)
    if value and value.get("kind") == "string":
        return value.get("string", "")
    return ""


def _attr_num(product: dict, key: str) -> tuple[float, bool]:
    value = product.get("attributes", {}).get(key)
    if value and value.get("kind") == "number":
        return float(value.get("number", 0)), True
    return 0.0, False


class _Checker:
    def __init__(self) -> None:
        self.issues: list[BuildIssue] = []

    def add(self, kind: str, detail: str) -> None:
        self.issues.append(BuildIssue(kind=kind, detail=detail))

    def broken(self) -> bool:
        return any(issue.kind in BROKEN_KINDS for issue in self.issues)

    def check_socket_pair(self, parts: dict[str, dict]) -> None:
        cpu, has_cpu = parts.get("cpu"), "cpu" in parts
        mb, has_mb = parts.get("motherboard"), "motherboard" in parts
        if not (has_cpu and has_mb):
            return
        cpu_socket = _attr_str(cpu, "socket")
        mb_socket = _attr_str(mb, "socket")
        if not cpu_socket or not mb_socket:
            self.add("warning", f"сокет не указан в характеристиках ({cpu['sku']} / {mb['sku']}) — проверьте карточки")
        elif cpu_socket != mb_socket:
            self.add("incompatible", f"сокет процессора {cpu['sku']} ({cpu_socket}) не совпадает с сокетом материнской платы {mb['sku']} ({mb_socket})")

    def check_ram_pair(self, parts: dict[str, dict]) -> None:
        ram, has_ram = parts.get("ram"), "ram" in parts
        mb, has_mb = parts.get("motherboard"), "motherboard" in parts
        if not (has_ram and has_mb):
            return
        ram_type = _attr_str(ram, "ram_type")
        mb_type = _attr_str(mb, "ram_type")
        if not ram_type or not mb_type:
            self.add("warning", f"тип памяти не указан ({ram['sku']} / {mb['sku']}) — проверьте карточки")
        elif ram_type != mb_type:
            self.add("incompatible", f"тип памяти {ram['sku']} ({ram_type}) не поддерживается платой {mb['sku']} ({mb_type})")

    def check_psu_capacity(self, parts: dict[str, dict]) -> None:
        psu = parts.get("psu")
        if psu is None:
            return
        required = float(PSU_BASE_WATTAGE)
        cpu_tdp = gpu_tdp = 0.0
        cpu = parts.get("cpu")
        if cpu:
            value, ok = _attr_num(cpu, "tdp_w")
            if ok:
                cpu_tdp, required = value, required + value
        gpu = parts.get("gpu")
        if gpu:
            value, ok = _attr_num(gpu, "tdp_w")
            if ok:
                gpu_tdp, required = value, required + value

        wattage, has_wattage = _attr_num(psu, "psu_w")
        if not has_wattage:
            self.add("warning", f"мощность БП {psu['sku']} не указана — проверьте карточку")
        elif wattage < required:
            self.add("insufficient", f"блока питания {psu['sku']} ({wattage:g} Вт) не хватает: требуется ~{required:g} Вт (CPU {cpu_tdp:g} + GPU {gpu_tdp:g} + {PSU_BASE_WATTAGE} Вт на систему)")
        elif wattage < required * PSU_HEADROOM_RATIO:
            self.add("warning", f"запас блока питания {psu['sku']} ({wattage:g} Вт) мал: пиковые потребления видеокарты могут его выжать — рекомендуем ~{required * PSU_HEADROOM_RATIO:g} Вт")

    def check_gpu_fit(self, parts: dict[str, dict]) -> None:
        gpu, has_gpu = parts.get("gpu"), "gpu" in parts
        case, has_case = parts.get("case"), "case" in parts
        if not (has_gpu and has_case):
            return
        length, has_length = _attr_num(gpu, "length_mm")
        limit, has_limit = _attr_num(case, "gpu_max_mm")
        if has_length and has_limit and length > limit:
            self.add("incompatible", f"видеокарта {gpu['sku']} ({length:g} мм) не влезает в корпус {case['sku']} (до {limit:g} мм)")
        elif not has_length or not has_limit:
            self.add("warning", f"длина видеокарты/лимит корпуса не указан ({gpu['sku']} / {case['sku']}) — проверьте карточки")

    def check_case_fit(self, parts: dict[str, dict]) -> None:
        mb, has_mb = parts.get("motherboard"), "motherboard" in parts
        case, has_case = parts.get("case"), "case" in parts
        if not (has_mb and has_case):
            return
        board_ff = _attr_str(mb, "form_factor")
        case_ff = _attr_str(case, "form_factor")
        if not board_ff or not case_ff:
            self.add("warning", f"форм-фактор не указан ({mb['sku']} / {case['sku']}) — проверьте карточки")
            return
        if board_ff not in CASE_COMPATIBILITY.get(case_ff, []):
            self.add("incompatible", f"плата {mb['sku']} ({board_ff}) не ставится в корпус {case['sku']} ({case_ff})")

    def check_missing_core(self, parts: dict[str, dict]) -> None:
        for role in CORE_ROLES:
            if role not in parts:
                self.add("missing", "не выбран компонент: " + ROLE_TITLES[role])


def validate_pc_build(parts: dict[str, dict]) -> BuildReport:
    """Same inputs → same verdict as the Go validator. `parts` maps role →
    {"sku": ..., "attributes": {key: {"kind", "string"/"number"/"bool"}}} —
    the fixture's product shape."""
    checker = _Checker()
    checker.check_socket_pair(parts)
    checker.check_ram_pair(parts)
    checker.check_psu_capacity(parts)
    checker.check_gpu_fit(parts)
    checker.check_case_fit(parts)
    checker.check_missing_core(parts)

    if checker.broken():
        summary = "Сборка несовместима — перечисляю проблемы."
    elif checker.issues:
        summary = "Сборка соберётся, но есть замечания."
    else:
        summary = "Сборка совместима."
    return BuildReport(compatible=not checker.broken(), issues=checker.issues, summary=summary)


def render_report(report: BuildReport) -> dict:
    """LLM-facing digest (JSON-serializable), matching the Go shape."""
    return {
        "compatible": report.compatible,
        "issues": [{"kind": issue.kind, "detail": issue.detail} for issue in report.issues],
        "summary": report.summary,
    }
