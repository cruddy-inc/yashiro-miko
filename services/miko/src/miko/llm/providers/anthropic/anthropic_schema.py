from pydantic import BaseModel

class ToolResult(BaseModel):
    tool_call_id: str | None
    content: str | None
    is_error: bool = False