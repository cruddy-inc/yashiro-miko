import inspect
from collections.abc import Callable
from typing import Any, get_type_hints
from miko.tools.registry import registry_tool
from miko.llm.base import ToolSpec

_JSON_TYPEDICT: dict[type, dict[str, str]] = {
    str: {"type": "string"},
}

def _build_parameter_schema(
    func: Callable,
) -> dict[str, Any]:
    sig = inspect.signature(func)
    hints = get_type_hints(func)
    properties: dict[str, dict[str, str]] = {}
    required: list[str] = []

    for param_name, param in sig.parameters.items():
        if param_name in ("self", "cls"):
            continue
        annotation = hints.get(param_name, str)

        properties[param_name] = dict(
            _JSON_TYPEDICT.get(annotation, {"type": "string"})
        )
        if param.default is inspect.Parameter.empty:
            required.append(param_name)

    schema: dict[str, Any] = {"type": "object", "properties": properties}
    if required:
        schema["required"] = required

    return schema


def tool(func: Callable) -> Callable:

    spec = ToolSpec(
        name=func.__name__,
        description=(func.__doc__ or "").strip(),
        parameters=_build_parameter_schema(func=func),
    )
    registry_tool(spec, func)

    return func
