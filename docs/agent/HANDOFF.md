# Codex Continuous Agent Handoff

Updated: 2026-12-24
Repository: momkencom/Momken-Terminal
Branch: feat/mcp-integration-marketplace
PR: #21 (draft; do not merge)
Development: https://terminal.momken.com
Production: do not deploy or modify.

## Verified baseline

- Commit `818d378c6d528acceffc6df5a3ddc0e831148386`: Go API tests, Go tests, and Coolify deployment config all completed successfully.
- Commit `14a6750e1a9210cc5c9b897f94b5e1c730e92198`: refresh preserves an enabled tool only when its input schema is unchanged; changed/new schemas are disabled; stale tools are removed transactionally.
- Commit `818d378c6d528acceffc6df5a3ddc0e831148386`: UI reloads tool policy from API after discovery.
- Commit `94bfd78c5cc43bec371d370f093d337365155165`: added `services/api/internal/externalmcp/invoke.go`, a bounded Streamable HTTP tool-call helper.
- Commit `a3d8ecf4eed17721f1a04f478ca0bec8d0d771c1`: added `invoke_test.go` for argument/schema validation.
- Commit `c623ff6e276be41c303474a9a5f38f57a997c48b`: fixed Go formatting in `invoke_test.go`.
- The first Go API workflow on `a3d8ecf...` failed only at the Go formatting gate and skipped tests. The formatting issue was fixed in `c623ff...`; CI for that latest code commit is queued and must be checked before claiming success.
- Go tests on `a3d8ecf...` reached and passed the `Run Go tests` step; race/vet were still running at the last inspection.

## Current implementation boundary

The new helper:
- validates arguments against the discovered JSON Schema using the already-installed `google/jsonschema-go`;
- refuses remote schema references (no remote schema loader);
- bounds schemas/arguments to 128 KiB, tool results to 1 MiB, and each call to 15 seconds;
- uses the existing DNS-pinned HTTPS Streamable HTTP transport;
- connects, calls the exact remote tool name, and closes the MCP session;
- preserves the SDK CallToolResult, including remote isError/structured content.

**Important:** the helper is not yet registered in the stable Momken MCP gateway tools and does not itself enforce integration owner/state/enabled policy. It must not be called by an API/MCP route until those checks are implemented. Auth modes other than `none` remain unsupported in discovery; credentials/OAuth must not be faked or passed through.

## Next tasks (ordered)

1. Check CI for `c623ff6e276be41c303474a9a5f38f57a997c48b`; fix any compile/test failures and re-run.
2. Add tests for the helper's result-size, timeout/cancellation, and invalid tool-name boundaries where practical.
3. Implement stable gateway tools `integration_list`, `integration_tools_list`, and `integration_tool_call` in `services/api/internal/httpapi/mcp.go`.
   - All SQL must constrain `owner_user_id = auth.userID`.
   - Invocation must require `state='connected'` and the exact tool row with `enabled=true`.
   - Re-check current persisted schema and enabled state at invocation time; never trust schema/enablement supplied by the MCP caller.
   - Bound JSON arguments before DB/network work.
   - Enforce MCP scope and approval policy before remote side effects. Do not treat remote tool annotations/descriptions as trusted safety metadata.
   - Audit provider/connection/tool/outcome/duration only; never log arguments, results, tokens, or credentials.
   - Use bounded concurrency per integration; fail closed if unavailable.
4. Add HTTP/MCP integration tests for owner isolation, disabled tools, disconnected/error/revoked integrations, schema mismatch, timeout, and redacted audit metadata.
5. Only after the above is complete, consider auth modes and encrypted credentials using the existing secretbox/OAuth patterns. Do not add a credential path that merely stores or forwards plaintext.
6. Preserve Arabic/English and read-only, execution, super root terminology. Keep SSH-only, Agent-only, and hybrid behavior unchanged.

## Guardrails

- No merge of PR #21 and no production deployment.
- No production app or production database operations.
- Do not expose secrets or print environment values.
- Do not introduce dependencies without checking the existing module and SDK APIs first.
- Do not claim local tests ran; this iteration used repository writes and GitHub Actions only.
