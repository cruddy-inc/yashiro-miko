from openai import AsyncOpenAI, omit, Omit
from miko.llm.base import (
    LLMProvider, 
    LLMRequest, 
    ToolCall,
    LLMInvalidOutput,
    InvalidRequestError,
    Message,
    EmptyResponseError,
    ResponseTruncatedError,
    ContentFilteredError
)

import os
from miko.core.logging.logger import get_logger
from miko.core.logging.errors import UnauthorizedError
from miko.core.settings import Settings

from typing import Any, cast
from openai.types.chat import (
    ChatCompletionMessageParam,
    ChatCompletionSystemMessageParam,
)
from openai.types import responses
from openai.types.shared_params import (
    ReasoningEffort,
    ChatModel,
    ResponseFormatJSONSchema,
    Reasoning
)
import json
from miko.llm.providers.openai.def_schemas import resolve_response_schema
from pydantic import (
    BaseModel
)

settings = Settings()
okitsune = get_logger("llm.openai")
ALLOWED_EFFORTS: set[str] = {"low", "medium", "high", "xhigh", "max"}
DEFAULT_MAX_TOKENS = 4096

class OpenAIProvider(LLMProvider):
    def __init__(
        self,
        api_key: str | None = None,
    ) -> None:

        settings_key = (
            settings.OPENAI_API_KEY.get_secret_value()
            if settings.OPENAI_API_KEY
            else None
        )

        resolved_key = api_key or os.getenv("OPENAI_API_KEY") or settings_key
        if not resolved_key or not resolved_key.strip():
            okitsune.error(
                "Missing OpenAI API key. Set OPENAI_API_KEY or pass api_key to the client."
            )
            raise UnauthorizedError(
                message="The api_key client option must be set either by passing api_key to the client or by setting the OPENAI_API_KEY environment variable.",
                provider="openai",
                env_var="OPENAI_API_KEY",
            )

        self._client = AsyncOpenAI(api_key=resolved_key.strip())

    async def complete(
        self,
        request: LLMRequest
    ) -> Message:

        system_prompt = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_prompt if content
        ) or None

        input_items: responses.ResponseInputParam = []

        for msg in request.messages:
            if msg.role == "system":
                continue
            if msg.role == "user":
                input_items.append(
                    responses.EasyInputMessageParam(
                        role="user",
                        content=msg.content or ""
                    )
                )
            elif msg.role == "assistant":
                input_items.append(
                    responses.EasyInputMessageParam(
                        role="assistant",
                        content=msg.content or ""
                    )
                )

                for call in msg.tool_calls or []:
                    input_items.append(
                        responses.ResponseFunctionToolCallParam(
                            arguments=json.dumps(call.args, default=str),
                            call_id=call.tool_call_id or "",
                            name=call.name,
                            type="function_call",
                        )
                    )

            elif msg.role == "tool":
                try:
                    response_payload: Any = json.loads(msg.content or "")
                except json.JSONDecodeError:
                    response_payload = {"result": msg.content or ""}

                input_items.append(
                    responses.response_input_item_param.FunctionCallOutput(
                        type="function_call_output",
                        call_id=msg.tool_call_id,
                        output=json.dumps(response_payload, default=str),
                    )
                )


        tools: list[responses.ToolParam] | Omit  = []
        for tool in request.tools or []:
            tools.append(
                responses.FunctionToolParam(
                    {
                        "async": True,
                        "name": tool.name,
                        "description": tool.description,
                        "parameters": tool.parameters,
                        "type": "function",
                        "strict": None
                    }
                )
            )

        tools = tools if request.tools else omit
        supports_temp = request.model not in ("gpt-6.3-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6-astra", "gpt-5", "gpt-5-mini", "gpt-5-nano", "o1", "o3", "o3-mini", "o4-mini")

        response = await self._client.responses.create(
            model=request.model,
            input=input_items,
            instructions=system_instruction if system_instruction else omit,
            reasoning=Reasoning(
                effort=request.effort if request.effort else "medium"
            ),
            max_output_tokens=request.max_tokens if request.max_tokens is not None else DEFAULT_MAX_TOKENS,
            max_tool_calls=request.max_tool_calls if request.max_tool_calls is not None else 3,
            parallel_tool_calls=request.paralel_tool_call if request.paralel_tool_call else False,
            tools=tools if tools else omit,
            tool_choice=request.tool_choice if request.tool_choice else omit,
            timeout=request.timeout_s if request.timeout_s is not None else 360,
            temperature=request.temperature if supports_temp and request.temperature is not None else omit
        )

        if not response.output:
            raise EmptyResponseError(
                "No choices returned",
                provider="openai"
            )

        incomplete_reason = (
        response.incomplete_details.reason if response.incomplete_details else None
    )
        if response.status == "incomplete":
            if incomplete_reason == "max_output_tokens":
                raise ResponseTruncatedError("Hit token limit")
            if incomplete_reason == "content_filter":
                raise ContentFilteredError("Blocked by content filter")

        text_parts: list[str] = []
        tool_calls_list: list[ToolCall] = []

        for item in response.output:
            if item.type == "message":
                for part in item.content:
                    if part.type == "output_text":
                        text_parts.append(part.text)
                    elif part.type == "refusal":
                        raise ContentFilteredError(f"Model refused: {part.refusal}")

            elif item.type == "function_call":
                try:
                    args = json.loads(item.arguments or "{}")
                except json.JSONDecodeError as exc:
                    raise ValueError(f"Malformed tool call: {item!r}") from exc
                if not isinstance(args, dict):
                    raise ValueError(f"Malformed tool call args: {item!r}")

                tool_calls_list.append(
                    ToolCall(
                        id=item.call_id,
                        name=item.name,
                        args=args,
                    )
                )

        content = "\n".join(text_parts) or None
        if content is None and not tool_calls_list:
            raise EmptyResponseError(
                f"No content; status={response.status}, reason={incomplete_reason}"
            )

        return Message(
            role="assistant",
            content=content,
            tool_calls=tuple(tool_calls_list),
        )

    async def generate[T: BaseModel](
        self,
        request: LLMRequest,
        output_type: type[T]
    ) -> T:

        if request.model != "gpt-6-luna":
            if request.effort is not None and request.effort not in ALLOWED_EFFORTS:
                raise InvalidRequestError(
                    f"Unsupported reasoning effort '{request.effort}' for model '{request.model}'.",
                    provider="openai"
                )

        system_prompt = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_prompt if content
        ) or None

        supports_temp = request.model not in ("gpt-6.3-astra", "gpt-6.2-astra", "gpt-6.2-sol", "gpt-6.1-sol", "gpt-6-astra", "gpt-5", "gpt-5-mini", "gpt-5-nano", "o1", "o3", "o3-mini", "o4-mini")

        response = await self._client.chat.completions.create(
            model=cast(ChatModel, request.model),
            messages=(
                cast(
                    ChatCompletionSystemMessageParam,
                    Message(
                        role="system",
                        content=system_instruction
                    ),
                ),
            *(
                cast(
                    ChatCompletionMessageParam,
                    Message(
                        role=msg.role,
                        content=msg.content
                    )
                )
                for msg in request.messages
                if msg.role != "system"
            )
        ),
            temperature=request.temperature if supports_temp and request.temperature is not None else omit,
            max_completion_tokens=request.max_tokens if request.max_tokens else DEFAULT_MAX_TOKENS, 
            frequency_penalty=request.frequency_penalty,
            reasoning_effort=cast(ReasoningEffort, request.effort)
            if request.effort is not None 
            else omit,
            timeout=request.timeout_s if request.timeout_s else 360,
            seed=request.seed,
            response_format=(
                cast(
                    ResponseFormatJSONSchema,
                    resolve_response_schema(request.response_schema),
                    )
                    if request.response_schema is not None
                    else omit
            ),
        )
        if not response.choices:
            raise LLMInvalidOutput(
                "OpenAI returned no choices.",
                provider="openai",
            )

        text = response.choices[0].message.content or ""

        return output_type.model_validate_json(text)
