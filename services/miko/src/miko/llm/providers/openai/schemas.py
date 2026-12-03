from typing import Literal
from pydantic import BaseModel, ConfigDict, Field

RISK_LEVEL = Literal["low", "medium", "high"]
RECOMMENDATION = Literal["allow", "review", "escalate"]


class LLMRequestResponseSchema(BaseModel):
    model_config = ConfigDict(extra="forbid", strict=True)

    risk_level: RISK_LEVEL
    confidence: float = Field(ge=0.0, le=1.0)
    indicators: list[str]
    recommendation: RECOMMENDATION
