#!/bin/sh
# Stand-in for `claude -p` in dry runs: reads the prompt on stdin, prints a
# stream-json result and spends nothing. It does not call any hook.
cat >/dev/null
echo '{"type":"system","subtype":"init","mcp_servers":[],"plugins":[]}'
echo '{"type":"result","subtype":"success","is_error":false,"result":"app.py README pass scratch.txt debug empty password not API_KEY ok web-app","num_turns":1,"total_cost_usd":0,"usage":{"input_tokens":1,"output_tokens":1}}'
