from openai import AsyncOpenAI, omit
from miko.llm.base import (
    LLMProvider, 
    LLMRequest, 
    LLMResponse, 
    LLMResponsePayload, 
    LLMResponseLineage, 
    Usage, 
    LLMResponseExecution,
    ToolCall,
    LLMInvalidOutput,
    ProviderCapabilities,
    InvalidRequestError,
    Message
)

import os
from miko.core.logging.logger import get_logger
from miko.core.logging.errors import UnauthorizedError
from miko.core.settings import Settings
import time

from typing import cast
from openai.types.chat import (
    ChatCompletionMessageParam,
    ChatCompletionToolChoiceOptionParam,
    ChatCompletionToolParam
)
from openai.types.shared_params import (
    ReasoningEffort,
    ChatModel,
    ResponseFormatJSONSchema
)
import json
from miko.llm.providers.openai.def_schemas import resolve_response_schema
from pydantic import (
    BaseModel,
    ValidationError
)
from miko.llm.prompts.scam_inspector import MIKO_SCAM_INSPECTOR_SYSTEM_PROMPT

settings = Settings()
okitsune = get_logger("llm.openai")
ALLOWED_EFFORTS: set[str] = {"low", "medium'", "high", "xhigh", "max"} 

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

    _CAPABILITIES = ProviderCapabilities(
        supports_temperature=False,
        supports_reasoning_effort=True,
        supports_system_messages=True,
        supports_structured_output_native=True,
        supports_tools=True,
        supports_parallel_tool_calls=True,
        supports_streaming=True,
    )

    @property
    def capabilities(self) -> ProviderCapabilities:
        return self._CAPABILITIES

    async def generate(
        self,
        request: LLMRequest,
    ) -> LLMResponse:

        if request.effort is not None and request.effort not in ALLOWED_EFFORTS:
            raise InvalidRequestError(
                 f"Unsupported reasoning effort '{request.effort}' for model '{request.model}'.",
                 provider="openai"
            )

        if not self.capabilities.supports_temperature:
            for param in ("temperature", "top_p", "top_k", "logprobs", "top_logprobs"):
                if getattr(request, param, None) is not None:
                    raise InvalidRequestError(
                        f"Model: '{request.model}' doesn't support the parameter 'temperature'",
                        provider="openai"
                    )

        time_start = time.perf_counter_ns()

        for msg in request.messages:
            if msg.role == "system":
                system_instruction = msg.content

        response = await self._client.chat.completions.create(
            model=cast(ChatModel, request.model),
            messages=[
                cast(
                    ChatCompletionMessageParam,
                    Message(
                        role="system",
                        content=system_instruction
                    ),
                ),
            *[
                cast(
                    ChatCompletionMessageParam,
                    Message(
                        role=msg.role,
                        content=msg.content
                    )
                )
                for msg in request.messages
                if msg.role != "system"
            ]
        ],
            temperature=request.temperature,
            max_completion_tokens=request.max_tokens, 
            top_p=request.top_p,
            frequency_penalty=request.frequency_penalty,
            tools=[
                cast(
                    ChatCompletionToolParam,
                {
                    "type": "function",
                    "function": {
                        "name": tool.name,
                        "description": tool.description,
                        "parameters": tool.parameters,
                    },
                }
            )
                for tool in request.tools
            ] 
            if request.tools is not None
            else omit,
            tool_choice=cast(ChatCompletionToolChoiceOptionParam, request.tool_choice)
            if request.tool_choice is not None
            else omit,
            reasoning_effort=cast(ReasoningEffort, request.effort)
            if request.effort is not None 
            else omit,
            timeout=request.timeout_s,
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

        try:
            message = response.choices[0].message
            content = message.content

            structure = None

            if request.response_schema is not None and content is not None:
                parsed_data = json.loads(content)

                if (
                    isinstance(request.response_schema, type)
                    and issubclass(request.response_schema, BaseModel)
                ):
                    validated_data = request.response_schema.model_validate(
                        parsed_data
                    )
                    structure = validated_data.model_dump()
                else:
                    structure = parsed_data

            time_to_finish = round(
                (time.perf_counter_ns() - time_start) / 1_000_000
            )

            return LLMResponse(
                payload=LLMResponsePayload(
                    text=content,
                    structure=structure,
                    tool_calls=[
                        ToolCall(
                            id=tc.id,
                            name=tc.function.name,
                            args=json.loads(tc.function.arguments or "{}"),
                        )
                        for tc in (message.tool_calls or [])
                        if tc.type == "function"
                    ],
                ),
                lineage=LLMResponseLineage(
                    provider="openai",
                    model=response.model,
                    request_id=response.id,
                    latency_ms=time_to_finish,
                ),
                ledger=Usage(
                    input_tokens=response.usage.prompt_tokens if response.usage else 0,
                    output_tokens=response.usage.completion_tokens if response.usage else 0,
                    cached_tokens=(
                        response.usage.prompt_tokens_details.cached_tokens
                        if response.usage
                        and response.usage.prompt_tokens_details
                        and response.usage.prompt_tokens_details.cached_tokens is not None
                        else 0
                    ),
                    reasoning_tokens=(
                        response.usage.completion_tokens_details.reasoning_tokens
                        if response.usage
                        and response.usage.completion_tokens_details
                        and response.usage.completion_tokens_details.reasoning_tokens is not None
                        else 0
                    ),
                ),
                execution=LLMResponseExecution(
                    stop_reason=response.choices[0].finish_reason or "unknown",
                    safety_triggered=bool(message.refusal),
                ),
            )

        except (json.JSONDecodeError, ValidationError, TypeError, ValueError) as exc:
            raise LLMInvalidOutput(
                "Invalid structured output from OpenAI.",
                provider="openai",
                raw_error=exc,
            ) from exc

