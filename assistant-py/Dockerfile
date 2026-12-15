FROM python:3.12-slim

# The py variant is an ALTERNATIVE assistant runtime behind the same
# hm.assistant.v1 contract (roadmap stage E6): compose profile `assistpy`,
# port 50062; the gateway selects it via GATEWAY_ASSISTANT_ADDR.
WORKDIR /app

COPY api/proto /proto/api/
COPY assistant-py/pyproject.toml ./pyproject.toml

# Dependencies first (cacheable), then the gRPC stubs generated from the
# monorepo proto source (grpcio-tools generates hm/assistant/v1/... into
# assistant_py/gen, mirroring the proto package paths).
RUN pip install --no-cache-dir grpcio-tools langgraph langchain-core langchain-openai && \
    mkdir -p assistant_py/gen && \
    python -m grpc_tools.protoc -I /proto/api \
      --python_out=assistant_py/gen \
      --grpc_python_out=assistant_py/gen \
      /proto/api/hm/assistant/v1/assistant.proto \
      /proto/api/hm/catalog/v1/catalog.proto \
      /proto/api/hm/inventory/v1/inventory.proto \
      /proto/api/hm/cart/v1/cart.proto

COPY assistant-py/assistant_py ./assistant_py

EXPOSE 50062
CMD ["python", "-m", "assistant_py.server"]
