"""The headers reach the wire through the current ChatOpenAI."""

import json
import threading
from collections.abc import Iterator
from http.server import BaseHTTPRequestHandler, HTTPServer

import pytest
from langchain_openai import ChatOpenAI

from tokenops_langchain import TokenOpsCallback

_REPLY = {
    "id": "c1",
    "object": "chat.completion",
    "created": 0,
    "model": "gpt-4o-mini",
    "choices": [{"index": 0, "finish_reason": "stop", "message": {"role": "assistant", "content": "ok"}}],
    "usage": {"prompt_tokens": 1, "completion_tokens": 1, "total_tokens": 2},
}


@pytest.fixture
def server() -> Iterator[tuple[str, list[dict[str, str]]]]:
    seen: list[dict[str, str]] = []

    class Handler(BaseHTTPRequestHandler):
        def do_POST(self) -> None:
            self.rfile.read(int(self.headers["Content-Length"]))
            seen.append({k.lower(): v for k, v in self.headers.items()})
            body = json.dumps(_REPLY).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def log_message(self, *args: object) -> None:
            pass

    httpd = HTTPServer(("127.0.0.1", 0), Handler)
    threading.Thread(target=httpd.serve_forever, daemon=True).start()
    yield f"http://127.0.0.1:{httpd.server_port}/v1", seen
    httpd.shutdown()


def test_default_and_per_call_headers_are_sent(
    server: tuple[str, list[dict[str, str]]], monkeypatch: pytest.MonkeyPatch
) -> None:
    # A proxy set in the environment must not take the call off this machine.
    monkeypatch.setenv("NO_PROXY", "127.0.0.1")
    url, seen = server
    cb = TokenOpsCallback(workflow_id="wf", agent_id="a")
    llm = ChatOpenAI(
        model="gpt-4o-mini", base_url=url, api_key="test", default_headers=cb.headers()
    )
    assert llm.invoke("hi", config={"callbacks": [cb]}).content == "ok"
    session = cb.new_run()
    llm.bind(extra_headers=cb.headers()).invoke("hi")

    assert seen[0]["x-tokenops-workflow-id"] == "wf"
    assert seen[0]["x-tokenops-agent-id"] == "a"
    assert "x-tokenops-session-id" not in seen[0]
    assert seen[1]["x-tokenops-session-id"] == session
