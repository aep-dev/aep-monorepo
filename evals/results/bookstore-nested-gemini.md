## AEP Modality Eval Report

- **Date**: `2026-12-29`
- **Model**: `gemini-4-hydrogen`
- **Harness**: `gemini` (`interactions-v1`)
- **Scenario**: `bookstore-nested`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-29T21:26:54Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 12,560 (9,592 / 1,489 / 1,479) | 3 | 7 (0) | 22.5s |
| `aepcli` | 1/1 | 100.0% | 23,197 (19,946 / 2,060 / 1,191) | 10 | 7 (0) | 33.3s |
| `aep-mcp` | 1/1 | 100.0% | 24,351 (18,620 / 5,082 / 649) | 7 | 7 (0) | 34.0s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `149` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 9,592 | +9,443 | 1,489 | 1,479 | 3 |
| `aepcli` | 19,946 | +19,797 | 2,060 | 1,191 | 10 |
| `aep-mcp` | 18,620 | +18,471 | 5,082 | 649 | 7 |

**Observations:**
- Lowest total tokens: `rest` (12,560); highest: `aep-mcp` (24,351, +93.9%).
- Tool-call round-trips (`rest`: 3 vs `aep-mcp`: 7) directly drive cache-token re-reads as the system prefix is resent each step.
