from typing import Protocol, Literal, Any
from pydantic import Field, BaseModel, model_validator, ConfigDict



EFFORT = Literal["none", "low", "medium", "high", "xhigh", "max"]
TOOL_CHOICE = Literal["auto", "required", "none"]


class ToolCall(BaseModel):
    model_config = ConfigDict(populate_by_name=True)

    tool_call_id: str = Field(..., alias="id")
    name: str
    args: dict[str, Any]

class Message(BaseModel):
    role: Literal["tool", "assistant", "system", "user"]
    content: str | None = None
    tool_call_id: str | None = None
    tool_calls: list[ToolCall] = Field(default_factory=list)


    @model_validator(mode="after")
    def validate_choices(self) -> "Message":
        has_valid_content = bool(self.content and self.content.strip())
        has_content_attr = self.content is not None
        has_valid_tool_call_id = bool(self.tool_call_id and self.tool_call_id.strip())

        if self.role == "tool" and not has_valid_tool_call_id:
            raise ValueError("Role 'tool' requires a non-empty 'tool_call_id'")

        if self.role != "tool" and self.tool_call_id is not None:
            raise ValueError(f"Role '{self.role}' cannot specify 'tool_call_id'")

        # 2. tool_calls constraints
        if self.role != "assistant" and self.tool_calls:
            raise ValueError(f"Role '{self.role}' cannot contain 'tool_calls'")

        # 3. Content constraints per role
        if self.role in ("user", "system") and not has_valid_content:
            raise ValueError(f"Role '{self.role}' requires non-empty text 'content'")

        if self.role == "tool" and not has_content_attr:
            raise ValueError("Role 'tool' requires a non-null 'content' payload")

        if self.role == "assistant" and not has_valid_content and not self.tool_calls:
            raise ValueError("Role 'assistant' requires either non-empty 'content' or at least one 'tool_call'")

        return self

    @classmethod
    def tool(cls, call: ToolCall | str, content: str) -> "Message":
        call_id = call.tool_call_id if isinstance(call, ToolCall) else call
        return cls(role="tool", tool_call_id=call_id, content=content)


class ProviderCapabilities(BaseModel):
    model_config = ConfigDict(frozen=True)

    supports_temperature: bool = False
    supports_reasoning_effort: bool = False
    supports_system_messages: bool = True
    supports_structured_output_native: bool = False
    supports_tools: bool = False
    supports_parallel_tool_calls: bool = False
    supports_streaming: bool = False
    allowed_tool_choice_modes: frozenset[TOOL_CHOICE] = frozenset({"auto", "none"})


class ToolSpec(BaseModel):
    name: str
    description: str
    parameters: dict[str, Any]

class LLMRequest(BaseModel):
    model: str
    messages: list[Message]
    temperature: float | None = Field(default=None, ge=0.0, le=2.0)
    max_tokens: int | None = Field(default=None, gt=0)
    top_p: float | None = Field(default=None, gt=0.0, le=1.0)
    top_k: int | None = Field(default=None, ge=1)
    frequency_penalty: float | None = Field(default=None, ge=-2.0, le=2.0)
    tools: list[ToolSpec] | None = Field(default=None)
    tool_choice: TOOL_CHOICE | dict[str, Any] | None = None
    max_tool_calls: int | None = Field(default=None, gt=0, le=4)
    effort: EFFORT | None = Field(default=None)
    timeout_s: float | None = Field(default=None, gt=0)
    seed: int | None = Field(default=None)
    response_schema: dict[str, Any] | None = None

class LLMResponsePayload(BaseModel):
    text: str | None = Field(default=None)
    structure: dict[str, Any] | None = Field(default=None)
    tool_calls: list[ToolCall] = Field(default_factory=list)

class LLMResponseLineage(BaseModel):
    provider: str
    model: str
    request_id: str | None
    latency_ms: int

class Usage(BaseModel):
    input_tokens: int = Field(ge=0)
    output_tokens: int = Field(ge=0)
    cached_tokens: int = Field(default=0, ge=0)
    reasoning_tokens: int = Field(default=0, ge=0)


class LLMResponseExecution(BaseModel):
    stop_reason: str | None = Field(default=None)
    safety_triggered: bool



class LLMResponse(BaseModel):
    payload: LLMResponsePayload
    lineage: LLMResponseLineage
    ledger: Usage
    execution: LLMResponseExecution | None = None

class LLMError(Exception):
    def __init__(
        self, 
        message: str, 
        provider: str | None = None, 
        raw_error: Exception | None = None
    ):
        super().__init__(message)
        self.provider = provider
        self.raw_error = raw_error

class LLMTimeout(LLMError):
    pass

class LLMBudgetExceeded(LLMError):
    pass

class LLMInvalidOutput(LLMError):
    pass

class InvalidRequestError(LLMError, ValueError):
    pass
class LLMProvider(Protocol):
    @property
    def capabilities(self) -> ProviderCapabilities:
        ...


    async def generate(
        self,
        request: LLMRequest,
    ) -> LLMResponse:
        ...
