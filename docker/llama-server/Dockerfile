FROM alpine:3.20 AS builder

RUN apk add --no-cache \
    build-base \
    cmake \
    git \
    linux-headers

WORKDIR /src
RUN git clone --depth 1 https://github.com/ggml-org/llama.cpp.git .

RUN cmake -B build \
    -DGGML_NATIVE=OFF \
    -DLLAMA_BUILD_TESTS=OFF \
    -DLLAMA_BUILD_EXAMPLES=ON \
    -DGGML_BUILD_EXAMPLES=OFF && \
    cmake --build build --target llama-server -j"$(nproc)"

FROM alpine:3.20
RUN apk add --no-cache libstdc++ libgomp
COPY --from=builder /src/build/bin/llama-server /usr/local/bin/llama-server

EXPOSE 8080
ENTRYPOINT ["llama-server"]
