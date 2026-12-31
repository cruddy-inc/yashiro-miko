from typing import Protocol, Literal, Any
from pydantic import Field, BaseModel, model_validator, ConfigDict



EFFORT = Literal["none", "low", "medium", "high", "xhigh", "max"]
TOOL_CHOICE = Literal["auto", "required", "none"]
PROVIDER = Literal["openai", "google_ai", "anthropic"]

class ToolCall(BaseModel):
    model_config = ConfigDict(populate_by_name=True)

    tool_call_id: str = Field(..., alias="id")
    name: str
    args: dict[str, Any]
    thought_signature: bytes | None = None

class Message(BaseModel, frozen=True):
    role: Literal["tool", "assistant", "system", "user"]
    content: str | None = None
    name: str | None = None
    tool_call_id: str | None = None
    tool_calls: tuple[ToolCall, ...] = ()


    @model_validator(mode="after")
    def validate_choices(self) -> "Message":

        has_valid_content = bool(self.content and self.content.strip())
        has_content_attr = self.content is not None
        has_valid_tool_call_id = bool(self.tool_call_id and self.tool_call_id.strip())

        if self.role == "tool" and not has_valid_tool_call_id:
            raise ValueError("Role 'tool' requires a non-empty 'tool_call_id'")

        if self.role != "tool" and self.tool_call_id is not None:
            raise ValueError(f"Role '{self.role}' cannot specify 'tool_call_id'")

        if self.role != "assistant" and self.tool_calls:
            raise ValueError(f"Role '{self.role}' cannot contain 'tool_calls'")


        if self.role == "tool" and not has_content_attr:
            raise ValueError("Role 'tool' requires a non-null 'content' payload")

        if self.role == "assistant" and not has_valid_content and not self.tool_calls:
            raise ValueError("Role 'assistant' requires either non-empty 'content' or at least one 'tool_call'")

        return self

    @classmethod
    def tool(cls, call: ToolCall | str, content: str) -> "Message":
        call_id = call.tool_call_id if isinstance(call, ToolCall) else call
        name = call.name if isinstance(call, ToolCall) else None
        return cls(role="tool", tool_call_id=call_id, name=name ,content=content)

class ToolSpec(BaseModel):
    name: str
    description: str
    parameters: dict[str, Any]

class LLMRequest(BaseModel):
    model: str
    messages: tuple[Message, ...] = ()
    temperature: float | None = Field(default=None, ge=0.0, le=2.0)
    max_tokens: int | None = Field(default=None, gt=0)
    frequency_penalty: float | None = Field(default=None, ge=-2.0, le=2.0)
    tools: tuple[ToolSpec, ...] | None = None
    tool_choice: TOOL_CHOICE | None = None
    max_tool_calls: int | None = Field(default=None, gt=0, le=4)
    parallel_tool_call: bool = False
    effort: EFFORT | None = None
    timeout_s: float | None = Field(default=None, gt=0)
    response_schema: BaseModel | type[BaseModel] | dict[str, Any] | None = None
    seed: int | None = None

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

class LLMBudgetExceeded(LLMError): ...
class LLMInvalidOutput(LLMError): ...
class InvalidRequestError(LLMError, ValueError): ...
class ResponseTruncatedError(LLMError): ...
class ContentFilteredError(LLMError): ...
class EmptyResponseError(LLMError): ...

class LLMProvider(Protocol):

    async def complete(
        self,
        request: LLMRequest,
    ) -> Message:
        ...

    async def generate[
        T: BaseModel
    ](
        self,
        request: LLMRequest,
        output_type: type[T],
    ) -> T:
        ...
