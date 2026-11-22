The Pi fixture comes from the Niulai session
`01a0fce1-4bdb-7357-909d-1fc983a98dad` (56 records).

Record order, event types, timestamps, token counts and timing fields are
retained. Event, response, process and tool-call IDs are replaced with anonymous
IDs, preserving their relationships.

Prompts, replies, reasoning, tool arguments and results, command output, paths,
model and provider configuration, and unknown fields use placeholders.
Account and user identifiers, instructions, signatures, encrypted reasoning,
environment and permission configuration, tool definitions, headers and URLs
were removed. Remaining string values were checked against an allowlist.
