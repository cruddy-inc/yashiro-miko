from miko.llm.base import (
    LLMResponse,
    LLMRequest,
    LLMProvider,
    LLMResponsePayload,
    LLMResponseLineage,
    Usage,
    LLMResponseExecution,
    ToolCall,
    ProviderCapabilities
)
from miko.core.settings import Settings
from google import genai
from google.genai import types
import os
from miko.core.logging.logger import get_logger
from miko.core.logging.errors import UnauthorizedError
import time
from pydantic import BaseModel

settings = Settings()
okitsune = get_logger("llm.google_ai")


SCAM_INSPECTOR_SAFETY = [
    types.SafetySetting(
        category=types.HarmCategory.HARM_CATEGORY_DANGEROUS_CONTENT,
        threshold=types.HarmBlockThreshold.OFF,
    ),
    types.SafetySetting(
        category=types.HarmCategory.HARM_CATEGORY_HATE_SPEECH,
        threshold=types.HarmBlockThreshold.OFF,
    ),
    types.SafetySetting(
        category=types.HarmCategory.HARM_CATEGORY_HARASSMENT,
        threshold=types.HarmBlockThreshold.OFF,
    ),
    types.SafetySetting(
        category=types.HarmCategory.HARM_CATEGORY_SEXUALLY_EXPLICIT,
        threshold=types.HarmBlockThreshold.OFF,
    ),
]

SAFETY_FINISH_REASONS = {
    types.FinishReason.SAFETY,
    types.FinishReason.PROHIBITED_CONTENT,
    types.FinishReason.BLOCKLIST,
    types.FinishReason.SPII,
    types.FinishReason.IMAGE_SAFETY,
}


class GoogleAIProvider(LLMProvider):
    def __init__(
        self,
        api_key: str | None = None,
    ) -> None:

        settings_key = (
            settings.GOOGLE_AI_API_KEY.get_secret_value()
            if settings.GOOGLE_AI_API_KEY is not None
            else None
        )

        resolved_key = api_key or os.getenv("GOOGLE_AI_API_KEY") or settings_key
        if resolved_key is None or not resolved_key.strip:
            okitsune.error(
                "Missing GoogleAI API key. Set GOOGLE_AI_API_KEY or pass api_key to the client."
            )
            raise UnauthorizedError(
                message="The api_key client option must be set either by passing api_key to the client or by setting the GOOGLE_AI_API_KEY environment variable.",
                provider="google_ai",
                env_var="GOOGLE_AI_API_KEY",
            )

        self.client =genai.Client(api_key=resolved_key)

    _CAPABILITIES = ProviderCapabilities(
        supports_temperature=True,
        supports_reasoning_effort=True,
        supports_system_messages=True,
        supports_structured_output_native=True,
        supports_tools=True,
        supports_parallel_tool_calls=True,
        supports_streaming=True,
        allowed_tool_choice_modes=frozenset({"auto", "none", "required"}),
    )

    @property
    def capabilities(self) -> ProviderCapabilities:
        return self._CAPABILITIES


    async def generate(
        self, 
        request: LLMRequest
    ) -> LLMResponse:

        user_content = [msg.content for msg in request.messages if msg.role=="user" and msg.content and msg.content.strip()]
        system_content = [msg.content for msg in request.messages if msg.role == "system"]
        
        time_start = time.perf_counter_ns()
        response =  self.client.models.generate_content(
            model=request.model,
            contents=user_content,
            
            config=types.GenerateContentConfig(
                system_instruction= system_content if system_content else None,
                tools=[types.Tool(
                    function_declarations=[
                        types.FunctionDeclaration(**tool.model_dump()) for tool in request.tools
                        ],
                    code_execution=types.ToolCodeExecution()
                    )
                ]
                if request is not None and request.tools is not None
                else None,

                max_output_tokens=request.max_tokens,
                temperature=request.temperature,
                top_p=request.top_p,
                top_k=request.top_k,
                seed=request.seed,
                frequency_penalty=request.frequency_penalty,
                response_mime_type="application/json" if request.response_schema is not None else None,
                response_schema=request.response_schema,
            )
        )

        time_finish = round((time.perf_counter_ns() - time_start) / 1_000_000)
        usage = response.usage_metadata
        raw_func_call = response.function_calls if response is not None else None
        return LLMResponse(
            payload=LLMResponsePayload(
                text=(
                    response.text 
                    if request.response_schema is None and not raw_func_call 
                    else None
                ),
                structure= (
                    response.parsed.model_dump() 
                    if isinstance(response.parsed, BaseModel) 
                    else response.parsed
                    if isinstance(response.parsed, dict)
                    else None
                ),
                tool_calls=[
                    ToolCall(
                        id=fc.id or "",
                        name=fc.name or "",
                        args=fc.args or {},
                    )
                    for fc in (raw_func_call or [])
                ]
            ),
            lineage=LLMResponseLineage(
                provider="google_ai",
                model=request.model,
                request_id=response.response_id if response is not None else None,
                latency_ms=time_finish
            ),
            ledger=Usage(
                input_tokens=(
                    (usage.prompt_token_count or 0)
                    + (usage.tool_use_prompt_token_count or 0)
                ) if usage else 0,
                output_tokens=(
                    (usage.candidates_token_count or 0)
                    + (usage.thoughts_token_count or 0)
                ) if usage else 0,
                cached_tokens=(usage.cached_content_token_count or 0) if usage else 0,
                reasoning_tokens=(usage.thoughts_token_count or 0) if usage else 0,
            ),
            execution=LLMResponseExecution(
                stop_reason=response.candidates[0].finish_reason.value if response is not None and response.candidates is not None and response.candidates[0].finish_reason is not None else None,
                safety_triggered= bool(
                    response is not None
                    and (
                        (
                            response.prompt_feedback is not None
                            and response.prompt_feedback.block_reason is not None
                        ) or
                        (
                            bool(response.candidates)
                            and response.candidates[0].finish_reason in SAFETY_FINISH_REASONS
                        )

                    )

                )
            )
        )
