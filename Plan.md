Plan.md: MVP Plan for AgentBox (phase-based, multi-agent driven)

Overview
- Goal: define the MVP plan with a robust local/Docker sandbox path, a clearly defined Cloudflare boundary, and a concrete end-to-end MVP gate.
- Reality: CLI wiring is largely stubbed; local/Docker sandbox path is the fastest route to a reliable MVP; Cloudflare Sandbox SDK treated as an interface boundary with a stub implementation for now.
- Success: end-to-end MVP test proving run -> artifacts -> replay -> consult -> explain on local/Docker; artifacts stored under the stable per-execution layout.

Key guiding updates
- Artifact identity: use stable artifact schema + unique execution IDs (timestamps ensure uniqueness but do not define identity).
- Consult input contract: accept either a path to ExecutionGraph.json OR a --execution <id> flag (mutually exclusive).
- Security posture: baseline controls live at control-plane/worker boundaries; local/dev mode can bypass via a clearly documented dev flag.
- Artifact scope: DiffReport.json is out of MVP scope for now; include ExecutionGraph.json, EvalReport.json, ConsultReport.json, ReplayReport.json.
- Test strategy: run wiring tests early to validate artifact creation before replay/consult wiring.
- MVP done gate: end-to-end golden test proving run -> artifacts -> replay -> consult -> explain on local/Docker.

MVP scope and artifact layout
- Core artifacts (mandatory)
  - ExecutionGraph.json
  - EvalReport.json
  - ConsultReport.json
  - ReplayReport.json
- Artifact layout (per-execution)
  - execution/<execution_id>/ExecutionGraph.json
  - execution/<execution_id>/EvalReport.json
  - execution/<execution_id>/ConsultReport.json
  - execution/<execution_id>/ReplayReport.json
- Consult input modes (mutually exclusive)
  - consult ExecutionGraph.json
  - consult --execution <id>  (maps to execution/<execution_id>/ExecutionGraph.json)
- DiffReport.json: not included in MVP; can be added later if scope expands
- Security posture
  - Control-plane + worker boundaries enforce token validation
  - Local/dev mode can bypass with a clearly documented dev flag
  - Structured logs with secret redaction, artifact hygiene
- Local quick-start path
  - Primary path: local Docker-based sandbox for rapid validation
  - Cloudflare path kept as an interface boundary for future rollout

Two-week plan (ownership + acceptance)

Week 1: foundation and wiring
- Task 1: Wire agentbox run to a real artifact pipeline (Owner: CLI/runtime)
  - Acceptance: agentbox run -- <cmd> writes ExecutionGraph.json and EvalReport.json under execution/<execution_id>/.
- Task 2: Unify execution model across sandbox and core types (Owner: sandbox)
  - Acceptance: mapping layer from sandbox results to types.ExecutionGraph; unit tests cover core fields (process, fs, network, timing).
- Task 3: Add Docker/local backend (Owner: sandbox)
  - Acceptance: working local/docker sandbox path that executes commands and returns a basic ExecutionGraph + timing.
- Task 4: End-to-end MVP tests scaffold (Owner: QA/runtime)
  - Acceptance: a minimal end-to-end test that runs a simple command and asserts artifact creation.

Week 2: finish core flows and MVP gate
- Task 5: Implement replay against stored artifacts (Owner: replay)
  - Acceptance: agentbox replay <execution_id> emits ReplayReport.json.
- Task 6: Implement consult binding (Owner: consult)
  - Acceptance: agentbox consult <ExecutionGraph.json> --providers ... generates ConsultReport.json.
- Task 7: Implement explain (Owner: CLI/graph)
  - Acceptance: agentbox explain <execution_id> renders a readable summary from ExecutionGraph.json.
- Task 8: Security baseline refinements (Owner: platform/security)
  - Acceptance: token flow tests; logs redact secrets; artifact hygiene maintained.
- Task 9: Local quick-start docs (Owner: docs)
  - Acceptance: README + script that validates MVP flow locally (no Cloudflare).
- Task 10: Cloudflare adapter skeleton (Owner: platform)
  - Acceptance: interface + stub implementation; non-blocking path; design note.

