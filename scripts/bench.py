import argparse
import concurrent.futures
import http.client
import json
import math
import pathlib
import time


def main():
    parser = argparse.ArgumentParser(description="Measure scoring on a loopback gateway.")
    parser.add_argument("samples", type=pathlib.Path)
    parser.add_argument("--port", type=int, default=9999)
    parser.add_argument("--workers", type=int, default=8)
    parser.add_argument("--rounds", type=int, default=16)
    args = parser.parse_args()
    samples = json.loads(args.samples.read_text(encoding="utf-8"))
    requests = [json.dumps(sample).encode() for sample in samples] * args.rounds
    if not requests or args.workers < 1:
        parser.error("Provide at least one sample, round, and worker.")

    def submit_batch(batch):
        connection = http.client.HTTPConnection("127.0.0.1", args.port, timeout=8)
        results = []
        try:
            for body in batch:
                started = time.perf_counter()
                connection.request("POST", "/fraud-score", body,
                                   {"Content-Type": "application/json"})
                response = connection.getresponse()
                raw = response.read()
                elapsed = (time.perf_counter() - started) * 1000
                if response.status != 200:
                    raise RuntimeError(f"unexpected HTTP {response.status}: {raw[:120]}")
                data = json.loads(raw)
                score = data.get("fraud_score")
                if (type(score) not in (int, float) or score not in (0, .2, .4, .6, .8, 1)
                        or data.get("approved") is not (score < .6)):
                    raise RuntimeError(f"invalid scoring response: {data}")
                results.append(elapsed)
            return results
        finally:
            connection.close()

    submit_batch(requests[: min(16, len(requests))])
    started = time.perf_counter()
    with concurrent.futures.ThreadPoolExecutor(max_workers=args.workers) as executor:
        batches = executor.map(submit_batch, (requests[i::args.workers] for i in range(args.workers)))
        timings = sorted(elapsed for batch in batches for elapsed in batch)
    total = time.perf_counter() - started
    p95 = timings[math.ceil(len(timings) * .95) - 1]
    print(f"{len(timings)}/{len(requests)} HTTP 200, {len(timings)/total:.0f} req/s, p95 {p95:.2f} ms")


if __name__ == "__main__":
    main()
