from typing import Literal
from google import genai
from miko.llm.base import ToolCall
import json

ALLOWED_ROLES = Literal["user", "system", "assistant", "tool"]


def _map_role_choice(
    role: ALLOWED_ROLES,
    content: str,
    name: str | None = None,
    tool_call_id: str | None = None,
    tool_calls: list[ToolCall] | None = None,
) -> list[genai.types.Content]:

    contents: list[genai.types.Content] = []

    if role == "user":
        contents.append(
            genai.types.Content(
                parts=[genai.types.Part(text=content or "")], role="user"
            )
        )

    elif role == "assistant":
        parts: list[genai.types.Part] = []
        if content:
            parts.append(genai.types.Part(text=content))
        for call in tool_calls or []:
            if not call.tool_call_id:
                raise ValueError("Assistant tool call requires tool_call_id")
            parts.append(
                genai.types.Part(
                    function_call=genai.types.FunctionCall(
                        id=call.tool_call_id,
                        args=call.args,
                        name=call.name,
                    ),
                    thought_signature=call.thought_signature,
                )
            )
        if parts:
            contents.append(genai.types.Content(role="model", parts=parts))

    elif role == "tool":
        if not tool_call_id or not name:
            raise ValueError("Tool response requires tool_call_id and name")

        response_payload: object
        try:
            response_payload = json.loads(content or "")
        except json.JSONDecodeError:
            response_payload = {"result": content or ""}

        if not isinstance(response_payload, dict):
            response_payload = {"result": response_payload}
        contents.append(
            genai.types.Content(
                role="user",
                parts=[
                    genai.types.Part(
                        function_response=genai.types.FunctionResponse(
                            id=tool_call_id,
                            name=name,
                            response=response_payload,
                        )
                    )
                ],
            )
        )

    return contents
