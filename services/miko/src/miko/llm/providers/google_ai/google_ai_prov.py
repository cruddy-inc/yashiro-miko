from typing import cast

from miko.llm.base import (
    LLMRequest,
    LLMProvider,
    Message,
    ToolCall,
    EmptyResponseError,
    ResponseTruncatedError,
    ContentFilteredError
)
from miko.core.settings import Settings
from google import genai
from google.genai import types
import os
from miko.core.logging.logger import get_logger
from miko.core.logging.errors import UnauthorizedError
from pydantic import BaseModel
import json
from miko.core.decorators.retry import retry_on_api_errors


settings = Settings()
okitsune = get_logger("llm.google_ai")
DEFAULT_MAX_TOKENS = 4096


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


    @retry_on_api_errors(max_attempts=3, delay=0.5, max_delay=3)
    async def complete(
        self,
        request: LLMRequest
    ) -> Message:
        system_prompt = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_prompt if content
        ) or None

        contents: list[genai.types.Content] = []

        call_names: dict[str, str] = {}
        for msg in request.messages:
            if msg.role == "system":
                continue

            if msg.role == "user":
                contents.append(genai.types.Content(
                    parts=[genai.types.Part(text= msg.content or "")],
                    role="user"
                ))

            elif msg.role == "assistant":
                parts: list[genai.types.Part] = []
                if msg.content:
                    parts.append(genai.types.Part(text=msg.content))
                for call in msg.tool_calls:
                    if call.tool_call_id:
                        call_names[call.tool_call_id] = call.name
                    parts.append(genai.types.Part(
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

            elif msg.role == "tool":
                name = call_names.get(msg.tool_call_id or "")

                response_payload: object
                try:
                    response_payload = json.loads(msg.content or "")
                except json.JSONDecodeError:
                    response_payload = {"result": msg.content or ""}

                if not isinstance(response_payload, dict):
                    response_payload = {"result": response_payload}
                contents.append(
                    genai.types.Content(
                        role="user",
                        parts=[
                            genai.types.Part(
                                function_response=genai.types.FunctionResponse(
                                    id=msg.tool_call_id,
                                    name=name,
                                    response=response_payload,
                                )
                            )
                        ],
                    )
                )

        response = await self.client.aio.models.generate_content(
            model=request.model,
            contents=contents,
            config=genai.types.GenerateContentConfig(
                system_instruction=system_instruction,
                temperature=request.temperature if request.temperature is not None else None,
                max_output_tokens=request.max_tokens if request.max_tokens is not None else DEFAULT_MAX_TOKENS,
                frequency_penalty=request.frequency_penalty,
                tools=[
                    genai.types.Tool(
                        function_declarations=[
                            genai.types.FunctionDeclaration(
                                description=tool.description,
                                name=tool.name,
                                parameters=cast(genai.types.Schema, tool.parameters)
                            )
                            for tool in request.tools
                        ]
                    )
                ] if request.tools else None,
                automatic_function_calling= genai.types.AutomaticFunctionCallingConfig(
                    disable=True,
                    maximum_remote_calls=request.max_tool_calls if request.max_tool_calls else 3,
                ),
                seed=request.seed,
            ),
        )

        if not response.candidates:
            raise EmptyResponseError(
                "No candidates returned",
                provider="google_ai"
            )
        
        candidate = response.candidates[0]
        
        if candidate.finish_reason == genai.types.FinishReason.MAX_TOKENS:
            raise ResponseTruncatedError("Hit token limit")
        if candidate.finish_reason == genai.types.FinishReason.SAFETY:
            raise ContentFilteredError("Blocked by content filter")
        if candidate.finish_reason == genai.types.FinishReason.MALFORMED_FUNCTION_CALL:
            raise ValueError(f"Malformed tool call: {candidate!r}")

        text_parts: list[str] = []
        tool_calls: list[ToolCall] = []
        used_call_ids = {
            call.tool_call_id
            for msg in request.messages
            for call in msg.tool_calls
        }
        next_call_index = 0
        if candidate.content:
            for part in candidate.content.parts or []:
                part_text = getattr(part, "text", None)
                if part_text and not getattr(part, "thought", False):
                    text_parts.append(part_text)
                function_call = getattr(part, "function_call", None)
                if function_call is not None:
                    while f"call_{next_call_index}" in used_call_ids:
                        next_call_index += 1
                    call_id = f"call_{next_call_index}"
                    used_call_ids.add(call_id)
                    next_call_index += 1
                    tool_calls.append(ToolCall(
                        id=call_id,
                        name=function_call.name,
                        args=dict(function_call.args or {}),
                        thought_signature=getattr(part, "thought_signature", None),
                    ))
        content = "".join(text_parts) or None
        if content is None and not tool_calls:
            raise EmptyResponseError(f"No content; finish_reason={candidate.finish_reason}")

        return Message(
                role="assistant",
                content=content,
                tool_calls=tuple(tool_calls),
            )




    @retry_on_api_errors(max_attempts=2, delay=0.5, max_delay=2)
    async def generate[T: BaseModel](
        self, 
        request: LLMRequest,
        output_type: type[T]
    ) -> T:

        user_content = [msg.content for msg in request.messages if msg.role=="user" and msg.content and msg.content.strip()]
        user_prompt = "\n\n".join(
            content for content in user_content if content
        )

        system_content = [msg.content for msg in request.messages if msg.role == "system"]
        system_instruction = "\n\n".join(
            content for content in system_content if content
        ) or None

        response = await self.client.aio.models.generate_content(
            model=request.model,
            contents=user_prompt,
            
            config=types.GenerateContentConfig(
                system_instruction= system_instruction,
                max_output_tokens=request.max_tokens,
                temperature=request.temperature,
                seed=request.seed,
                frequency_penalty=request.frequency_penalty,
                response_mime_type="application/json" if request.response_schema is not None else None,
                response_schema=request.response_schema,
            )
        )

        text = response.text or ""

        return output_type.model_validate_json(text)
