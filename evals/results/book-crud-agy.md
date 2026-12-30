## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `book-crud`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T13:19:01Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 32,190 (30,152 / 76,952 / 2,038) | 4 | 6 (0) | 27.4s |
| `aep-compact` | 1/1 | 100.0% | 26,416 (24,389 / 33,462 / 2,027) | 2 | 6 (0) | 21.9s |
| `aepcli` | 1/1 | 100.0% | 28,800 (26,970 / 50,318 / 1,830) | 3 | 6 (0) | 24.6s |
| `aep-mcp` | 1/1 | 100.0% | 37,176 (35,711 / 123,666 / 1,465) | 10 | 6 (0) | 42.3s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,883` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 30,152 | +12,269 | 76,952 | 2,038 | 4 |
| `aep-compact` | 24,389 | +6,506 | 33,462 | 2,027 | 2 |
| `aepcli` | 26,970 | +9,087 | 50,318 | 1,830 | 3 |
| `aep-mcp` | 35,711 | +17,828 | 123,666 | 1,465 | 10 |

**Observations:**
- Lowest total tokens: `aep-compact` (26,416); highest: `aep-mcp` (37,176, +40.7%).
- Tool-call round-trips (`aep-compact`: 2 vs `aep-mcp`: 10) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,156 / 0 / 168 | 2,713 / 18,157 / 359 (1 calls) | 5,983 / 38,083 / 958 (3 calls) | 3,300 / 20,712 / 553 |
| `aep-compact` | 18,182 / 0 / 421 | 3,345 / 15,707 / 978 (1 calls) | 0 / 0 / 0 (1 calls) | 2,862 / 17,755 / 628 |
| `aepcli` | 18,214 / 0 / 525 | 3,229 / 15,696 / 119 (1 calls) | 2,487 / 16,878 / 656 (2 calls) | 3,040 / 17,744 / 530 |
| `aep-mcp` | 18,223 / 0 / 515 | 3,631 / 15,800 / 247 (4 calls) | 11,645 / 89,342 / 460 (6 calls) | 2,212 / 18,524 / 243 |
