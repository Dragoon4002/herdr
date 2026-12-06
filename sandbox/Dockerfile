FROM python:3.12-slim
RUN pip install --no-cache-dir numpy==2.2.6 pandas==2.2.3
COPY runner.py /app/runner.py
USER 65534:65534
ENTRYPOINT ["python", "-I", "-B", "/app/runner.py"]
