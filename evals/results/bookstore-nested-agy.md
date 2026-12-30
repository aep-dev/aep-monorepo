## AEP Modality Eval Report

- **Date**: `2026-12-30`
- **Model**: `default`
- **Harness**: `agy` (`1.6.6`)
- **Scenario**: `bookstore-nested`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-30T13:20:59Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Tool Calls | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 33,991 (31,313 / 77,919 / 2,678) | 4 | 7 (0) | 31.1s |
| `aep-compact` | 1/1 | 100.0% | 26,376 (24,421 / 33,456 / 1,955) | 2 | 7 (0) | 22.2s |
| `aepcli` | 1/1 | 100.0% | 27,601 (25,874 / 51,823 / 1,727) | 3 | 7 (0) | 22.6s |
| `aep-mcp` | 1/1 | 100.0% | 40,821 (38,946 / 145,417 / 1,875) | 12 | 7 (0) | 36.8s |

### Token Usage Analysis

- **Fixed harness baseline** (bare no-tool prompt): `17,889` input tokens (system prompt + built-in tool declarations).

| Modality | Uncached Input | Delta vs. Baseline | Cache Tokens | Output Tokens | Tool Calls |
| :--- | :---: | :---: | :---: | :---: | :---: |
| `rest` | 31,313 | +13,424 | 77,919 | 2,678 | 4 |
| `aep-compact` | 24,421 | +6,532 | 33,456 | 1,955 | 2 |
| `aepcli` | 25,874 | +7,985 | 51,823 | 1,727 | 3 |
| `aep-mcp` | 38,946 | +21,057 | 145,417 | 1,875 | 12 |

**Observations:**
- Lowest total tokens: `aep-compact` (26,376); highest: `aep-mcp` (40,821, +54.8%).
- Tool-call round-trips (`aep-compact`: 2 vs `aep-mcp`: 12) directly drive cache-token re-reads as the system prefix is resent each step.

### Phase Token Breakdown

Per-phase token breakdown (`In / Cache / Out`, plus tool calls where applicable; aggregated across trials):

| Modality | Init | Discovery | Execution | Synthesis |
| :--- | :---: | :---: | :---: | :---: |
| `rest` | 18,214 / 0 / 183 | 2,746 / 18,215 / 382 (1 calls) | 6,583 / 38,301 / 1,354 (3 calls) | 3,770 / 21,403 / 759 |
| `aep-compact` | 18,227 / 0 / 240 | 3,312 / 15,704 / 905 (1 calls) | 0 / 0 / 0 (1 calls) | 2,882 / 17,752 / 810 |
| `aepcli` | 18,273 / 0 / 335 | 5,451 / 32,865 / 846 (2 calls) | 0 / 0 / 0 (1 calls) | 2,150 / 18,958 / 546 |
| `aep-mcp` | 18,292 / 0 / 478 | 3,944 / 15,821 / 296 (5 calls) | 14,475 / 110,253 / 798 (7 calls) | 2,235 / 19,343 / 303 |
