# PRD: Autonomous Agent Sandbox (Codename: AgentBox)
_Date: 2026-02-26_

---

# 1. YC-Style Narrative Framing

## What We’re Building
AgentBox is the autonomous execution substrate for AI agents.

Today, agents are increasingly given access to production systems with little determinism, weak isolation, and no structured learning from execution history.

We’re building:
> A deterministic, policy-aware, self-healing and self-learning sandbox runtime for AI systems.

If Kubernetes orchestrates containers, AgentBox orchestrates cognition.

---

## Why Now?
- Agents are being granted production access.
- Enterprises don’t trust autonomous AI without guardrails.
- Existing runtimes were built for stateless compute, not reasoning systems.
- Teams need **replayability**, **simulation**, and **auditable traces** before autonomy is safe.

---

# 2. Product Principles
1. Deterministic by default
2. Fully observable execution
3. Simulation before impact
4. Policy-enforced boundaries
5. Closed-loop correction
6. Memory-driven adaptation
7. BYO models and tools (no vendor lock-in)

---

# 3. Scope (Updated)

## MVP (Substrate + Consult)
**Goal:** Prove deterministic sandbox + execution graph + post-run “consult” analysis.

Ship:
- Deterministic sandbox runtime (OCI-compatible)
- ExecutionGraph.json output per run (FS/Net/Proc + tool calls)
- Replay engine (determinism checks)
- Basic evaluation scoring (risk/confidence + policy flags)
- **Consult command (Counselors-style fanout) over ExecutionGraph.json**
- **Bring-your-own-model via local CLIs (Claude/Codex/Gemini/Amp/custom), no API integration required**

Do NOT ship:
- Autonomous production patching
- Reinforcement learning / long-term strategy selection
- Full policy DSL editor

---

## v1 (Self-Healing)
Ship:
- Shadow sandbox cloning
- Strategy library (rule-based + “consult consensus” proposals)
- Confidence gating + safe apply
- Rollback

---

## v2 (Self-Learning)
Ship:
- Memory store (vector similarity + graph structure indexing)
- Strategy performance tracking
- Context matching + adaptive selection

---

## v3 (Autonomous Production Mode)
Ship:
- Continuous shadow simulation
- Preemptive corrections
- Policy evolution suggestions
- Human approval modes + audit trails

---

# 4. Architecture (Hybrid: Cloudflare Control Plane + Sandbox Workers)

## 4.1 High-Level Architecture
```
+-------------------------------------------------------------------+
|                         CLOUDFLARE CONTROL PLANE                   |
|-------------------------------------------------------------------|
|  Session Orchestrator (Durable Object per session)                 |
|  Job Queue + Retries                                               |
|  WebSocket updates to UI                                           |
|  Eval Summaries (Workers AI)                                       |
|  Embeddings + Similarity Search (Workers AI + store)               |
|  Artifact Index (Execution IDs, metadata)                          |
+-------------------------------|-----------------------------------+
                                |
                                | HTTPS (signed requests) / mTLS (later)
                                v
+-------------------------------------------------------------------+
|                         SANDBOX WORKER FLEET                       |
|-------------------------------------------------------------------|
|  Deterministic Sandbox Runtime (gVisor or Firecracker)             |
|  Snapshot + Diff (OverlayFS)                                       |
|  Execution Graph Builder                                           |
|  Replay Engine                                                     |
|  Consult Runner (BYO local CLIs inside sandbox or sidecar)         |
|  Artifact Uploader (S3/R2)                                         |
+-------------------------------|-----------------------------------+
                                |
                                v
+-------------------------------------------------------------------+
|                     TARGET SYSTEMS / INTEGRATIONS                  |
|  Git repos, CI logs, Terraform plans, K8s manifests, etc.          |
+-------------------------------------------------------------------+
```

## 4.2 Why this split works
- Cloudflare excels at **orchestration + state + realtime updates**.
- Your moat lives in **deterministic sandbox + execution graphs + replay**.
- Workers AI accelerates **eval summaries + embeddings** without running GPUs yourself.

---

# 5. MVP Module Breakdown (Exact)

## 5.1 CLI (agentbox)
**Deliverable:** A single CLI with local-first ergonomics.
Modules:
- `cmd/agentbox` (Cobra or similar)
- `client/` (talks to control plane, or local-only in dev)
- `artifacts/` (pack/unpack JSON + tarballs)
- `config/` (profiles, sandbox targets, auth tokens)
- `policy/` (simple YAML allowlists, default deny)

