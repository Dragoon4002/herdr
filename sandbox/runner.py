import json
import sys

import pandas as pd

COLUMNS = ["ts", "o", "h", "l", "c", "v"]
MAX_BARS = 20_000


def emit(stream, payload, code):
    json.dump(payload, stream)
    stream.flush()
    sys.exit(code)


def load_strategy(source):
    namespace = {"__name__": "strategy"}
    exec(compile(source, "strategy.py", "exec"), namespace)
    on_bar = namespace.get("on_bar")
    if not callable(on_bar):
        raise ValueError("strategy must define on_bar(history)")
    return on_bar


def run(request):
    if len(request["candles"]) > MAX_BARS:
        raise ValueError(f"more than {MAX_BARS} bars")
    on_bar = load_strategy(request["source"])
    window = int(request["window"])
    frame = pd.DataFrame(request["candles"], columns=COLUMNS)
    frame["ts"] = pd.to_datetime(frame["ts"], utc=True)
    # Bar i sees only the trailing window of closed bars ending at i, matching the live runner; the copy is bounded by window.
    return [on_bar(frame.iloc[max(0, i + 1 - window) : i + 1].copy()) for i in range(len(frame))]


def main():
    out = sys.stdout
    # User prints go to stderr so they cannot corrupt the signal stream.
    sys.stdout = sys.stderr
    try:
        signals = run(json.load(sys.stdin))
    except Exception as exc:
        emit(out, {"error": f"{type(exc).__name__}: {exc}"}, 1)
    emit(out, {"signals": signals}, 0)


if __name__ == "__main__":
    main()
