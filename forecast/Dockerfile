FROM python:3.12-slim

RUN pip install --no-cache-dir uv==0.9.26

ENV UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy \
    UV_PROJECT_ENVIRONMENT=/opt/venv \
    PATH=/opt/venv/bin:$PATH \
    HF_HOME=/opt/hf

WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN --mount=type=cache,target=/root/.cache/uv uv sync --frozen --no-dev

ARG MODEL_ID=NeoQuasar/Kronos-small
ARG TOKENIZER_ID=NeoQuasar/Kronos-Tokenizer-base
RUN python -c "from huggingface_hub import snapshot_download as get; get('${MODEL_ID}'); get('${TOKENIZER_ID}')"

COPY kronos ./kronos
COPY app ./app

ENV MODEL_ID=${MODEL_ID} \
    TOKENIZER_ID=${TOKENIZER_ID} \
    DEVICE=cpu \
    HF_HUB_OFFLINE=1

USER nobody
EXPOSE 8090
CMD ["uvicorn", "app.main:app", "--host", "0.0.0.0", "--port", "8090", "--workers", "1"]
