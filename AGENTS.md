# AGENTS.md - Elora (AgentBox)

## Project Overview

Elora (codename: AgentBox) is a deterministic sandbox runtime for AI agents. It provides:
- CLI (`agentbox`) for running commands in ephemeral sandboxes
- Sandbox Runtime Worker for execution and tracing
- Cloudflare Control Plane for session orchestration

## Tech Stack

- **CLI/Worker**: Go (with Cobra for CLI)
- **Control Plane**: Cloudflare Workers (TypeScript)
- **Storage**: R2 (or S3) for artifacts

---

## Build Commands

### Go (CLI & Worker)

```bash
# Build CLI
go build -o bin/agentbox ./cmd/agentbox

# Build worker
go build -o bin/agentbox-worker ./cmd/worker

# Run all tests
go test ./...

# Run single test
go test -v -run TestName ./path/to/package

# Run tests with coverage
go test -cover ./...

# Lint
golangci-lint run ./...

# Format code
gofmt -w .
```

### Cloudflare Workers (Control Plane)

```bash
# Install dependencies
npm install

# Build
npm run build

# Deploy
wrangler deploy

# Dev mode
npm run dev

# Run tests (Vitest)
npm test

# Run single test
npm test -- --run TestName

# Lint
npm run lint
```

---

## Code Style Guidelines

### General Principles

1. **Deterministic by default** - All code must be reproducible
2. **Fully observable** - Log all significant operations with structured logging
3. **Fail fast with context** - Errors should include enough context for debugging

### Go Conventions

#### Imports

```go
import (
    "context"
    "fmt"

    "github.com/package/module"
    "github.com/project/internal/pkg"
)
```

Group imports: stdlib → external → internal. Use explicit imports (no blank imports).

#### Naming

- **Variables**: `camelCase` (e.g., `executionID`, `jobToken`)
- **Constants**: `PascalCase` for exported, `camelCase` for unexported
- **Files**: `snake_case.go` (e.g., `sandbox_runtime.go`)
- **Interfaces**: `Nouner` (e.g., `Executor`, `Tracer`)

#### Types

- Use explicit types; avoid `any`/`interface{}` when possible
- Use `context.Context` for all async/IO operations
- Prefix error variables with `Err` (e.g., `ErrInvalidToken`)

#### Error Handling

```go
// Always handle errors with context
if err != nil {
    return fmt.Errorf("failed to create execution %s: %w", execID, err)
}

// Use sentinel errors for known conditions
var ErrTimeout = errors.New("operation timed out")
```

#### Testing

```go
func TestExecutor_Run(t *testing.T) {
    // Use subtests for related cases
    t.Run("success case", func(t *testing.T) {
        // arrange
        // act
        // assert
    })
}
```

### TypeScript/Cloudflare Workers Conventions

#### Imports

```typescript
import { DurableObject } from 'cloudflare:workers';
import { createClient } from '@project/lib';
```

#### Naming

- **Variables/Functions**: `camelCase`
- **Classes/Types**: `PascalCase`
- **Files**: `kebab-case.ts`

#### Types

- Use explicit types; avoid `any`
- Prefer `interface` over `type` for object shapes
- Use `zod` for runtime validation

```typescript
interface Execution {
  id: string;
  status: 'QUEUED' | 'RUNNING' | 'SUCCEEDED' | 'FAILED';
}
```

#### Error Handling

```typescript
// Use custom error classes
class ExecutionError extends Error {
  constructor(
    message: string,
    public readonly code: string,
    public readonly executionId?: string
  ) {
    super(message);
    this.name = 'ExecutionError';
  }
}

// Always wrap async errors
try {
  await doThing();
} catch (err) {
  throw new ExecutionError('Failed to do thing', 'THING_FAILED', id);
}
```

#### Testing

```typescript
import { describe, it, expect, vi } from 'vitest';

describe('Executor', () => {
  it('should run execution', async () => {
    const executor = new Executor(env);
    const result = await executor.run({ command: ['echo', 'hi'] });
    expect(result.status).toBe('SUCCEEDED');
  });
});
```

### Shared Conventions

#### Configuration

- All config via environment variables or config files (YAML)
- No hardcoded values
- Use sensible defaults with override capability

#### Logging

- Use structured JSON logging in production
- Include: `timestamp`, `level`, `message`, `context`
- Avoid logging secrets

#### API Design

- RESTful for control plane
- Include request/response types in `/types` package
- Version APIs (e.g., `/v1/`)
- Return appropriate HTTP status codes

#### Artifacts

Follow schemas in PRD.md:
- `ExecutionGraph.json` - Process tree, FS diffs, network calls
- `EvalReport.json` - Confidence, risk, policy flags
- `ConsultReport.json` - Provider outputs, consensus
- `ReplayReport.json` - Determinism checks

---

## Architecture Guidelines

### Module Structure

```
cmd/
  agentbox/       # CLI entrypoint
  worker/         # Sandbox worker daemon
internal/
  sandbox/        # gVisor/Firecracker integration
  graph/          # ExecutionGraph builder
  replay/         # Replay engine
  consult/        # BYO CLI runner
  storage/        # R2/S3 upload
workers/
  cp/             # Cloudflare control plane
    sessions/     # Durable Object sessions
    jobs/         # Job dispatch
    eval/         # Workers AI integration
```

### Boundaries

- CLI communicates with Control Plane via HTTPS
- Worker validates job tokens before execution
- All artifacts go to R2/S3 with signed URLs
- Never expose internal errors to clients

---

## Documentation

- Document all public APIs with examples
- Keep PRD.md in sync with implementation
- Include inline comments for complex logic
- Write design docs in `/docs` for non-trivial features
