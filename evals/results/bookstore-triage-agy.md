## AEP Modality Eval Report

- **Model**: `default`
- **Harness**: `agy` (`1.6.4`)
- **Scenario**: `bookstore-triage`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-28T17:51:01Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Turns | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 31,706 (28,567 / 80,893 / 3,139) | 1 | 12 (0) | 20.5s |
| `aepcli` | 1/1 | 100.0% | 41,949 (38,364 / 138,380 / 3,585) | 1 | 12 (0) | 27.8s |
| `aep-mcp` | 1/1 | 100.0% | 42,269 (38,608 / 143,059 / 3,661) | 1 | 12 (0) | 24.8s |
