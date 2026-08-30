# jsonl-batch-runner

Runs one shell command per JSONL record with a fixed concurrency ceiling.
Results stream back as JSONL in input order.

## Why

Prompt bundles and eval shards land as JSONL; serial runs waste time.

## Behaviour

- One JSON object per line in `jobs.jsonl`.
- Blank lines and lines starting with `#` are skipped.
- `id` falls back to `line-N` when the field is absent.
- `--concurrency` caps workers; default is 1.
- Results keep input order, not completion order.
- Non-zero child exits are reported, not fatal, unless `--fail-fast`.
- `--timeout` applies per job, not to the whole batch.
- Scanner buffer is 4 MiB so long records are not truncated.

## Usage

```
batchrun jobs.jsonl --concurrency 4 -- sh run_job.sh
```

Record:

```json
{"id":"bundle-01","args":["--prompt","bundle-01.txt"]}
```

Output:

```json
{"id":"bundle-01","exit_code":0,"output":"ok\n"}
```

Per-job command override:

```json
{"id":"bundle-02","command":"python3 tool.py","args":["--dry-run"]}
```

## Caveats

- Child output is buffered in memory, not streamed.
- No retries; wrap the command if you need them.
- `--fail-fast` stops scheduling new jobs but lets in-flight ones finish.

## Tests

```
go test ./...
```
