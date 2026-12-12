---
name: testing
description: Testing patterns including table-driven tests, mock setup, and coverage requirements. Use when writing tests or setting up test infrastructure.
userInvokable: true
metadata:
  mcpmarket-version: 1.0.0
---
# Testing

**References:** [Backend test patterns](../../../docs/development/测试与验收.md#后端测试编写) · [Backend verification](../../../docs/development/后端开发.md#后端验证与构建)

## Rules

| Rule | Value |
|------|-------|
| Unit tests | `TestFunctionName` |
| MySQL integration tests | Follow the existing `Test...MySQL` naming |
| Tools | `testing`, `testify`, `go-sqlmock`, `net/http/httptest` |

## Run the relevant tests

From `CompeManage_backend/`:

```bash
go test ./controllers -run '^TestUnifiedAwardMatching$'
```

## Table-Driven Tests

[Award-level normalization test](../../controllers/award_import_test.go)

Use for testing multiple scenarios:

```go
func TestFunction(t *testing.T) {
    tests := []struct {
        name     string
        input    string
        expected string
        wantErr  bool
    }{
        {name: "valid input", input: "foo", expected: "bar"},
        {name: "empty input", input: "", wantErr: true},
    }

    for _, tt := range tests {
        t.Run(tt.name, func(t *testing.T) {
            // test logic
        })
    }
}
```

## Mock Setup

Use `sqlmock` for database expectations and `httptest.NewServer` for external HTTP responses. See the [award lookup tests](../../controllers/award_import_test.go) and [DataHall sync tests](../../datasource/datahall_sync_test.go) for the existing helpers and patterns.

## Assertions

Use `testify/assert`:

```go
assert.NoError(t, err)
assert.Equal(t, expected, actual)
assert.Nil(t, result)
assert.NotNil(t, result)
assert.True(t, condition)
assert.Contains(t, slice, element)
```
