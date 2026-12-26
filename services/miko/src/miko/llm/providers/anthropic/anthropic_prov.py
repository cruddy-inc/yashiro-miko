from anthropic import AsyncAnthropic, omit, Omit, transform_schema
from miko.core.settings import Settings
from miko.llm.base import (
    LLMProvider,
    LLMRequest,
    InvalidRequestError,
    Message,
    EmptyResponseError,
    ResponseTruncatedError,
    ContentFilteredError,
    ToolCall
)
import os
from anthropic.types import (
    MessageParam,
    OutputConfigParam,
    JSONOutputFormatParam,
    TextBlock,
    ToolUnionParam,
    ToolParam,
    ToolChoiceParam
)
from miko.llm.providers.anthropic.anthropic_def import (
    is_anthropic_effort,
    _map_role_choice,
    _map_tool_choice
)
from miko.llm.providers.anthropic.anthropic_schema import ToolResult
from pydantic import BaseModel
from miko.core.decorators.retry import retry_on_api_errors

setting = Settings()

ALLOWED_ROLES: set[str] = {"user", "system", "assistant", "tool"}

DEFAULT_MAX_TOKENS = 4096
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

    @retry_on_api_errors(max_attempts=2, delay=0.5, max_delay=2)
    async def complete(
        self,
        request: LLMRequest
    ) -> Message:

        if request.max_tokens is not None:
            if request.max_tokens < 1:
                raise InvalidRequestError(
                    f"The parameter 'max_tokens' must be equal or bigger than 1, not '{request.max_tokens}'",
                    provider="anthropic",
                )
            max_tokens = request.max_tokens
        elif request.effort and request.effort != "none":
            max_tokens = DEFAULT_THINKING_MAX_TOKENS
        else:
            max_tokens = DEFAULT_MAX_TOKENS

        for msg in request.messages:
            if msg.role not in ALLOWED_ROLES:
                raise InvalidRequestError(
                    f"The role: '{msg.role}' is not supported by the anthropic provider"
                    f" the only avaliable roles are: {ALLOWED_ROLES}"
                )

        system_prompt = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_prompt if content
        ) or omit

        messages: list[MessageParam] = []

        for msg in request.messages:
            if msg.role=="system":
                continue

            messages.extend(
                _map_role_choice(
                    role=msg.role,
                    text=msg.content,
                    tool_calls=list(msg.tool_calls),
                    tool_result=[
                        ToolResult(
                            tool_call_id=msg.tool_call_id,
                            content=msg.content,
                        )
                    ]
                    if msg.role == "tool"
                    else None,
                )
            )

        tools: list[ToolUnionParam] | Omit = (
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

        tool_choice: ToolChoiceParam | Omit = _map_tool_choice(
            tool_choice=request.tool_choice,
            has_tools=bool(request.tools)
        ) 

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
                    )
                    if request.response_schema is not None
                    else None,
                )
            )
            if is_anthropic_effort(request.effort)
            or request.response_schema is not None
            else omit,
            tools=tools if tools else omit,
            tool_choice=tool_choice,
            system=system_instruction if system_instruction else omit,
            stream=False,
            timeout=request.timeout_s if request.timeout_s is not None else 360,
        )

        if not response.content:
            raise EmptyResponseError(
                "No content blocks returned",
                provider="anthropic",
            )

        if response.stop_reason == "max_tokens":
            raise ResponseTruncatedError("Hit token limit")

        if response.stop_reason == "refusal":
            raise ContentFilteredError(
                "Claude refused the request"
            )

        if response.stop_reason == "model_context_window_exceeded":
            raise ResponseTruncatedError(
                "Model context window exceeded"
            )

        text_parts: list[str] = []
        tool_calls_list: list[ToolCall] = []

        for item in response.content:
            if item.type == "text":
                text_parts.append(item.text)

            elif item.type == "tool_use":
                tool_calls_list.append(
                    ToolCall(
                        id=item.id,
                        name=item.name,
                        args=item.input,
                    )
                )

        content = "\n".join(text_parts) or None

        if content is None and not tool_calls_list:
            raise EmptyResponseError(
                "No text or tool calls returned",
                provider="anthropic",
            )

        return Message(
            role="assistant",
            content=content,
            tool_calls=tuple(tool_calls_list),
        )

    @retry_on_api_errors(max_attempts=2, delay=0.5, max_delay=2)
    async def generate[T: BaseModel](
        self,
        request: LLMRequest,
        output_type: type[T]
    ) -> T:

        if request.max_tokens is not None:
            if request.max_tokens < 1:
                raise InvalidRequestError(
                    f"The parameter 'max_tokens' must be equal or bigger than 1, not '{request.max_tokens}'",
                    provider="anthropic",
                )
            max_tokens = request.max_tokens
        elif request.effort and request.effort != "none":
            max_tokens = DEFAULT_THINKING_MAX_TOKENS
        else:
            max_tokens = DEFAULT_MAX_TOKENS

        for msg in request.messages:
            if msg.role not in ALLOWED_ROLES:
                raise InvalidRequestError(
                    f"The role: '{msg.role}' is not supported by the anthropic provider"
                    f" the only avaliable roles are: {ALLOWED_ROLES}"
                )

        messages: list[MessageParam] = []

        for msg in request.messages:
            if msg.role == "system":
                continue

            messages.extend(
                _map_role_choice(
                    role=msg.role,
                    text=msg.content,
                )
            )

        system_prompt = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_prompt if content
        ) or omit

        

        response = await self.client.messages.create(
            max_tokens=max_tokens if max_tokens is not None else DEFAULT_MAX_TOKENS,
            messages=messages,
            model=request.model,
            output_config=(
                OutputConfigParam(
                    effort=(
                        request.effort if is_anthropic_effort(request.effort) else None
                    ),
                    format=JSONOutputFormatParam(
                        schema=transform_schema(output_type),
                        type="json_schema",
                    ),
                )
            ),
            system=system_instruction if system_instruction else omit,
            stream=False,
            timeout=request.timeout_s if request.timeout_s is not None else 360,
        )

        if not response.content:
            raise EmptyResponseError(
                "No content blocks returned",
                provider="anthropic",
            )

        if response.stop_reason == "max_tokens":
            raise ResponseTruncatedError("Hit token limit")

        if response.stop_reason == "refusal":
            raise ContentFilteredError(
                "Claude refused the request"
            )

        if response.stop_reason == "model_context_window_exceeded":
            raise ResponseTruncatedError(
                "Model context window exceeded"
            )

        text = "".join(
            msg.text
            for msg in response.content
            if isinstance(msg, TextBlock)
        )

        if not text:
            raise EmptyResponseError(
                "No structured output returned",
                provider="anthropic",
            )

        return output_type.model_validate_json(text)