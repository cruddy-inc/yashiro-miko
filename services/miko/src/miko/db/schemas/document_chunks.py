from sqlalchemy import (
    BigInteger,
    Text,
    ForeignKey,
    Identity,
    Integer
)
from pgvector.sqlalchemy import Vector
from sqlalchemy.dialects.postgresql import JSONB
from sqlalchemy.orm import (
    Mapped,
    mapped_column,
    relationship
)

from typing import (
    Any,
    TYPE_CHECKING
)

from miko.db.base import Base

if TYPE_CHECKING:
    from miko.db.schemas.document import Document


class DocumentChunk(Base):
    __tablename__ = "document_chunks"
    __table_args__ = {"schema": "miko"}

    id: Mapped[int] = mapped_column(
        BigInteger,
        Identity(always=True),
        primary_key=True,
    )

    document_id: Mapped[int] = mapped_column(
        BigInteger,
        ForeignKey("miko.documents.id", ondelete="CASCADE"),
        nullable=False,
    )

    chunk_index: Mapped[int] = mapped_column(
        Integer,
        nullable=False,
    )

    chunked_content: Mapped[str] = mapped_column(
        Text,
        nullable=False,
    )

    chunk_metadata: Mapped[dict[str, Any]] = mapped_column(
        "chunk_metadata",
        JSONB,
        nullable=False,
    )

    embeddings: Mapped[list[float]] = mapped_column(
        Vector(1024),
        nullable=False,
    )

    document: Mapped["Document"] = relationship(
        "Document",
        back_populates="document_chunks",
    )