## 5.2 Sandbox Runtime Worker (agentbox-worker)
**Deliverable:** A daemon running on your nodes that executes sandboxes and uploads artifacts.
Modules:
- `runtime/` (containerd + gVisor OR Firecracker microVM runner)
- `snapshot/` (OverlayFS layer + diff capture)
- `trace/` (proc tree, exit status, timing)
- `netcap/` (egress allowlist + capture metadata)
- `graph/` (build ExecutionGraph.json)
- `replay/` (replay from ExecutionArtifact)
- `consult/` (runs local CLIs in parallel, writes ConsultReport.json)
- `uploader/` (R2/S3 upload + signed URLs)

## 5.3 Control Plane on Cloudflare (agentbox-cp)
**Deliverable:** Session orchestration + job tracking + UI updates.
Modules:
- `sessions/` (Durable Object: state machine per session)
- `jobs/` (dispatch work to worker fleet; retries; timeouts)
- `auth/` (API keys, org/workspace, signed job tokens)
- `websocket/` (progress events)
- `index/` (execution metadata store)
- `eval/` (Workers AI: summaries, quick scoring, embeddings)
- `search/` (similar-execution lookup)

## 5.4 Storage & Artifacts
- R2 (preferred) or S3 bucket:
  - `execution/<id>/ExecutionArtifact.tar.zst`
  - `execution/<id>/ExecutionGraph.json`
  - `execution/<id>/ConsultReport.json`
  - `execution/<id>/EvalReport.json`

---

# 6. API Contracts (Control Plane ↔ Worker Fleet)

## 6.1 Auth Model (MVP)
- Control plane issues a **signed Job Token** (JWT-like) with:
  - `job_id`, `execution_id`, `expires_at`, `allowed_image`, `allowed_commands` (optional)
- Worker validates token before running anything.

## 6.2 Worker Registration (optional in MVP)
- Workers can be statically configured.
- Later: workers register + heartbeat.

### POST /v1/workers/heartbeat
Request:
```json
{
  "worker_id": "wkr_123",
  "capabilities": ["gvisor", "overlayfs", "consult"],
  "version": "0.1.0",
  "capacity": {"slots": 4, "free": 3}
}
```

## 6.3 Create Execution
### POST /v1/executions
Request:
```json
{
  "image": "ghcr.io/agentbox/base:latest",
  "command": ["bash", "-lc", "pytest -q"],
  "env": {"CI": "1"},
  "policy": {
    "fs_write_allow": ["/workspace", "/tmp"],
    "net_egress_allow": ["pypi.org", "github.com"],
    "timeout_sec": 600
  },
  "consult": {
    "enabled": true,
    "providers": ["claude", "codex", "gemini"],
    "prompt_template": "Analyze ExecutionGraph.json and propose the safest fix."
  }
}
```

Response:
```json
{
  "execution_id": "exe_abc",
  "session_id": "ses_001",
  "status": "QUEUED"
}
```

## 6.4 Dispatch Job to Worker
### POST /v1/worker-jobs/run
Request:
```json
{
  "job_token": "SIGNED_TOKEN",
  "execution_id": "exe_abc",
  "image": "ghcr.io/agentbox/base:latest",
  "command": ["bash", "-lc", "pytest -q"],
  "env": {"CI": "1"},
  "policy": { "...": "..." },
  "artifacts_upload": {
    "r2_prefix": "execution/exe_abc/",
    "put_urls": {
      "artifact_tar": "https://signed-put-url/...",
      "graph_json": "https://signed-put-url/...",
      "consult_json": "https://signed-put-url/...",
      "eval_json": "https://signed-put-url/..."
    }
  }
}
```

Response:
```json
{ "job_id": "job_789", "status": "STARTED" }
```

## 6.5 Stream Progress (Control Plane → UI)
Durable Object emits events:
```json
{ "execution_id": "exe_abc", "event": "SANDBOX_STARTED" }
{ "execution_id": "exe_abc", "event": "GRAPH_WRITTEN" }
{ "execution_id": "exe_abc", "event": "CONSULT_STARTED" }
{ "execution_id": "exe_abc", "event": "DONE", "status": "SUCCEEDED" }
```

