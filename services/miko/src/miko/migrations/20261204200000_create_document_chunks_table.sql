CREATE EXTENSION IF NOT EXISTS vector;

CREATE SCHEMA IF NOT EXISTS miko;

CREATE TABLE IF NOT EXISTS miko.documents (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    metadata JSONB NOT NULL,
    content TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS miko.document_chunks (
    id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    document_id BIGINT NOT NULL REFERENCES miko.documents(id) ON DELETE CASCADE,
    
    chunk_index INT NOT NULL,
    chunked_content text NOT NULL,
    chunk_metadata JSONB NOT NULL,
    embeddings vector(1024) NOT NULL,

    CONSTRAINT document_chunks_chunk_index_nonnegative
        CHECK (chunk_index >= 0),

    CONSTRAINT document_chunks_document_id_unique
        UNIQUE (document_id, chunk_index)
);

CREATE INDEX IF NOT EXISTS document_chunks_embeddings_idx
ON miko.document_chunks USING hnsw (embeddings vector_cosine_ops);