from anthropic.types import (
    ToolChoiceParam,
    ToolChoiceAutoParam,
    ToolChoiceNoneParam,
    ToolChoiceAnyParam,
    ToolChoiceToolParam,
    MessageParam,
    UserMessageParam,
    AssistantMessageParam,
    ToolResultBlockParam,
    TextBlockParam,
    ToolUseBlock
)

from miko.llm.providers.anthropic.anthropic_schema import ToolResult
from anthropic import omit, Omit
from typing import Any, TypeIs, Literal
from miko.llm.base import TOOL_CHOICE, InvalidRequestError, ToolCall


AnthropicEffort = Literal["low", "medium", "high", "xhigh", "max"]
ALLOWED_EFFORTS: frozenset[str] = frozenset({"low", "medium", "high", "xhigh", "max"})
ALLOWED_ROLES = Literal["user", "system", "assistant", "tool"]

def _map_tool_choice(
    tool_choice: TOOL_CHOICE | dict[str, Any] | None,
    has_tools: bool,
) -> ToolChoiceParam | Omit:

    if not has_tools or tool_choice is None:
        return omit

    if isinstance(tool_choice, dict):
        tool_name = tool_choice.get("name")
        if not tool_name:
            raise InvalidRequestError("Tool call dict must include 'name'")
        return ToolChoiceToolParam(type="tool", name=tool_name)

    if tool_choice == "auto":
        return ToolChoiceAutoParam(type="auto")
    if tool_choice == "none":
        return ToolChoiceNoneParam(type="none")
    if tool_choice == "required":
        return ToolChoiceAnyParam(type="any")

    raise InvalidRequestError(f"Unsupported tool_choice: {tool_choice}")


def is_anthropic_effort(val: str | None) -> TypeIs[AnthropicEffort]:
    return val in ALLOWED_EFFORTS


def _map_role_choice(
    role: ALLOWED_ROLES,
    text: str | None,
    tool_calls: list[ToolCall] | None = None,
    tool_result: list[ToolResult] | None = None
) -> list[MessageParam]:

    messages: list[MessageParam] = []

    if role == "user":
        if not text or not text.strip():
                raise InvalidRequestError("User message must have content.")

        if tool_calls or tool_result:
                raise InvalidRequestError(
                    "User messages cannot contain tool calls or tool results."
                )
        
        messages.append(
            UserMessageParam(
                role="user",
                content=text or "",
            )
        )

    elif role == "assistant":
        if not text and not tool_calls:
             raise InvalidRequestError(
                 "Assistant message must have content or tool calls."
             )

        if tool_result:
            raise InvalidRequestError(
                "Assistant message can't contain a 'tool_result'"
           )

        content = []

        if text:
            content.append(
                TextBlockParam(
                    text=text,
                    type="text"
                )
            )

        for tool in tool_calls or []:
            content.append(
                ToolUseBlock(
                    type="tool_use",
                    id=tool.tool_call_id,
                    name=tool.name,
                    input=tool.args
                )
            )
        messages.append(
            AssistantMessageParam(
                role="assistant",
                content=content
            )
        )

    elif role == "tool":

        if not tool_result:
            raise InvalidRequestError(
                "Tool message must contain tool results."
            )

        if tool_calls:
            raise InvalidRequestError(
                "Tool messages cannot contain tool calls."
            )

        messages.append(
            UserMessageParam(
                role="user",
                content=[
                    ToolResultBlockParam(
                        type="tool_result",
                        tool_use_id=result.tool_call_id,
                        content=result.content,
                        is_error=result.is_error,
                    )
                    for result in tool_result
                    if result.tool_call_id is not None and result.content is not None
                ] 
            )
        )

    return messages