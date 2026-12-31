## AEP Modality Eval Report

- **Model**: `default`
- **Harness**: `agy`
- **Scenario**: `bookstore-nested`
- **Trials per modality**: 1
- **Timestamp**: 2026-12-28T02:50:51Z

| Modality | Pass Rate | Accuracy | Median Total Tokens (In / Cache / Out) | Turns | HTTP Calls (Errors) | Latency |
| :--- | :---: | :---: | :---: | :---: | :---: | :---: |
| `rest` | 1/1 | 100.0% | 29,385 (27,764 / 58,037 / 1,621) | 1 | 7 (0) | 13.6s |
| `aepcli` | 1/1 | 100.0% | 32,815 (31,054 / 90,103 / 1,761) | 1 | 7 (0) | 18.2s |
| `aep-mcp` | 1/1 | 100.0% | 40,859 (39,254 / 151,220 / 1,605) | 1 | 7 (0) | 19.6s |
