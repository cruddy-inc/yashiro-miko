from google.protobuf import duration_pb2 as _duration_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from typing import ClassVar as _ClassVar, Iterable as _Iterable, Mapping as _Mapping, Optional as _Optional, Union as _Union

ABSTAIN: DecisionAction
ACCOUNT_TAKEOVER: ScamTypology
BANK_IMPERSONATION: ScamTypology
BLOCK: DecisionAction
CONTRADICTORY_DATA: ScamTypology
CRITICAL: RiskPriority
DECISION_ACTION_UNSPECIFIED: DecisionAction
DESCRIPTOR: _descriptor.FileDescriptor
DIRECT_PROMPT_INJECTION: ScamTypology
FRAUD_LIKELIHOOD_UNSPECIFIED: FraudLikelihood
HIGH: RiskPriority
HOLD: DecisionAction
IDENTITY_THEFT: ScamTypology
INDIRECT_PROMPT_INJECTION: ScamTypology
INVESTMENT_SCAM: ScamTypology
INVOICE_REDIRECTION: ScamTypology
LIKELY: FraudLikelihood
LOW: RiskPriority
MEDIUM: RiskPriority
MULE_ACCOUNT: ScamTypology
PASS: DecisionAction
PROMPT_INJECTION: ScamTypology
RAPID_DRAINAGE: ScamTypology
RISK_PRIORITY_UNSPECIFIED: RiskPriority
ROMANCE_SCAM: ScamTypology
SCAM_TYPOLOGY_UNSPECIFIED: ScamTypology
STEP_UP: DecisionAction
SUSPICIOUS_FOREIGN_JURISDICTION: ScamTypology
UNCERTAIN: FraudLikelihood
UNKNOWN: ScamTypology
UNLIKELY: FraudLikelihood
VERY_LIKELY: FraudLikelihood
VERY_UNLIKELY: FraudLikelihood

class Assessment(_message.Message):
    __slots__ = ["decision", "degraded", "likelihood", "risk_priority", "scam_typology"]
    DECISION_FIELD_NUMBER: _ClassVar[int]
    DEGRADED_FIELD_NUMBER: _ClassVar[int]
    LIKELIHOOD_FIELD_NUMBER: _ClassVar[int]
    RISK_PRIORITY_FIELD_NUMBER: _ClassVar[int]
    SCAM_TYPOLOGY_FIELD_NUMBER: _ClassVar[int]
    decision: DecisionAction
    degraded: bool
    likelihood: FraudLikelihood
    risk_priority: RiskPriority
    scam_typology: _containers.RepeatedScalarFieldContainer[ScamTypology]
    def __init__(self, decision: _Optional[_Union[DecisionAction, str]] = ..., scam_typology: _Optional[_Iterable[_Union[ScamTypology, str]]] = ..., risk_priority: _Optional[_Union[RiskPriority, str]] = ..., likelihood: _Optional[_Union[FraudLikelihood, str]] = ..., degraded: bool = ...) -> None: ...

class CasesClosed(_message.Message):
    __slots__ = ["miko_decision", "yaotose_decision"]
    MIKO_DECISION_FIELD_NUMBER: _ClassVar[int]
    YAOTOSE_DECISION_FIELD_NUMBER: _ClassVar[int]
    miko_decision: MikoDecision
    yaotose_decision: YaotoseDecision
    def __init__(self, miko_decision: _Optional[_Union[MikoDecision, _Mapping]] = ..., yaotose_decision: _Optional[_Union[YaotoseDecision, _Mapping]] = ...) -> None: ...

class LLMInfo(_message.Message):
    __slots__ = ["model", "model_version", "prompt_version", "provider"]
    MODEL_FIELD_NUMBER: _ClassVar[int]
    MODEL_VERSION_FIELD_NUMBER: _ClassVar[int]
    PROMPT_VERSION_FIELD_NUMBER: _ClassVar[int]
    PROVIDER_FIELD_NUMBER: _ClassVar[int]
    model: str
    model_version: str
    prompt_version: str
    provider: str
    def __init__(self, provider: _Optional[str] = ..., model: _Optional[str] = ..., model_version: _Optional[str] = ..., prompt_version: _Optional[str] = ...) -> None: ...

