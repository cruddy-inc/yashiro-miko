from miko.db.base import Base

from sqlalchemy import (
    BigInteger,
    Identity,
    Text
)
from sqlalchemy.orm import mapped_column, Mapped, relationship
from sqlalchemy.dialects.postgresql import JSONB

from typing import Any, TYPE_CHECKING

if TYPE_CHECKING:
    from miko.db.schemas.document_chunks import DocumentChunk

class Document(Base):
    __tablename__ = "documents"
    __table_args__ = {"schema": "miko"}

    id: Mapped[int] = mapped_column(
        BigInteger,
        Identity(always=True),
        primary_key=True,
    )
    metadata_: Mapped[dict[str, Any]] = mapped_column(
        "metadata",
        JSONB,
        nullable=False,
    )
    content: Mapped[str] = mapped_column(
        Text,
        nullable=False,
    )
    document_chunks: Mapped[list["DocumentChunk"]] = relationship(
        "DocumentChunk",
        back_populates="document",
        cascade="all, delete-orphan",
    )
