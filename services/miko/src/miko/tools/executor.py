from miko.llm.base import ToolCall, Message
from miko.tools.registry import get_tool
from pydantic import BaseModel
import inspect
import json


async def execute_tool(tool_call: ToolCall) -> Message:

    func = get_tool(name=tool_call.name)
    if func is None:
        raise ValueError(f"Unknown tool: {tool_call.name}")
    args = dict(tool_call.args)

    result = func(**args)

    if inspect.isawaitable(result):
        result = await result

    if isinstance(result, BaseModel):
        result = result.model_dump(mode="json")

    content = json.dumps(result, default=str)

    return Message.tool(
        call=tool_call,
        content=content,
    )
