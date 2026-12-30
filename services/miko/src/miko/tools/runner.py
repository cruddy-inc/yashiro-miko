from miko.llm.base import LLMProvider, LLMRequest, Message
from miko.tools.executor import execute_tool


async def run_agent(provider: LLMProvider, request: LLMRequest) -> list[Message]:

    messages: list[Message] = list(request.messages)

    max_tool_call = request.max_tool_calls if request.max_tool_calls else 3
    tool_used_count = 0

    while True:
        current_request = request.model_copy(update={"messages": tuple(messages)})

        response = await provider.complete(current_request)
        messages.append(response)

        if not response.tool_calls:
            return messages

        tool_used_count += len(response.tool_calls)

        if max_tool_call < tool_used_count:
            raise RuntimeError("Maximum tool call limit exceeded")

        for call in response.tool_calls:
            result = await execute_tool(tool_call=call)
            messages.append(result)
