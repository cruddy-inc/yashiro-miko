from google.protobuf import duration_pb2 as _duration_pb2
from google.protobuf import timestamp_pb2 as _timestamp_pb2
from google.protobuf.internal import containers as _containers
from google.protobuf.internal import enum_type_wrapper as _enum_type_wrapper
from google.protobuf import descriptor as _descriptor
from google.protobuf import message as _message
from typing import ClassVar as _ClassVar, Iterable as _Iterable, Mapping as _Mapping, Optional as _Optional, Union as _Union

DECISION_ACTION_BLOCK: DecisionAction
DECISION_ACTION_ESCALATE_TO_ANALYST: DecisionAction
DECISION_ACTION_HOLD: DecisionAction
DECISION_ACTION_PASS: DecisionAction
DECISION_ACTION_STEP_UP: DecisionAction
DECISION_ACTION_UNSPECIFIED: DecisionAction
DESCRIPTOR: _descriptor.FileDescriptor
RISK_PRIORITY_CRITICAL: RiskPriority
RISK_PRIORITY_HIGH: RiskPriority
RISK_PRIORITY_LOW: RiskPriority
RISK_PRIORITY_MEDIUM: RiskPriority
RISK_PRIORITY_UNSPECIFIED: RiskPriority
SCAM_TYPOLOGY_ACCOUNT_TAKEOVER: ScamTypology
SCAM_TYPOLOGY_BANK_IMPERSONATION: ScamTypology
SCAM_TYPOLOGY_INVESTMENT_SCAM: ScamTypology
SCAM_TYPOLOGY_INVOICE_REDIRECTION: ScamTypology
SCAM_TYPOLOGY_MULE_ACCOUNT: ScamTypology
SCAM_TYPOLOGY_ROMANCE_SCAM: ScamTypology
SCAM_TYPOLOGY_UNKNOWN: ScamTypology
SCAM_TYPOLOGY_UNSPECIFIED: ScamTypology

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
    __slots__ = ["alert_id", "case_id", "confidence", "decided_at", "decision", "explanation_message", "extracted_evidence", "model_info", "payee_iban_hash", "payer_iban_hash", "processing_duration", "recommendations_for_analyst", "risk", "scam_typology", "source_of_playbook", "tenant_id", "trace_id", "transaction_id"]
    ALERT_ID_FIELD_NUMBER: _ClassVar[int]
    CASE_ID_FIELD_NUMBER: _ClassVar[int]
    CONFIDENCE_FIELD_NUMBER: _ClassVar[int]
    DECIDED_AT_FIELD_NUMBER: _ClassVar[int]
    DECISION_FIELD_NUMBER: _ClassVar[int]
    EXPLANATION_MESSAGE_FIELD_NUMBER: _ClassVar[int]
    EXTRACTED_EVIDENCE_FIELD_NUMBER: _ClassVar[int]
    MODEL_INFO_FIELD_NUMBER: _ClassVar[int]
    PAYEE_IBAN_HASH_FIELD_NUMBER: _ClassVar[int]
    PAYER_IBAN_HASH_FIELD_NUMBER: _ClassVar[int]
    PROCESSING_DURATION_FIELD_NUMBER: _ClassVar[int]
    RECOMMENDATIONS_FOR_ANALYST_FIELD_NUMBER: _ClassVar[int]
    RISK_FIELD_NUMBER: _ClassVar[int]
    SCAM_TYPOLOGY_FIELD_NUMBER: _ClassVar[int]
    SOURCE_OF_PLAYBOOK_FIELD_NUMBER: _ClassVar[int]
    TENANT_ID_FIELD_NUMBER: _ClassVar[int]
    TRACE_ID_FIELD_NUMBER: _ClassVar[int]
    TRANSACTION_ID_FIELD_NUMBER: _ClassVar[int]
    alert_id: str
    case_id: str
    confidence: float
    decided_at: _timestamp_pb2.Timestamp
    decision: DecisionAction
    explanation_message: str
    extracted_evidence: _containers.RepeatedScalarFieldContainer[str]
    model_info: LLMInfo
    payee_iban_hash: str
    payer_iban_hash: str
    processing_duration: _duration_pb2.Duration
    recommendations_for_analyst: _containers.RepeatedScalarFieldContainer[str]
    risk: RiskPriority
    scam_typology: _containers.RepeatedScalarFieldContainer[ScamTypology]
    source_of_playbook: _containers.RepeatedScalarFieldContainer[str]
    tenant_id: str
    trace_id: str
    transaction_id: str
    def __init__(self, alert_id: _Optional[str] = ..., transaction_id: _Optional[str] = ..., trace_id: _Optional[str] = ..., case_id: _Optional[str] = ..., tenant_id: _Optional[str] = ..., payee_iban_hash: _Optional[str] = ..., payer_iban_hash: _Optional[str] = ..., model_info: _Optional[_Union[LLMInfo, _Mapping]] = ..., decision: _Optional[_Union[DecisionAction, str]] = ..., scam_typology: _Optional[_Iterable[_Union[ScamTypology, str]]] = ..., risk: _Optional[_Union[RiskPriority, str]] = ..., confidence: _Optional[float] = ..., explanation_message: _Optional[str] = ..., source_of_playbook: _Optional[_Iterable[str]] = ..., extracted_evidence: _Optional[_Iterable[str]] = ..., recommendations_for_analyst: _Optional[_Iterable[str]] = ..., decided_at: _Optional[_Union[_timestamp_pb2.Timestamp, _Mapping]] = ..., processing_duration: _Optional[_Union[_duration_pb2.Duration, _Mapping]] = ...) -> None: ...

class YaotoseDecision(_message.Message):
    __slots__ = ["decided_at", "decision", "rules"]
    DECIDED_AT_FIELD_NUMBER: _ClassVar[int]
    DECISION_FIELD_NUMBER: _ClassVar[int]
    RULES_FIELD_NUMBER: _ClassVar[int]
    decided_at: _timestamp_pb2.Timestamp
    decision: str
    rules: _containers.RepeatedScalarFieldContainer[str]
    def __init__(self, rules: _Optional[_Iterable[str]] = ..., decision: _Optional[str] = ..., decided_at: _Optional[_Union[_timestamp_pb2.Timestamp, _Mapping]] = ...) -> None: ...

class ScamTypology(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []

class DecisionAction(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []

class RiskPriority(int, metaclass=_enum_type_wrapper.EnumTypeWrapper):
    __slots__ = []