## 6.6 Fetch Results
### GET /v1/executions/{execution_id}
Response:
```json
{
  "execution_id": "exe_abc",
  "status": "SUCCEEDED",
  "scores": {"confidence": 0.92, "risk": 0.08},
  "artifacts": {
    "graph_json_url": "https://signed-get-url/...",
    "consult_json_url": "https://signed-get-url/...",
    "artifact_tar_url": "https://signed-get-url/..."
  }
}
```

---

# 7. First 5 CLI Commands (MVP) + Expected Artifacts

## 7.1 `agentbox run`
Runs a command in an ephemeral sandbox.
```
agentbox run --image ghcr.io/agentbox/base:latest -- bash -lc "pytest -q"
```
Writes locally (or fetches from R2):
- `ExecutionGraph.json`
- `EvalReport.json`
- `ExecutionArtifact.tar.zst` (optional)

## 7.2 `agentbox replay`
Replays an execution deterministically.
```
agentbox replay exe_abc
```
Writes:
- `ReplayReport.json` (drift %, diff summary)

## 7.3 `agentbox diff`
Shows semantic diffs between two runs.
```
agentbox diff exe_abc exe_def
```
Outputs:
- console summary + optional `DiffReport.json`

## 7.4 `agentbox consult`
Runs BYO local model CLIs in parallel to analyze a graph.
```
agentbox consult ExecutionGraph.json --providers claude,codex,gemini
```
Writes:
- `ConsultReport.json` (per-provider outputs + synthesis + consensus score)

## 7.5 `agentbox explain`
Produces a human-friendly summary (Workers AI optional).
```
agentbox explain exe_abc
```
Writes:
- `Explain.md` (incident-style writeup)
- may include links to artifacts

---

# 8. Artifact Schemas (MVP)

## 8.1 ExecutionGraph.json (minimal)
```json
{
  "execution_id": "exe_abc",
  "environment_hash": "env_...",
  "command": ["bash","-lc","pytest -q"],
  "timing": {"start_ms": 0, "duration_ms": 12345},
  "exit_status": 0,
  "process_tree": [{"pid": 1, "cmd": "bash", "children": [2]}],
  "fs_diffs": [{"path": "/workspace/foo.py", "op": "MODIFIED"}],
  "network_calls": [{"host": "pypi.org", "bytes_out": 1200, "bytes_in": 5400}]
}
```

## 8.2 EvalReport.json (minimal)
```json
{
  "execution_id": "exe_abc",
  "confidence": 0.92,
  "risk": 0.08,
  "policy_flags": [],
  "anomalies": []
}
```

## 8.3 ConsultReport.json (BYO CLIs)
```json
{
  "execution_id": "exe_abc",
  "providers": [
    {
      "name": "claude",
      "status": "OK",
      "proposal": {
        "summary": "Likely missing dependency. Add X.",
        "patch": "diff --git ...",
        "risk_notes": ["Touches dependencies only"]
      }
    },
    {
      "name": "codex",
      "status": "OK",
      "proposal": { "...": "..." }
    }
  ],
  "consensus": {
    "score": 0.74,
    "agreed_actions": ["Add dependency X"],
    "disagreements": ["timeout vs dependency"]
  },
  "synthesis": {
    "recommended_next_step": "Test patch in shadow sandbox",
    "confidence": 0.83
  }
}
```

## 8.4 ReplayReport.json
```json
{
  "execution_id": "exe_abc",
  "replay_id": "rpl_001",
  "drift_percent": 1.2,
  "drift_summary": ["nondeterministic timestamp file"],
  "deterministic": true
}
```

---

# 9. Explicit Scope Addition: BYO Model Without API Chasing

Counselors-style integration enables BYO models by invoking **official local CLIs** the user already installed, instead of integrating each provider API.

This means AgentBox can support:
- Claude Code
- Codex CLI
- Gemini CLI
- Amp
- Custom internal model CLIs

…without becoming an “API integration company.”

This is in-scope for MVP via `agentbox consult` and `ConsultRunner` in workers.

---

# 10. MVP Build Order (Solo-Founder Friendly)

Week 1:
- `agentbox run` + worker runtime skeleton
- basic artifacts written locally

Week 2:
- OverlayFS diff + process tree + minimal graph schema

Week 3:
- Replay engine + ReplayReport drift

Week 4:
- `consult` runner (parallel local CLIs) + ConsultReport.json
- Basic EvalReport + policy allowlists

