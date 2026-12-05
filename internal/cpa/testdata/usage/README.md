# Pinned CPA queue fixtures

These are synthetic producer-shaped messages, not production captures. Identity
values and excluded-field markers are invented. Fixtures pin the JSON layout and
arithmetic of these official sources:

- v7.2.152: `c76dfd4e0edabab9000628b1560ab8ab379eadb8`,
  [queue producer](https://github.com/router-for-me/CLIProxyAPI/blob/c76dfd4e0edabab9000628b1560ab8ab379eadb8/internal/redisqueue/plugin.go),
  [canonical accounting](https://github.com/router-for-me/CLIProxyAPI/blob/c76dfd4e0edabab9000628b1560ab8ab379eadb8/sdk/cliproxy/usage/accounting.go),
  [producer tests](https://github.com/router-for-me/CLIProxyAPI/blob/c76dfd4e0edabab9000628b1560ab8ab379eadb8/internal/redisqueue/plugin_test.go).

- v8.1.15: `720de54a1f26acd9dc50b08ae7132ba5ba2fbc80`,
  [queue producer](https://github.com/router-for-me/CLIProxyAPI/blob/720de54a1f26acd9dc50b08ae7132ba5ba2fbc80/internal/redisqueue/plugin.go),
  [usage detail types](https://github.com/router-for-me/CLIProxyAPI/blob/720de54a1f26acd9dc50b08ae7132ba5ba2fbc80/sdk/cliproxy/usage/detail.go).

The accounting schema is the v7.2.151 contract retained through v8.1.15. v7.2.152
adds client/session fields and v8 adds trace, tool, modality and other fields
which deliberately do not pass our allowlist. v8.1.15 fixtures add the optional
observations we do decode: service tiers, response model, cache-write TTL split
and upstream-reported cost.

| Fixture | Expected canonical interpretation | Execution |
| --- | --- | --- |
| `v7.2.62-legacy.json` | rejected unsupported producer shape | required v2 facts absent |
| `v7.2.152-complete.json` | complete subset: input 100, output 30, total 130 | generating stream; requested auto / response default |
| `v7.2.152-separate-reasoning.json` | complete: output 30 + reasoning 12 = 42, total 142 | generating stream; End-to-end Output TPS numerator 42, Output TPS unavailable (reasoning) |
| `v7.2.152-independent.json` | complete Anthropic parser: input 100 + read 40 + write 10 = 150; output 30 includes reasoning 12; total 180 | generating stream |
| `v7.2.152-inconsistent.json` | structurally valid; total 160 entirely unclassified, quality inconsistent | TPS unavailable |
| `v7.2.152-unclassified.json` | structurally valid partial subset; 30 unclassified, total 160 | TPS unavailable |
| `v8.1.15-claude-cache-ttl.json` | as `independent`, plus cache write 10 split 5m 4 / 1h 6; tiers auto → standard; response model `fixture-model-20261101`; no upstream cost | generating stream |
| `v8.1.15-openrouter-cost.json` | complete subset 130; BYOK cost $0.0042 with provider charge $0.084 shown separately; tier priority sent, flex reported | generating stream |
| `v8.1.15-xai-ticks.json` | complete 130 without reasoning; 37,500,000 ticks = $0.00375; response model differs from routed model | generating stream |

Consumers decode supported v2 fixtures with `service.DecodeRedisUsageMessage`, persist
via `repository.InsertUsageEvents`, and read `repository.InterpretUsageAttempt`
or `UsageEventRecord.AttemptFacts`. OpenAI, Anthropic, and Gemini fixtures all have positive reasoning, so none
yields Output TPS; End-to-end Output TPS uses canonical total output, including
reasoning. Explicit false flags are covered by mutation tests.
Use the invalid/missing/version mutations in
`internal/service/redis_usage_accounting_test.go` for qualified negative cases.
No fixture authorizes a probe or a producer upgrade. Upstream-reported cost is
shown as reported; it is not a reconciliation of local Cost.
