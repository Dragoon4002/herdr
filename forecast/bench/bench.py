import argparse
import csv
import json
import platform
import resource
import statistics
import subprocess
import sys
import time
from datetime import UTC, datetime, timedelta
from decimal import Decimal
from pathlib import Path

import numpy as np

from app.config import Settings
from app.models import Candle
from app.predictor import KronosSampler, resolve_device
from app.summary import summarize_paths

HORIZON = 24
SERIES_LENGTH = 600
HOURLY_VOL = 0.012
START_PRICE = 0.09
STABILITY_SEEDS = 5
STABILITY_CONTEXT = 256
RESULTS_DIR = Path(__file__).parent / "results"
BYTES_PER_MB = 1024 * 1024
# ru_maxrss is bytes on macOS, kilobytes on Linux.
RSS_UNIT = 1 if platform.system() == "Darwin" else 1024


def hbar_like_candles(count: int = SERIES_LENGTH, seed: int = 7) -> list[Candle]:
    rng = np.random.default_rng(seed)
    closes = START_PRICE * np.exp(np.cumsum(rng.normal(0, HOURLY_VOL, count)))
    opens = np.concatenate([[START_PRICE], closes[:-1]])
    wick = np.abs(rng.normal(0, HOURLY_VOL / 2, count))
    start = datetime(2026, 1, 1, tzinfo=UTC)
    return [
        Candle(
            ts=start + timedelta(hours=i),
            o=Decimal(f"{opens[i]:.6f}"),
            h=Decimal(f"{max(opens[i], closes[i]) * (1 + wick[i]):.6f}"),
            l=Decimal(f"{min(opens[i], closes[i]) * (1 - wick[i]):.6f}"),
            c=Decimal(f"{closes[i]:.6f}"),
            v=Decimal(int(rng.integers(50_000, 500_000))),
        )
        for i in range(count)
    ]


def timed_sample(sampler: KronosSampler, candles: list[Candle], paths: int) -> tuple[float, float]:
    started = time.perf_counter()
    closes, lows = sampler.sample(candles, HORIZON, paths, 1.0, 0.9)
    elapsed = time.perf_counter() - started
    return elapsed, summarize_paths(closes, lows, float(candles[-1].c)).p_up


def run_one(device: str, paths: int, context: int) -> dict:
    started = time.perf_counter()
    sampler = KronosSampler(Settings(device=device))
    load_s = time.perf_counter() - started
    candles = hbar_like_candles()[-context:]
    cold_s, _ = timed_sample(sampler, candles, paths)
    warm_s, _ = timed_sample(sampler, candles, paths)
    peak_rss = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss * RSS_UNIT
    return {
        "device": sampler.device,
        "paths": paths,
        "context": context,
        "horizon": HORIZON,
        "load_s": round(load_s, 2),
        "cold_s": round(cold_s, 2),
        "warm_s": round(warm_s, 2),
        "peak_rss_mb": round(peak_rss / BYTES_PER_MB),
    }


def run_stability(device: str, paths_options: list[int]) -> list[dict]:
    import torch

    sampler = KronosSampler(Settings(device=device))
    candles = hbar_like_candles()[-STABILITY_CONTEXT:]
    rows = []
    for paths in paths_options:
        p_ups = []
        for seed in range(STABILITY_SEEDS):
            torch.manual_seed(seed)
            p_ups.append(timed_sample(sampler, candles, paths)[1])
        rows.append(
            {
                "device": sampler.device,
                "paths": paths,
                "context": STABILITY_CONTEXT,
                "seeds": STABILITY_SEEDS,
                "p_up_mean": round(statistics.mean(p_ups), 4),
                "p_up_std": round(statistics.stdev(p_ups), 4),
                "p_up_values": " ".join(f"{p:.3f}" for p in p_ups),
            }
        )
    return rows


def run_isolated(device: str, paths: int, context: int) -> dict:
    # A fresh process per cell keeps cold latency and peak RSS from leaking between runs.
    args = ["--one", "--device", device, "--paths", str(paths), "--contexts", str(context)]
    out = subprocess.run(
        [sys.executable, "-m", "bench.bench", *args], check=True, capture_output=True, text=True
    )
    return json.loads(out.stdout.strip().splitlines()[-1])


def write_csv(name: str, rows: list[dict]) -> Path:
    RESULTS_DIR.mkdir(exist_ok=True)
    path = RESULTS_DIR / f"{name}.csv"
    with path.open("w", newline="") as handle:
        writer = csv.DictWriter(handle, fieldnames=list(rows[0]))
        writer.writeheader()
        writer.writerows(rows)
    return path


def parse_ints(raw: str) -> list[int]:
    return [int(part) for part in raw.split(",")]


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--env", default="native")
    parser.add_argument("--device", default="auto")
    parser.add_argument("--paths", default="10,20,30,50,100")
    parser.add_argument("--contexts", default="128,256,512")
    parser.add_argument("--stability", action="store_true")
    parser.add_argument("--one", action="store_true")
    args = parser.parse_args()
    device = resolve_device(args.device)

    if args.one:
        print(json.dumps(run_one(device, parse_ints(args.paths)[0], parse_ints(args.contexts)[0])))
        return
    if args.stability:
        rows = run_stability(device, parse_ints(args.paths))
        print(write_csv(f"stability-{args.env}-{device}", rows))
        return
    rows = []
    for context in parse_ints(args.contexts):
        for paths in parse_ints(args.paths):
            row = {"env": args.env} | run_isolated(device, paths, context)
            print(row, flush=True)
            rows.append(row)
            # Rewrite after every cell so a crash mid-grid keeps what was measured.
            path = write_csv(f"latency-{args.env}-{device}", rows)
    print(path)


if __name__ == "__main__":
    main()