End-to-end MVP gate (MVP done)
- Build a golden end-to-end test harness that passes all steps:
  1) Run a simple command with local/Docker sandbox path
  2) Validate presence and structure of ExecutionGraph.json and EvalReport.json
  3) Run replay <id> to produce ReplayReport.json
  4) Run consult <ExecutionGraph.json> --providers ... to produce ConsultReport.json
  5) Run explain <id> to print a human-friendly summary
- All steps must complete using the local/Docker sandbox path (Cloudflare path optional for MVP).

Local/Docker sandbox path (fast path)
- Provide a minimal Docker-based sandbox approach to validate MVP end-to-end quickly
  - Dockerfile: small container running a shell ready to be invoked by Go runner
  - Docker runner: simple Go-based runner that executes the command in the container and returns a minimal ExecutionGraph
  - Artifacts: write to local filesystem under execution/<execution_id>/ path
- Dev notes
  - Fast path for MVP validation without Cloudflare
  - Baseline against which future Cloudflare Sandbox SDK integration will be measured

Consult input contract details (clarity)
- Modes:
  - consult ExecutionGraph.json
  - consult --execution <id> (maps to execution/<id>/ExecutionGraph.json)
- Validation: ensure only one mode is used; error if both provided

Security posture details (layered)
- Control-plane boundary: token validation, access control, audit logs
- Worker boundary: scope checks and token checks as applicable
- Local/dev mode: explicit bypass flag for development; production path remains token-protected

Local quick-start guide (teammate-friendly)
- Step-by-step to validate MVP locally (no Cloudflare)
  - Build and run the local Docker sandbox path
  - Run: agentbox run -- <cmd>
  - Verify: execution/<id>/ExecutionGraph.json and EvalReport.json exist
  - Run: agentbox replay <id>
  - Run: agentbox consult execution_graph.json --providers claude,codex
  - Run: agentbox explain <id>
- Optional: a small shell script that runs these steps in sequence and checks artifact presence

Cloudflare adapter skeleton (non-blocking)
- Define SandboxRunner interface boundary for Cloudflare; implement a patchable stub that returns not-implemented
- Document the high-level integration plan and data flows for future rollout

Risks and mitigations
- Risk: Cloudflare path timeline uncertainty
  - Mitigation: MVP path via Docker/local; keep interface boundaries explicit
- Risk: Artifact path drift
  - Mitigation: enforce execution/<execution_id> layout; include a small utility path print in Plan
- Risk: Security posture drift in local/dev
  - Mitigation: explicit dev bypass flag; ensure prod/dev separation

Local quick-start docs (readme section)
- Provide a dedicated Quick Start section with commands to run the MVP end-to-end locally (no Cloudflare)
- Include expected artifact paths and sample outputs

Plan governance
- Plan.md is the canonical MVP plan. Patch-ready diffs should be prepared once you approve patches.
- After you approve, I’ll generate patch diffs for:
  - Plan.md creation
  - Docker bootstrap scaffolding
  - SandboxRunner interface skeleton and initial Docker backend
  - End-to-end golden test harness scaffold

Appendix: artifact layout recap
- execution/<execution_id>/ExecutionGraph.json
- execution/<execution_id>/EvalReport.json
- execution/<execution_id>/ConsultReport.json
- execution/<execution_id>/ReplayReport.json

Would you like me to proceed by:
- Creating Plan.md in the repo with this exact content, or
- Providing a patch-diff ready-to-apply for a quick patch, once you approve the patch action?

11. Sub-Agent Orchestration (Phase-based execution with distributed tasks)

- Rationale: break MVP work into smaller, independently runnable sub-agents to accelerate progress and enable parallel work streams.
- Approach: each MVP task is assigned to one or more SubAgents (cli-agent, sandbox-agent, runtime-agent, replay-agent, consult-agent, explain-agent, docs-agent, security-agent, cloudflare-adapter-agent).
- How it will work (high-level): Plan Phase → SubAgents instantiate tasks in sequence. Each SubAgent owns a small set of concrete tasks (could be mock/dry-run until real wiring).
- Example mapping (Phase 1):
  - Task 1: wire run to artifact pipeline → cli-agent
  - Task 2: unify execution model → runtime-agent
  - Task 3: docker/local backend → sandbox-agent
  - Task 4: end-to-end MVP tests scaffold → test-agent
- Phase 2 tasks mapped similarly to replay-agent, consult-agent, explain-agent, security-agent, docs-agent, cloudflare-adapter-agent
- Phase 3: Cloudflare adapter full integration (future work)
