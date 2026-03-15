# AgentBox

Deterministic sandbox runtime for AI agents.

## What is AgentBox?

AgentBox provides a CLI for running commands in ephemeral sandboxes, replaying executions, comparing results, and analyzing AI agent behavior.

## Features

- **Run**: Execute commands in isolated sandboxes with full traceability
- **Replay**: Verify deterministic execution by re-running and comparing
- **Consult**: Analyze executions with AI providers (Claude, Codex, etc.)
- **Explain**: Generate human-friendly execution summaries
- **Diff**: Compare two executions side-by-side

## Installation

```bash
go install github.com/sgr0691/elora@latest
```

Or build from source:

```bash
git clone https://github.com/sgr0691/Elora.git
cd Elora
go build -o bin/agentbox ./cmd/agentbox
```

## Quick Start

### Run a command

```bash
agentbox run -- echo "Hello World"
```

This creates an execution with ID and saves artifacts to `execution/<exec-id>/`.

### Replay an execution

```bash
agentbox replay exec-1234567890
```

Verifies determinism by re-running and comparing results.

### Consult with AI providers

```bash
agentbox consult --execution exec-1234567890 --providers claude,codex
```

Analyzes the execution graph using AI providers.

### Explain an execution

```bash
agentbox explain exec-1234567890
```

Generates a human-readable summary.

### Compare executions

```bash
agentbox diff exec-1234567890 exec-0987654321
```

## Artifacts

AgentBox generates the following artifacts per execution:

```
execution/<execution_id>/
├── ExecutionGraph.json   # Process tree, FS diffs, network calls
├── EvalReport.json      # Confidence, risk scores, policy flags
├── ConsultReport.json   # AI provider analysis (after consult)
└── ReplayReport.json   # Determinism check results (after replay)
```

## License

MIT License - see [LICENSE](LICENSE)
