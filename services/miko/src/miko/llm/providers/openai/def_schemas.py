from typing import Any
from pydantic import BaseModel

def resolve_response_schema(
    schema: dict[str, Any] | type[BaseModel] | BaseModel,
) -> dict[str, Any]:

    if isinstance(schema, BaseModel):
        schema = type(schema).model_json_schema()

    elif isinstance(schema, type) and issubclass(schema, BaseModel):
        schema = schema.model_json_schema()

    return {
        "type": "json_schema",
        "json_schema": {
            "name": "response",
            "strict": True,
            "schema": schema,
        },
    }
