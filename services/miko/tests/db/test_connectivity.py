import pytest
from sqlalchemy.orm import configure_mappers
from miko.db.session import get_db_session
from miko.db.base import Base

from contextlib import asynccontextmanager

from miko.db.schemas.document import Document # noqa: 401
from miko.db.schemas.document_chunks import DocumentChunk # noqa: 401
from sqlalchemy import select

def test_database_connectivity() -> None:
    configure_mappers()


@pytest.mark.asyncio
async def test_database_query() -> None:
    tables = list(Base.metadata.tables.keys())

    assert "miko.documents" in tables
    assert "miko.document_chunks" in tables

    db_context = asynccontextmanager(get_db_session)

    async with db_context() as session:
        result = await session.scalar(select(1))
        assert result == 1

@pytest.mark.asyncio
async def test_database_lifecycle() -> None:
    db_context = asynccontextmanager(get_db_session)

    expected_metadata_for_Document = {
        "name": "This is a trial",
        "another_name": "This_is_still_a_trial",
    }

    expected_content_for_Document = "There shall lay the content."

    expected_content_for_DocumentChunk = "This is a chunked content."

    expected_chunk_metadata_for_DocumentChunk = {
        "chunk_name": "Whatever comes to mind",
        "my_favorite_number": 8000,
    }

    async with db_context() as session:

        test_insertion_for_Document = Document(
            metadata_=expected_metadata_for_Document,
            content=expected_content_for_Document,
        )
        session.add(test_insertion_for_Document)
        await session.flush()

        test_insertion_for_DocumentChunk = DocumentChunk(
            document_id = test_insertion_for_Document.id,
            chunk_index = 1,
            chunked_content = expected_content_for_DocumentChunk,
            chunk_metadata = expected_chunk_metadata_for_DocumentChunk,
            embeddings = [0.0] * 1024,
        )

        session.add(test_insertion_for_DocumentChunk)
        await session.flush()


        stmt = select(Document).where(Document.id == test_insertion_for_Document.id)
        result = await session.scalar(stmt)

        assert result is not None
        assert result.id == test_insertion_for_Document.id
        assert result.content == expected_content_for_Document
        assert result.metadata_ == expected_metadata_for_Document


        stmt = select(DocumentChunk).where(DocumentChunk.id == test_insertion_for_DocumentChunk.id)
        result_chunk = await session.scalar(stmt)

        assert result_chunk is not None
        assert result_chunk.id == test_insertion_for_DocumentChunk.id
        assert result_chunk.chunked_content == expected_content_for_DocumentChunk
        assert result_chunk.chunk_metadata == expected_chunk_metadata_for_DocumentChunk

        await session.rollback()