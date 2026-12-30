from collections.abc import Callable

from miko.llm.base import ToolSpec

TOOL_FUNCTIONS: dict[str, Callable] = {}
TOOL_SPECS: dict[str, ToolSpec] = {}


def registry_tool(
    spec: ToolSpec,
    func: Callable,
):
    TOOL_FUNCTIONS[spec.name] = func
    TOOL_SPECS[spec.name] = spec


def get_tool(name: str) -> Callable | None:
    return TOOL_FUNCTIONS.get(name)


def get_tool_spec() -> list[ToolSpec]:
    return list(TOOL_SPECS.values())
