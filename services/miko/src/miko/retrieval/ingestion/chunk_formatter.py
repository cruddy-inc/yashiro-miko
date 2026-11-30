from typing import Any


def format_chunk_input(doc: Any) -> str:
    headers = " > ".join(
        filter(None, (doc.metadata.get(f"Header {i}") for i in range(1, 4)))
    )
    return f"{headers}\n{doc.page_content}" if headers else doc.page_content
