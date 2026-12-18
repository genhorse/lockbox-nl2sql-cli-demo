FROM ubuntu:24.04

ARG LLAMA_TAG=b12359
ARG LLAMA_ASSET=llama-${LLAMA_TAG}-bin-ubuntu-x64.tar.gz

RUN apt-get update && apt-get install -y --no-install-recommends \
    ca-certificates \
    curl \
    libgomp1 \
    libstdc++6 \
    tar \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/llama
RUN curl -fsSL "https://github.com/ggml-org/llama.cpp/releases/download/${LLAMA_TAG}/${LLAMA_ASSET}" -o /tmp/llama-bin.tar.gz && \
    tar -xzf /tmp/llama-bin.tar.gz -C /opt/llama && \
    rm -f /tmp/llama-bin.tar.gz && \
    BIN_PATH="$(find /opt/llama -type f -name "llama-server" | head -n 1)" && \
    test -n "$BIN_PATH" && \
    chmod +x "$BIN_PATH" && \
    ln -sf "$BIN_PATH" /usr/local/bin/llama-server && \
    LIB_DIRS="$(find /opt/llama -name "*.so*" -exec dirname {} \; | sort -u | tr '\n' ':')" && \
    printf 'export LD_LIBRARY_PATH="%s${LD_LIBRARY_PATH:-}"\n' "$LIB_DIRS" > /etc/profile.d/llama.sh

ENV LD_LIBRARY_PATH=/opt/llama:/opt/llama/build/bin
EXPOSE 8080
ENTRYPOINT ["llama-server"]
