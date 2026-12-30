FROM python:3.12-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends libmagic1 \
    && rm -rf /var/lib/apt/lists/*

RUN python -m pip install --no-cache-dir --index-url https://download.pytorch.org/whl/cpu 'torch==2.13.0' \
    && python -m pip install --no-cache-dir garak==0.17.1 \
    && python -m pip check

ENV HOME=/tmp
USER 65532:65532
ENTRYPOINT ["garak"]
CMD ["--version"]
