from miko.llm.base import ProviderCapabilities
import re


def resolve_capabilities(
    model: str,
    provider_capabilities: ProviderCapabilities,
    model_overwrite: dict[str, dict[str, bool]],
) -> ProviderCapabilities:

    overrides = {}

    for pattern, changes in model_overwrite.items():
        if re.fullmatch(pattern, model):
            overrides.update(changes)

    return provider_capabilities.model_copy(
        update=overrides,
    ).model_validate(provider_capabilities.model_dump() | overrides)
