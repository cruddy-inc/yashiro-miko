from typing import Any
from pydantic import BaseModel, TypeAdapter

def resolve_response_schema[T](
    schema: dict[str, Any] | type[BaseModel] | BaseModel | type[T],
) -> dict[str, Any]:

    resolved: dict[str, Any]

    if isinstance(schema, dict):
        resolved = schema

    elif isinstance(schema, BaseModel):
        resolved = type(schema).model_json_schema()
    
    elif isinstance(schema, type) and issubclass(schema, BaseModel):
        resolved = schema.model_json_schema()

    else:
        resolved = TypeAdapter(schema).json_schema()


    return {
        "type": "json_schema",
        "json_schema": {
            "name": "response",
            "strict": False,
            "schema": resolved,
        },
    }
