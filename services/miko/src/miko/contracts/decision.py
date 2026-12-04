from pydantic import BaseModel, Field
from enum import StrEnum


class ScamTypology(StrEnum):
    BANK_IMPERSONATION = "BANK_IMPERSONATION"
    INVESTMENT_SCAM = "INVESTMENT_SCAM"
    ROMANCE_SCAM = "ROMANCE_SCAM"
    INVOICE_REDIRECTION = "INVOICE_REDIRECTION"
    MULE_ACCOUNT = "MULE_ACCOUNT"
    ACCOUNT_TAKEOVER = "ACCOUNT_TAKEOVER"
    UNKNOWN = "UNKNOWN"
    NONE_DETECTED = "NONE_DETECTED"


class DecisionAct(StrEnum):
    ABSTAIN = "ABSTAIN"  # This is the abstain option - which means that the model doesn't see a reason to escalate.
    STEP_UP = "STEP_UP"
    HOLD = "HOLD"
    BLOCK = "BLOCK"



class RiskPriority(StrEnum):
    LOW = "LOW"
    MEDIUM = "MEDIUM"
    HIGH = "HIGH"
    CRITICAL = "CRITICAL"


class FraudLikelihood(StrEnum):
    VERY_UNLIKELY = "VERY_UNLIKELY"
    UNLIKELY = "UNLIKELY"
    UNCERTAIN = "UNCERTAIN"
    LIKELY = "LIKELY"
    VERY_LIKELY = "VERY_LIKELY"


class Assesment(BaseModel):
    decision: DecisionAct = Field(
        ...,
        description=(
            "ABSTAIN: No extra risk seen. "
            "STEP_UP: Moderate risk, add friction. "
            "HOLD: Strong risk, open analyst case. "
            "BLOCK: Certain scam, halt payment."
        )
    )
    risk_typology: list[ScamTypology]
    risk_priority: RiskPriority
    fraud_likehood: FraudLikelihood = Field(
        ...,
        description=(
            "Confidence level in the assessment. Mark UNCERTAIN if data is ambiguous or contradictory."
        )
    )
    degraded: bool = Field(
        default=False,
        description="Set to true if fallback logic was triggered due to execution or validation failure."
    )

class MikoDecisionOutput(BaseModel):
    assesment: Assesment = Field(
        ...,
        description="Structured risk evaluation of the payment case"
    )

    explanation_message: str = Field(
        ..., description="Explanation of the AI for the message of the decision made"
    )
    source_of_playbook: list[str] = Field(
        ..., description="List of sources of the playbooks used to make the decision"
    )
    extracted_evidence: list[str] = Field(
        ...,
        description="List of extracted pieces of strings from the playbooks used to make the decision",
    )
    recommendation_for_analyst: list[str] = Field(
        ...,
        description="List of recommendations for the analyst to take after reading the full decision output",
    )
