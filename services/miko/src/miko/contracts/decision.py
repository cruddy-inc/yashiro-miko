from pydantic import BaseModel, Field
from enum import StrEnum

class ScamTypology(StrEnum):
    SCAM_TYPOLOGY_BANK_IMPERSONATION = "SCAM_TYPOLOGY_BANK_IMPERSONATION"
    SCAM_TYPOLOGY_INVESTMENT_SCAM = "SCAM_TYPOLOGY_INVESTMENT_SCAM"
    SCAM_TYPOLOGY_ROMANCE_SCAM = "SCAM_TYPOLOGY_ROMANCE_SCAM"
    SCAM_TYPOLOGY_INVOICE_REDIRECTION = "SCAM_TYPOLOGY_INVOICE_REDIRECTION"
    SCAM_TYPOLOGY_MULE_ACCOUNT = "SCAM_TYPOLOGY_MULE_ACCOUNT"
    SCAM_TYPOLOGY_ACCOUNT_TAKEOVER = "SCAM_TYPOLOGY_ACCOUNT_TAKEOVER"
    SCAM_TYPOLOGY_UNKNOWN = "SCAM_TYPOLOGY_UNKNOWN"
    SCAM_TYPOLOGY_NONE_DETECTED = "SCAM_TYPOLOGY_NONE_DETECTED"


class DecisionAct(StrEnum):
    DECISION_ACTION_PASS = "DECISION_ACTION_PASS"
    DECISION_ACTION_STEP_UP = "DECISION_ACTION_STEP_UP"
    DECISION_ACTION_HOLD = "DECISION_ACTION_HOLD"
    DECISION_ACTION_BLOCK = "DECISION_ACTION_BLOCK"
    DECISION_ACTION_ESCALATE_TO_ANALYST = "DECISION_ACTION_ESCALATE_TO_ANALYST"


class RiskPriority(StrEnum):
    RISK_PRIORITY_LOW = "RISK_PRIORITY_LOW"
    RISK_PRIORITY_MEDIUM = "RISK_PRIORITY_MEDIUM"
    RISK_PRIORITY_HIGH = "RISK_PRIORITY_HIGH"
    RISK_PRIORITY_CRITICAL = "RISK_PRIORITY_CRITICAL"


class MikoDecisionOutput(BaseModel):
    decision: DecisionAct
    risk_typology: list[ScamTypology]
    risk_priority: RiskPriority
    confidence: float = Field(
        ..., ge=0.0, le=100, description="Confidence score between 0 and 100"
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