Week 5 (optional):
- Cloudflare control plane (Durable Objects session orchestration)
- R2 artifact upload + signed URLs
- UI progress stream

---

## 11. MVP Roadmap (Phase-based)
### 11. Sub-Agent Orchestration (Phase-based execution with distributed tasks)

- Rationale: break MVP work into smaller, independently runnable sub-agents to accelerate progress and enable parallel work streams.
- Approach: plan phases map to SubAgents (cli-agent, sandbox-agent, runtime-agent, replay-agent, consult-agent, explain-agent, docs-agent, security-agent, cloudflare-adapter-agent).
- Operational pattern: each SubAgent owns a small, well-defined set of tasks; orchestrator coordinates execution, monitors progress, and aggregates results.
- Initial mapping (Phase A):
  - Task 1: wire agentbox run to artifact pipeline → cli-agent
  - Task 2: unify execution model across sandbox and core types → runtime-agent
  - Task 3: add Docker/local backend → sandbox-agent
  - Task 4: end-to-end MVP tests scaffold → test-agent
- Phase B: replay/consult/explain wiring assigned to replay-agent, consult-agent, explain-agent
- Phase C: security baseline refinements → security-agent
- Phase D: local quick-start docs; Cloudflare adapter skeleton → docs-agent, cloudflare-adapter-agent
- Phase E: MVP end-to-end gate → orchestrator validates the end-to-end harness results
- Phase F: optional Cloudflare adapter full integration plan (future)

- Implementation note: the orchestrator will spawn SubAgents as goroutines or lightweight processes; each SubAgent exposes a common interface (e.g., Run(), Status(), Complete()) and returns structured results to the orchestrator.

Appendix: artifact layout recap
- execution/<execution_id>/ExecutionGraph.json
- execution/<execution_id>/EvalReport.json
- execution/<execution_id>/ConsultReport.json
- execution/<execution_id>/ReplayReport.json

- Phase A: Foundation & Interfaces
  - Define MVP artifact schema and per-execution layout (ExecutionGraph.json, EvalReport.json, ConsultReport.json, ReplayReport.json)
  - Introduce SandboxRunner interface boundary (local stub initially)
  - Establish consult input contract (ExecutionGraph.json path OR --execution <id>)
  - Tokenize security boundary at control-plane/worker (designation for MVP)

- Phase B: Local Docker Sandbox MVP
  - Implement minimal Docker-based sandbox path and docker runner
  - Wire agentbox run to produce artifacts under execution/<id>/...
  - Add end-to-end MVP test harness scaffold (local Docker path)

- Phase C: Replay, Consult, Explain wiring
  - Implement ReplayEngine skeleton; produce ReplayReport.json
  - Wire ConsultRunner to produce ConsultReport.json
  - Implement Explain command to render human-friendly summaries from ExecutionGraph.json

- Phase D: Security baseline refinements
  - Enforce token validation in control-plane; log redaction; artifact hygiene checks
  - Add tests covering token accept/reject and log redaction

- Phase E: Cloudflare boundary scaffolding
  - Define Cloudflare SandboxRunner interface; implement stub and design notes
  - Ensure local/Docker MVP path remains affected by Cloudflare work

- Phase F: MVP end-to-end gate
  - Build golden end-to-end test harness (run -> artifacts -> replay -> consult -> explain)
  - Make MVP gate pass/fail criteria explicit in a test suite

- Phase G: Documentation and quick-start
  - Add local Quick Start README with step-by-step MVP validation in Docker
  - Provide patch plan and governance notes for future changes

- Phase H: Optional Cloudflare adapter path
  - Outline integration plan for Cloudflare adapter; not blocking local path

Notes:
- This phase plan mirrors the Plan.md phase breakdown and aligns PRD with actionable milestones.
- Each phase should own a concrete set of tasks and ensure integration tests cover the flow end-to-end.

Appendix: artifact layout recap
- execution/<execution_id>/ExecutionGraph.json
- execution/<execution_id>/EvalReport.json
- execution/<execution_id>/ConsultReport.json
- execution/<execution_id>/ReplayReport.json

Would you like me to proceed by:
- Creating Plan.md in the repo with this exact content, or
- Providing a patch-diff ready-to-apply for a quick patch, once you approve the patch action?

## End of MVP Roadmap (Phase-based)
