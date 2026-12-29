## AEP Modality Eval Report

- **Model**: `default`
- **Harness**: `agy`
- **Scenario**: `book-crud`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-28T02:50:00Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Turns | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 28,560 (27,264 / 57,632 / 1,296) | 1 | 6 (0) | 13.5s |
| `aepcli` | 1/1 | 100.0% | 33,100 (31,679 / 86,746 / 1,421) | 1 | 6 (0) | 28.0s |
| `aep-mcp` | 1/1 | 100.0% | 38,206 (36,763 / 128,747 / 1,443) | 1 | 6 (0) | 29.0s |
