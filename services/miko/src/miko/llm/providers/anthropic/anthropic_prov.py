from anthropic import AsyncAnthropic, omit, Omit, transform_schema
from miko.core.settings import Settings
from miko.llm.base import (
    LLMProvider,
    LLMRequest,
    LLMResponse,
    Usage,
    ProviderCapabilities,
    InvalidRequestError,
    LLMResponsePayload,
    LLMResponseLineage,
    ToolCall,
    LLMResponseExecution
)
import os
from anthropic.types import (
    MessageParam,
    OutputConfigParam,
    JSONOutputFormatParam,
    ToolParam,
    TextBlock,
    ToolUseBlock,
)
from miko.llm.providers.anthropic.anthropic_def import (
    _map_tool_choice,
    is_anthropic_effort,
    _map_role_choice
)
from miko.llm.providers.anthropic.anthropic_schema import ToolResult
import json
import time
from asyncio import run
from miko.llm.prompts.scam_inspector import MIKO_SCAM_INSPECTOR_SYSTEM_PROMPT


setting = Settings()

ALLOWED_ROLES: set[str] = {"user", "system", "assistant", "tool"}

DEFAULT_MAX_TOKENS = 2048
DEFAULT_THINKING_MAX_TOKENS = 8192

class AnthropicProvider(LLMProvider):
    def __init__(self, api_key: str | None = None) -> None:

        setting_key = (
            setting.ANTHROPIC_API_KEY.get_secret_value()
            if setting.ANTHROPIC_API_KEY
            else None
        )
        resolved_key = api_key or os.getenv("ANTHROPIC_API_KEY") or setting_key

        client = AsyncAnthropic(api_key=resolved_key)

        self.client = client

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
    def capabilities(self):
        return self._CAPABILITIES 
    # About the models... I don't think I need here the capabilties cuz I will not make a "support temperature" with regex
    # for models that are clearly outdated.

    async def generate(
        self,
        request: LLMRequest,
    ) -> LLMResponse:

        if request.max_tokens is not None:
            if request.max_tokens < 1:
                raise InvalidRequestError(
                    f"The parameter 'max_tokens' must be equal or bigger than 1, not '{request.max_tokens}'",
                    provider="anthropic",
                )
            max_tokens = request.max_tokens
        elif request.effort and request.effort != "none":
            max_tokens = request.max_tokens
        else:
            max_tokens = DEFAULT_MAX_TOKENS

        for msg in request.messages:
            if msg.role not in ALLOWED_ROLES:
                raise InvalidRequestError(
                    f"The role: '{msg.role}' is not supported by the anthropic provider"
                    f" the only avaliable roles are: {ALLOWED_ROLES}"
                )


        tool_choice = _map_tool_choice(
            request.tool_choice, has_tools=bool(request.tools)
        )

        messages: list[MessageParam] = [_map_role_choice(
            role=msg.role,
            text=msg.content,
            tool_calls=msg.tool_calls,
            tool_result= [
                ToolResult(
                    tool_call_id=msg.tool_call_id,
                    content=msg.content,
                )
            ]
            if msg.role == "tool"
            else None
        )
        for msg in request.messages
        if msg.role != "system"
    ]
        tools: list[ToolParam] | Omit = (
            [
                ToolParam(
                    name=tool.name,
                    description=tool.description or "",
                    input_schema=tool.parameters
                )
                for tool in request.tools
            ]
            if request.tools
            else omit
        )

        for msg in request.messages:
            if msg.role == "system":
                system_instruction = msg.content
                break

        if request.temperature is not None:
            raise InvalidRequestError(
                "Frontier Claude models (Opus 4.7+, Sonnet 5+, Fable 5+) do not support temperature."
            )

        time_start = time.perf_counter_ns()
        response = await self.client.messages.create(
            max_tokens=(max_tokens if max_tokens is not None else DEFAULT_MAX_TOKENS),
            messages=messages,
            model=request.model,
            output_config=(
                OutputConfigParam(
                    effort=(
                        request.effort if is_anthropic_effort(request.effort) else None
                    ),
                    format=JSONOutputFormatParam(
                        schema=transform_schema(request.response_schema),
                        type="json_schema",
                    ),
                )
                if request.effort is not None and request.response_schema is not None
                else omit
            ),
            system=system_instruction if system_instruction else omit,
            stream=False,
            tool_choice=tool_choice,
            tools=tools,
            timeout=request.timeout_s
        )
        time_finish = round((time.perf_counter_ns() - time_start) / 1_000_000)

        text_parts = [
            msg.text
            for msg in response.content
            if isinstance(msg, TextBlock)
        ]

        raw_text = "".join(text_parts)


        structure = (
            json.loads(raw_text)
            if raw_text and request.response_schema is not None
            else None
        )


        text=(
            raw_text
            if text_parts and request.response_schema is None
            else None
        )

        return LLMResponse(
            payload=LLMResponsePayload(
                text=text,
                structure=structure,
                tool_calls=[
                    ToolCall(
                        id=fc.id,
                        name=fc.name,
                        args=fc.input,
                    )
                    for fc in response.content
                    if isinstance(fc, ToolUseBlock)
                ]
            ),
            lineage=LLMResponseLineage(
                provider="anthropic",
                model=response.model,
                request_id=response.id,
                latency_ms=time_finish
            ),
            ledger=Usage(
                input_tokens=(response.usage.input_tokens or 0) if response.usage is not None else 0,
                output_tokens=(response.usage.output_tokens or 0) if response.usage is not None else 0,
                cached_tokens=(response.usage.cache_read_input_tokens or 0) if response.usage is not None else 0,
                reasoning_tokens=(response.usage.output_tokens_details.thinking_tokens or 0) if response.usage is not None and response.usage.output_tokens_details is not None else 0 
            ),
            execution=LLMResponseExecution(
                stop_reason=response.stop_reason if response is not None else None,
                safety_triggered=(response.stop_reason == "refusal") if response is not None else False
            )
        )