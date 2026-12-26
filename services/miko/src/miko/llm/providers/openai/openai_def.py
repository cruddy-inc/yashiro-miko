from typing import Any
from pydantic import BaseModel, TypeAdapter
from miko.llm.base import ToolCall
from openai.types import responses
import json
from typing import Literal

ALLOWED_ROLES = Literal["user", "system", "assistant", "tool"]

def resolve_response_schema[T](
    schema: dict[str, Any] | type[BaseModel] | BaseModel | type[T],
) -> dict[str, Any]:

    resolved: dict[str, Any]

    if isinstance(schema, dict):
        resolved = schema

    elif isinstance(schema, BaseModel):
        resolved = type(schema).model_json_schema()
    
    elif isinstance(schema, type) and issubclass(schema, BaseModel):
        resolved = schema.model_json_schema()

    else:
        resolved = TypeAdapter(schema).json_schema()


    return {
        "type": "json_schema",
        "json_schema": {
            "name": "response",
            "strict": False,
            "schema": resolved,
        },
    }

def _map_role_choice(
    role: ALLOWED_ROLES,
    text: str | None,
    tool_call_id: str | Any | None = None,
    tool_calls: list[ToolCall] | None = None
) -> responses.ResponseInputParam:

    input_items: responses.ResponseInputParam = []

    if role == "user":
        input_items.append(
            responses.EasyInputMessageParam(
                role="user",
                content=text or ""
            )
        )

    elif role == "assistant":
        input_items.append(
            responses.EasyInputMessageParam(
                role="assistant",
                content=text or ""
            )
        )

        for call in tool_calls or []:
            input_items.append(
                responses.ResponseFunctionToolCallParam(
                    arguments=json.dumps(call.args, default=str),
                    call_id=call.tool_call_id or "",
                    name=call.name,
                    type="function_call",
                )
            )

    elif role == "tool":
        try:
            response_payload: Any = json.loads(text or "")
        except json.JSONDecodeError:
            response_payload = {"result": text or ""}

        input_items.append(
            responses.response_input_item_param.FunctionCallOutput(
                type="function_call_output",
                call_id=tool_call_id,
                output=json.dumps(response_payload, default=str),
            )
        )

    return input_items