class MikoDecision(_message.Message):
    __slots__ = ["assessment", "case_id", "decided_at", "explanation_message", "extracted_evidence", "model_info", "payee_iban_ciphertext", "payee_iban_hash", "payer_iban_ciphertext", "payer_iban_hash", "processing_duration", "recommendations_for_analyst", "source_of_playbook", "tenant_id"]
    ASSESSMENT_FIELD_NUMBER: _ClassVar[int]
    CASE_ID_FIELD_NUMBER: _ClassVar[int]
    DECIDED_AT_FIELD_NUMBER: _ClassVar[int]
    EXPLANATION_MESSAGE_FIELD_NUMBER: _ClassVar[int]
    EXTRACTED_EVIDENCE_FIELD_NUMBER: _ClassVar[int]
    MODEL_INFO_FIELD_NUMBER: _ClassVar[int]
    PAYEE_IBAN_CIPHERTEXT_FIELD_NUMBER: _ClassVar[int]
    PAYEE_IBAN_HASH_FIELD_NUMBER: _ClassVar[int]
    PAYER_IBAN_CIPHERTEXT_FIELD_NUMBER: _ClassVar[int]
    PAYER_IBAN_HASH_FIELD_NUMBER: _ClassVar[int]
    PROCESSING_DURATION_FIELD_NUMBER: _ClassVar[int]
    RECOMMENDATIONS_FOR_ANALYST_FIELD_NUMBER: _ClassVar[int]
    SOURCE_OF_PLAYBOOK_FIELD_NUMBER: _ClassVar[int]
    TENANT_ID_FIELD_NUMBER: _ClassVar[int]
    assessment: Assessment
    case_id: str
    decided_at: _timestamp_pb2.Timestamp
    explanation_message: str
    extracted_evidence: _containers.RepeatedScalarFieldContainer[str]
    model_info: LLMInfo
    payee_iban_ciphertext: str
    payee_iban_hash: str
    payer_iban_ciphertext: str
    payer_iban_hash: str
    processing_duration: _duration_pb2.Duration
    recommendations_for_analyst: _containers.RepeatedScalarFieldContainer[str]
    source_of_playbook: _containers.RepeatedScalarFieldContainer[str]
    tenant_id: str
    def __init__(self, case_id: _Optional[str] = ..., tenant_id: _Optional[str] = ..., payee_iban_hash: _Optional[str] = ..., payer_iban_hash: _Optional[str] = ..., model_info: _Optional[_Union[LLMInfo, _Mapping]] = ..., assessment: _Optional[_Union[Assessment, _Mapping]] = ..., explanation_message: _Optional[str] = ..., source_of_playbook: _Optional[_Iterable[str]] = ..., extracted_evidence: _Optional[_Iterable[str]] = ..., recommendations_for_analyst: _Optional[_Iterable[str]] = ..., decided_at: _Optional[_Union[_timestamp_pb2.Timestamp, _Mapping]] = ..., processing_duration: _Optional[_Union[_duration_pb2.Duration, _Mapping]] = ..., payer_iban_ciphertext: _Optional[str] = ..., payee_iban_ciphertext: _Optional[str] = ...) -> None: ...

class YaotoseDecision(_message.Message):
    __slots__ = ["amount_euro_minor", "decided_at", "decision", "remittance_info", "rules", "scheme"]
    AMOUNT_EURO_MINOR_FIELD_NUMBER: _ClassVar[int]
    DECIDED_AT_FIELD_NUMBER: _ClassVar[int]
    DECISION_FIELD_NUMBER: _ClassVar[int]
    REMITTANCE_INFO_FIELD_NUMBER: _ClassVar[int]
    RULES_FIELD_NUMBER: _ClassVar[int]
    SCHEME_FIELD_NUMBER: _ClassVar[int]
    amount_euro_minor: int
    decided_at: _timestamp_pb2.Timestamp
    decision: str
    remittance_info: str
    rules: _containers.RepeatedScalarFieldContainer[str]
    scheme: str
    def __init__(self, rules: _Optional[_Iterable[str]] = ..., decision: _Optional[str] = ..., decided_at: _Optional[_Union[_timestamp_pb2.Timestamp, _Mapping]] = ..., amount_euro_minor: _Optional[int] = ..., scheme: _Optional[str] = ..., remittance_info: _Optional[str] = ...) -> None: ...

class ScamTypology(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []

class DecisionAction(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []

class RiskPriority(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []

class FraudLikelihood(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []
